package web

// Revue V19 (lot A), constat E3-02 de l'audit de sécurité : sans mot de passe,
// la page (toutes ses routes, API, flux d'événements et vidéo compris) ne
// répond qu'aux adresses de la maison. Avec un mot de passe, rien ne change.

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/caligone/openqiara/internal/config"
)

// maison : un serveur dont la caméra a les interfaces données (simulées).
func maison(t *testing.T, password string, cidrs ...string) (*Server, http.Handler) {
	t.Helper()
	s, mux := newTestServerAndMux(t, nil)
	s.home.Interfaces = func() ([]net.Addr, error) {
		var out []net.Addr
		for _, c := range cidrs {
			ip, n, err := net.ParseCIDR(c)
			if err != nil {
				return nil, err
			}
			out = append(out, &net.IPNet{IP: ip, Mask: n.Mask})
		}
		return out, nil
	}
	if password != "" {
		hash, err := config.HashAdminPassword(password)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.store.Update(func(c *config.Config) { c.Admin.PasswordHash = hash }); err != nil {
			t.Fatal(err)
		}
	}
	return s, s.handler(mux)
}

func depuis(h http.Handler, remote, method, path, body string, prepare func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = remote
	req.Host = "192.168.1.20"
	if strings.Contains(remote, "2a01") || strings.Contains(remote, "2001") {
		req.Host = "[2a01:e0a:1:2::20]"
	}
	if prepare != nil {
		prepare(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

var sources = []struct {
	nom, remote string
	maison      bool
}{
	{"la caméra elle-même", "127.0.0.1:40000", true},
	{"la caméra elle-même en IPv6", "[::1]:40000", true},
	{"réseau local 192.168", "192.168.1.50:40000", true},
	{"réseau local 10", "10.0.0.7:40000", true},
	{"réseau local 172.16", "172.20.1.2:40000", true},
	{"IPv4 du réseau local écrite en IPv6", "[::ffff:192.168.1.50]:40000", true},
	{"lien local IPv4", "169.254.3.4:40000", true},
	{"lien local IPv6", "[fe80::1c2:3ff:fe04:506%ssv0]:40000", true},
	{"adresse locale unique IPv6", "[fd12:3456:789a::5]:40000", true},
	{"réseau privé virtuel 100.64", "100.101.102.103:40000", true},
	{"IPv6 global du même réseau que la caméra", "[2a01:e0a:1:2:1111:2222:3333:4444]:40000", true},
	{"IPv4 publique", "203.0.113.9:40000", false},
	{"IPv4 publique écrite en IPv6", "[::ffff:203.0.113.9]:40000", false},
	{"IPv6 publique étrangère", "[2001:db8:7::9]:40000", false},
	{"IPv6 du préfixe voisin", "[2a01:e0a:1:3::9]:40000", false},
	{"juste hors de 100.64/10", "100.128.0.1:40000", false},
	{"juste hors de 172.16/12", "172.32.0.1:40000", false},
	{"adresse illisible", "ailleurs", false},
}

func TestSansMotDePasseLaPageNeRepondQuALaMaison(t *testing.T) {
	_, h := maison(t, "", "192.168.1.20/24", "2a01:e0a:1:2::20/64", "fe80::20/64")
	routes := []struct{ method, path, body string }{
		{"GET", "/", ""},
		{"GET", "/api/v1/status", ""},
		{"GET", "/api/v1/config", ""},
		{"GET", "/api/v1/kpd/codes", ""},
		{"GET", "/api/v1/update/signed", ""},
		{"POST", "/api/v1/commands/alarm", `{"action":"disarm"}`},
		{"PUT", "/api/v1/config/mqtt", `{"broker":"tcp://ailleurs.example:1883"}`},
		{"DELETE", "/api/v1/config/admin", ""},
		{"GET", "/api/v1/events", ""},
		{"GET", "/stream/index.m3u8", ""},
		{"GET", "/api/v1/inconnue", ""},
		{"GET", "/api/status", ""},
	}
	for _, src := range sources {
		for _, rt := range routes {
			if src.maison && rt.path == "/api/v1/events" {
				continue // le flux d'événements ne finit pas : essai à part
			}
			rec := depuis(h, src.remote, rt.method, rt.path, rt.body, nil)
			refuse := rec.Code == http.StatusForbidden && strings.Contains(rec.Body.String(), "mot de passe")
			if refuse == src.maison {
				t.Errorf("%s, %s %s : code %d, refusé = %v, attendu %v (%s)", src.nom, rt.method, rt.path, rec.Code, refuse, !src.maison, strings.TrimSpace(rec.Body.String()))
			}
		}
	}
}

// Le message de refus est en français, dit pourquoi et quoi faire.
func TestMessageDuRefusHorsDeLaMaison(t *testing.T) {
	_, h := maison(t, "")
	rec := depuis(h, "203.0.113.9:40000", "GET", "/api/v1/status", "", nil)
	for _, mot := range []string{"mot de passe", "réseau de la maison", "203.0.113.9"} {
		if !strings.Contains(rec.Body.String(), mot) {
			t.Errorf("message sans %q : %s", mot, rec.Body.String())
		}
	}
	if rec.Code != http.StatusForbidden || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Errorf("code %d, type %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}

// Avec un mot de passe, rien ne change : toute adresse est servie si elle le
// donne, et reçoit 401 sinon, comme avant.
func TestAvecMotDePasseRienNeChange(t *testing.T) {
	_, h := maison(t, "secret", "192.168.1.20/24", "2a01:e0a:1:2::20/64")
	for _, src := range sources {
		if src.remote == "ailleurs" {
			continue
		}
		rec := depuis(h, src.remote, "POST", "/api/v1/commands/alarm", `{"action":"disarm"}`, nil)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s, sans le mot de passe : code %d, 401 attendu", src.nom, rec.Code)
		}
	}
	// le bon mot de passe ouvre la page d'où que l'on vienne, le mauvais jamais
	// (le calcul du mot de passe est lent : trois provenances suffisent)
	for _, remote := range []string{"192.168.1.50:40000", "203.0.113.9:40000", "[2001:db8:7::9]:40000"} {
		rec := depuis(h, remote, "GET", "/api/v1/status", "", func(r *http.Request) { r.SetBasicAuth("admin", "secret") })
		if rec.Code != http.StatusOK {
			t.Errorf("%s, avec le mot de passe : code %d", remote, rec.Code)
		}
	}
	rec := depuis(h, "203.0.113.9:40000", "GET", "/api/v1/status", "", func(r *http.Request) { r.SetBasicAuth("admin", "faux") })
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("mauvais mot de passe : code %d, 401 attendu", rec.Code)
	}
}

// X-Forwarded-For et consorts ne comptent pas : seule l'adresse de la
// connexion est lue.
func TestEnTetesDeMandataireIgnores(t *testing.T) {
	_, h := maison(t, "", "192.168.1.20/24")
	local := func(r *http.Request) {
		r.Header.Set("X-Forwarded-For", "192.168.1.50")
		r.Header.Set("X-Real-IP", "192.168.1.50")
		r.Header.Set("Forwarded", "for=192.168.1.50")
	}
	if rec := depuis(h, "203.0.113.9:40000", "GET", "/api/v1/status", "", local); rec.Code != http.StatusForbidden {
		t.Errorf("adresse publique qui se dit du réseau local : code %d", rec.Code)
	}
	public := func(r *http.Request) { r.Header.Set("X-Forwarded-For", "203.0.113.9") }
	if rec := depuis(h, "192.168.1.50:40000", "GET", "/api/v1/status", "", public); rec.Code != http.StatusOK {
		t.Errorf("mandataire du réseau local : code %d", rec.Code)
	}
}

// Le flux d'événements est servi à la maison (et refusé ailleurs, essai de la
// table).
func TestFluxDEvenementsALaMaison(t *testing.T) {
	_, h := maison(t, "")
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest("GET", "/api/v1/events", nil).WithContext(ctx)
	req.RemoteAddr, req.Host = "192.168.1.50:40000", "192.168.1.20"
	rec := httptest.NewRecorder()
	fini := make(chan struct{})
	go func() { h.ServeHTTP(rec, req); close(fini) }()
	time.Sleep(100 * time.Millisecond)
	cancel()
	<-fini
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), ": connected") {
		t.Fatalf("flux d'événements depuis la maison : code %d, corps %q", rec.Code, rec.Body.String())
	}
}

// Le mot de passe retiré, la page se referme sur la maison ; réglé, elle se
// rouvre à qui le donne.
func TestLeFiltreSuitLeMotDePasse(t *testing.T) {
	s, h := maison(t, "")
	if rec := depuis(h, "203.0.113.9:1", "GET", "/api/v1/status", "", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("sans mot de passe : %d", rec.Code)
	}
	hash, _ := config.HashAdminPassword("secret")
	_ = s.store.Update(func(c *config.Config) { c.Admin.PasswordHash = hash })
	if rec := depuis(h, "203.0.113.9:1", "GET", "/api/v1/status", "", func(r *http.Request) { r.SetBasicAuth("admin", "secret") }); rec.Code != http.StatusOK {
		t.Fatalf("mot de passe réglé et donné : %d", rec.Code)
	}
	_ = s.store.Update(func(c *config.Config) { c.Admin.PasswordHash = "" })
	if rec := depuis(h, "203.0.113.9:1", "GET", "/api/v1/status", "", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("mot de passe retiré : %d", rec.Code)
	}
}
