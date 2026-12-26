package web

// V20, lot 2, constat X-09 (CF-04) : une adresse extérieure ne prend plus la
// place de la maison, ni parmi les 128 connexions, ni dans le flux d'événements.

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/caligone/openqiara/internal/config"
)

// ecoute sert la page comme Start, sur un port libre ; chaque connexion se dit
// venir de l'adresse que rend source, à partir de son rang.
func ecoute(t *testing.T, motDePasse string, source func(n int) string) (*Server, string) {
	t.Helper()
	s, h := maison(t, motDePasse, "192.168.1.20/24")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := s.httpServer("", h)
	go func() { _ = srv.Serve(s.listen(&fauxDehors{Listener: ln, source: source}, maxConns)) }()
	t.Cleanup(func() { _ = srv.Close() })
	return s, ln.Addr().String()
}

type fauxDehors struct {
	net.Listener
	source func(int) string
	n      int
}

type connDe struct {
	net.Conn
	de net.Addr
}

func (c connDe) RemoteAddr() net.Addr { return c.de }

func (l *fauxDehors) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	l.n++
	return connDe{c, &net.TCPAddr{IP: net.ParseIP(l.source(l.n)), Port: 40000 + l.n}}, nil
}

// page demande l'état de la caméra sur une connexion neuve.
func page(addr, motDePasse string) (int, time.Duration, error) {
	d := time.Now()
	req, _ := http.NewRequest("GET", "http://"+addr+"/api/v1/status", nil)
	if motDePasse != "" {
		req.SetBasicAuth("admin", motDePasse)
	}
	r, err := (&http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}).Do(req)
	if err != nil {
		return 0, time.Since(d), err
	}
	_, _ = io.Copy(io.Discard, r.Body)
	_ = r.Body.Close()
	return r.StatusCode, time.Since(d), nil
}

func TestConnexionsMuettesDeLExterieur(t *testing.T) {
	const muettes = 128
	for _, motDePasse := range []string{"", "secret"} {
		t.Run("mot de passe "+fmt.Sprintf("%q", motDePasse), func(t *testing.T) {
			_, addr := ecoute(t, motDePasse, func(n int) string {
				if n <= muettes {
					return "203.0.113.9"
				}
				return "192.168.1.50"
			})
			for i := 0; i < muettes; i++ {
				c, err := net.Dial("tcp", addr)
				if err != nil {
					t.Fatal(err)
				}
				defer c.Close()
			}
			time.Sleep(200 * time.Millisecond)
			code, d, err := page(addr, motDePasse)
			if err != nil || code != http.StatusOK || d > 2*time.Second {
				t.Errorf("la maison attend sa page %v derrière %d connexions muettes de l'extérieur (code %d, %v)", d.Round(100*time.Millisecond), muettes, code, err)
			}
		})
	}
}

// Sans mot de passe, une adresse extérieure est coupée sans un octet ; avec, et
// tant qu'il reste des places pour l'extérieur, elle est servie.
func TestExterieurCoupeDesLAcceptation(t *testing.T) {
	s, addr := ecoute(t, "", func(int) string { return "203.0.113.9" })
	if code, _, err := page(addr, ""); err == nil {
		t.Errorf("sans mot de passe : réponse %d, coupure attendue", code)
	}
	hash, _ := config.HashAdminPassword("secret")
	_ = s.store.Update(func(c *config.Config) { c.Admin.PasswordHash = hash })
	for i := 0; i < 3; i++ {
		if code, _, err := page(addr, "secret"); err != nil || code != http.StatusOK {
			t.Fatalf("avec le mot de passe, connexion %d : %d %v", i+1, code, err)
		}
	}
}

// Les places de l'extérieur se libèrent : après une vague, la suivante est servie.
func TestPlacesDeLExterieurRendues(t *testing.T) {
	_, addr := ecoute(t, "secret", func(int) string { return "203.0.113.9" })
	for tour := 0; tour < 3; tour++ {
		var cs []net.Conn
		for i := 0; i < maxConns; i++ {
			c, err := net.Dial("tcp", addr)
			if err != nil {
				t.Fatal(err)
			}
			cs = append(cs, c)
		}
		for _, c := range cs {
			_ = c.Close()
		}
	}
	var code int
	var err error
	for i := 0; i < 50 && code != http.StatusOK; i++ {
		if code, _, err = page(addr, "secret"); code != http.StatusOK {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if code != http.StatusOK {
		t.Fatalf("places non rendues : %d %v", code, err)
	}
}

// Une connexion muette est lâchée après 5 s, même venue de la maison.
func TestConnexionMuetteLachee(t *testing.T) {
	_, addr := ecoute(t, "", func(int) string { return "192.168.1.50" })
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	d := time.Now()
	_ = c.SetReadDeadline(d.Add(15 * time.Second))
	_, err = bufio.NewReader(c).ReadByte()
	if tenue := time.Since(d); err != io.EOF || tenue < 4*time.Second || tenue > 8*time.Second {
		t.Errorf("connexion muette tenue %v (%v), 5 s attendues", tenue.Round(100*time.Millisecond), err)
	}
}

// Le flux d'événements ne se donne pas à la page d'un autre site : une balise
// <img> suffisait à prendre ses 32 places.
func TestFluxDEvenementsRefuseAUnAutreSite(t *testing.T) {
	s, h := maison(t, "", "192.168.1.20/24")
	for _, c := range []struct {
		nom, entete, valeur string
		refuse              bool
	}{
		{"page de la caméra", "Referer", "http://192.168.1.20/", false},
		{"page de la caméra, avec Origin", "Origin", "http://192.168.1.20", false},
		{"application ou script", "", "", false},
		{"mandataire en HTTPS", "Sec-Fetch-Site", "same-origin", false},
		{"image d'un autre site", "Referer", "http://site.example/page", true},
		{"script d'un autre site", "Origin", "http://site.example", true},
		{"cadre isolé", "Origin", "null", true},
		{"autre site, dit par le navigateur", "Sec-Fetch-Site", "cross-site", true},
	} {
		ctx, stop := context.WithCancel(context.Background())
		fini := make(chan int, 1)
		go func() {
			r := depuis(h, "192.168.1.50:4000", "GET", "/api/v1/events", "", func(q *http.Request) {
				if c.entete != "" {
					q.Header.Set(c.entete, c.valeur)
				}
				*q = *q.WithContext(ctx)
			})
			fini <- r.Code
		}()
		time.Sleep(60 * time.Millisecond)
		inscrits := s.hub.count()
		stop()
		if code := <-fini; (code == http.StatusForbidden) != c.refuse || (inscrits == 0) != c.refuse {
			t.Errorf("%s : code %d, %d inscrit(s), refus attendu %v", c.nom, code, inscrits, c.refuse)
		}
		attendre(t, "abonné non retiré", func() bool { return s.hub.count() == 0 })
	}
	// les autres lectures restent servies : le navigateur cache la réponse à l'autre site
	r := depuis(h, "192.168.1.50:4000", "GET", "/api/v1/status", "", func(q *http.Request) { q.Header.Set("Referer", "http://site.example/") })
	if r.Code != http.StatusOK || !strings.Contains(r.Body.String(), "uptime") {
		t.Errorf("lecture ordinaire : code %d", r.Code)
	}
}
