package web

// Revue V19 (lot A), constat E3-08 de l'audit de sécurité, version réduite :
// plafond d'abonnés au flux d'événements, taille des en-têtes, nombre de
// connexions. Sans gêner un usage normal (plusieurs tablettes et téléphones).

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// abonne ouvre le flux d'événements comme un navigateur de la maison ; rend ce
// qui a été reçu quand le serveur ferme (plafond) ou quand cancel est appelé.
func abonne(h http.Handler) (cancel func(), fini <-chan string) {
	ctx, stop := context.WithCancel(context.Background())
	req := httptest.NewRequest("GET", "/api/v1/events", nil).WithContext(ctx)
	req.RemoteAddr, req.Host = "192.168.1.50:40000", "192.168.1.20"
	rec := httptest.NewRecorder()
	done := make(chan string, 1)
	go func() { h.ServeHTTP(rec, req); done <- rec.Body.String() }()
	return stop, done
}

func attendre(t *testing.T, quoi string, ok func() bool) {
	t.Helper()
	for i := 0; i < 300; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(quoi)
}

func TestPlafondDAbonnesAuFluxDEvenements(t *testing.T) {
	s, mux := newTestServerAndMux(t, nil)
	h := s.handler(mux)
	var stops []func()
	for i := 0; i < maxSSEClients; i++ {
		stop, _ := abonne(h)
		stops = append(stops, stop)
	}
	defer func() {
		for _, stop := range stops {
			stop()
		}
	}()
	attendre(t, "les abonnés ne sont pas tous inscrits", func() bool { return s.hub.count() == maxSSEClients })
	// un de plus : pas inscrit, renvoyé aussitôt avec la consigne de réessayer plus tard
	_, fini := abonne(h)
	select {
	case corps := <-fini:
		if !strings.Contains(corps, "retry:") {
			t.Fatalf("abonné de trop : réponse %q, consigne « retry » attendue", corps)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("abonné de trop gardé : aucun plafond")
	}
	if n := s.hub.count(); n != maxSSEClients {
		t.Fatalf("%d abonnés, plafond %d", n, maxSSEClients)
	}
	// une place libérée : le suivant est servi
	stops[0]()
	attendre(t, "place non libérée", func() bool { return s.hub.count() == maxSSEClients-1 })
	stop, _ := abonne(h)
	stops[0] = stop
	attendre(t, "abonné suivant non inscrit", func() bool { return s.hub.count() == maxSSEClients })
	// les abonnés servis reçoivent toujours les événements
	s.PublishEvent("status", map[string]int{"n": 1})
}

// Un usage normal passe sous les plafonds : huit appareils, chacun avec la
// page, son flux d'événements et quelques requêtes en même temps.
func TestPlafondsLoinDUnUsageNormal(t *testing.T) {
	if maxSSEClients < 16 || maxConns < 4*maxSSEClients || maxHeaderBytes < 8<<10 {
		t.Fatalf("plafonds trop bas : %d abonnés, %d connexions, %d octets d'en-têtes", maxSSEClients, maxConns, maxHeaderBytes)
	}
}

// serveur de vrai : la configuration de Start, sur un port libre de la boucle locale.
func vraiServeur(t *testing.T, conns int) (*Server, string) {
	t.Helper()
	s, mux := newTestServerAndMux(t, nil)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := s.httpServer("", s.handler(mux))
	go func() { _ = srv.Serve(limitConns(ln, conns)) }()
	t.Cleanup(func() { _ = srv.Close() })
	return s, ln.Addr().String()
}

func TestTailleDesEnTetes(t *testing.T) {
	_, addr := vraiServeur(t, maxConns)
	get := func(taille int) int {
		req, _ := http.NewRequest("GET", "http://"+addr+"/api/v1/status", nil)
		req.Header.Set("X-Remplissage", strings.Repeat("a", taille))
		resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
		if err != nil {
			t.Fatalf("en-tête de %d octets : %v", taille, err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}
	if code := get(8 << 10); code != http.StatusOK {
		t.Errorf("en-tête de 8 Kio : code %d", code)
	}
	if code := get(64 << 10); code != http.StatusRequestHeaderFieldsTooLarge {
		t.Errorf("en-tête de 64 Kio : code %d, 431 attendu", code)
	}
}

func TestPlafondDeConnexions(t *testing.T) {
	_, addr := vraiServeur(t, 3)
	demande := func(c net.Conn, delai time.Duration) (string, error) {
		_ = c.SetDeadline(time.Now().Add(delai))
		if _, err := fmt.Fprintf(c, "GET /api/v1/status HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n"); err != nil {
			return "", err
		}
		return bufio.NewReader(c).ReadString('\n')
	}
	var tenues []net.Conn
	for i := 0; i < 3; i++ { // trois connexions servies puis gardées ouvertes
		c, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if l, err := demande(c, 5*time.Second); err != nil || !strings.Contains(l, "200") {
			t.Fatalf("connexion %d : %q %v", i+1, l, err)
		}
		tenues = append(tenues, c)
	}
	c4, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c4.Close()
	if l, err := demande(c4, 700*time.Millisecond); err == nil {
		t.Fatalf("quatrième connexion servie malgré le plafond de 3 : %q", l)
	}
	_ = c4.Close()
	_ = tenues[0].Close() // une place se libère : une nouvelle connexion est servie
	c5, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c5.Close()
	if l, err := demande(c5, 10*time.Second); err != nil || !strings.Contains(l, "200") {
		t.Fatalf("après une place libérée : %q %v", l, err)
	}
}
