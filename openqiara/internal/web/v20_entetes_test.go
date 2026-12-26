package web

// V20, lot 2, constats X-08 et P-24 (D-005) : en-têtes de protection de la page.

import (
	"net/http"
	"strings"
	"testing"

	"github.com/caligone/openqiara/internal/config"
)

func TestEnTetesDeProtection(t *testing.T) {
	for _, motDePasse := range []string{"", "secret"} {
		s, h := maison(t, motDePasse, "192.168.1.20/24")
		for _, c := range []struct{ remote, path string }{
			{"192.168.1.5:4000", "/"}, {"192.168.1.5:4000", "/api/v1/status"}, {"192.168.1.5:4000", "/api/v1/kpd/codes"},
			{"192.168.1.5:4000", "/api/v1/inconnue"}, {"203.0.113.9:4000", "/api/v1/status"}, // refus et 401 compris
		} {
			r := depuis(h, c.remote, "GET", c.path, "", nil)
			veut := map[string]string{"X-Frame-Options": "DENY", "Content-Security-Policy": "frame-ancestors 'none'",
				"X-Content-Type-Options": "nosniff", "Referrer-Policy": "same-origin", "Cache-Control": ""}
			if strings.HasPrefix(c.path, "/api/") {
				veut["Cache-Control"] = "no-store"
			}
			for k, v := range veut {
				if got := r.Header().Get(k); got != v {
					t.Errorf("mot de passe %q, %s depuis %s (code %d) : %s = %q, attendu %q", motDePasse, c.path, c.remote, r.Code, k, got, v)
				}
			}
		}
		// Le réglage par fichier rend la page encadrable, et rien d'autre ne change.
		if err := s.store.Update(func(c *config.Config) { c.Web.AllowFraming = true }); err != nil {
			t.Fatal(err)
		}
		r := depuis(h, "192.168.1.5:4000", "GET", "/", "", nil)
		if r.Header().Get("X-Frame-Options") != "" || r.Header().Get("Content-Security-Policy") != "" || r.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("web.allow_framing : %v", r.Header())
		}
	}
}

// Le réglage n'est ni montré ni modifiable par la page : une page piégée ne
// peut pas l'ouvrir elle-même.
func TestEncadrementParFichierSeulement(t *testing.T) {
	s, h := maison(t, "", "192.168.1.20/24")
	r := depuis(h, "192.168.1.5:4000", "PUT", "/api/v1/config/web", `{"enabled":true,"allow_framing":true}`, nil)
	if r.Code != http.StatusOK || s.store.Get().Web.AllowFraming {
		t.Errorf("code %d, allow_framing = %v", r.Code, s.store.Get().Web.AllowFraming)
	}
}
