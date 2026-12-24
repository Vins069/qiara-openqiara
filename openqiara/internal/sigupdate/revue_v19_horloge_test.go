package sigupdate

// Revue V19 (lot A), constat E3-10 de l'audit de sécurité : la caméra n'a pas
// d'horloge matérielle et démarre en 1970. Tant que l'heure n'est pas reçue du
// réseau, le certificat du dépôt est refusé, et la mise à jour signée disait
// seulement « Dépôt injoignable ». Le message nomme maintenant l'horloge. Rien
// d'autre ne change : même vérification, même résultat, rien de téléchargé.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHorlogePasALHeureDiteClairement(t *testing.T) {
	for _, c := range []struct {
		nom     string
		horloge time.Time
		res     string
		dit     bool
	}{
		// Sur la caméra : 1970 après une coupure de courant, avant le début de validité du certificat de
		// GitHub. Celui du serveur d'essai est valable dès le 01/01/1970 : l'essai recule d'un jour de plus.
		{"avant le certificat, comme après une coupure de courant", time.Date(1969, 12, 31, 0, 5, 0, 0, time.UTC), ResNetwork, true},
		{"très en avance", time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC), ResNetwork, true},
		{"à l'heure", time.Now(), ResInstalling, false},
	} {
		g := newRig(t)
		srv := httptest.NewTLSServer(g.rel)
		pool := x509.NewCertPool()
		pool.AddCert(srv.Certificate())
		when := c.horloge
		g.u.Now = func() time.Time { return when }
		g.u.HTTP = &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, Time: func() time.Time { return when }}}}
		g.u.BaseURL = func(string) string { return srv.URL + "/" }
		g.rel.publish(19, fakeBinary(1_100_000, 1), nil)
		got := g.u.CheckOnce(context.Background())
		msg := g.u.Status().Message
		srv.Close()
		if got != c.res {
			t.Errorf("%s : résultat %q, attendu %q (%s)", c.nom, got, c.res, msg)
		}
		if dit := strings.Contains(msg, "horloge de la caméra"); dit != c.dit {
			t.Errorf("%s : message %q ; l'horloge y est nommée = %v, attendu %v", c.nom, msg, dit, c.dit)
		}
		if c.dit && !strings.Contains(msg, when.UTC().Format("02/01/2006")) {
			t.Errorf("%s : le message ne donne pas la date que la caméra croit : %q", c.nom, msg)
		}
		if c.dit && len(g.stage) != 0 {
			t.Errorf("%s : quelque chose a été déposé", c.nom)
		}
	}
}

// Une autre panne du réseau ne parle pas de l'horloge.
func TestAutrePanneSansParlerDeLHorloge(t *testing.T) {
	g := newRig(t)
	g.u.BaseURL = func(string) string { return "https://127.0.0.1:1/" } // personne à cette adresse
	if got := g.u.CheckOnce(context.Background()); got != ResNetwork {
		t.Fatalf("résultat %q", got)
	}
	if msg := g.u.Status().Message; strings.Contains(msg, "horloge") {
		t.Fatalf("message %q", msg)
	}
	if clockNote(nil, time.Now()) != "" || clockNote(context.DeadlineExceeded, time.Now()) != "" {
		t.Fatal("clockNote parle de l'horloge sans erreur de date de certificat")
	}
}
