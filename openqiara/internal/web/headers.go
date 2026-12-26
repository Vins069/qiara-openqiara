package web

import (
	"net/http"
	"strings"
)

// protectHeaders pose les en-têtes de protection sur toutes les réponses,
// refus et demandes de mot de passe compris (V20, constats X-08 et P-24).
//
//   - Aucune autre page ne peut afficher celle de la caméra dans un cadre : un
//     site piégé y faisait cliquer sur « Désarmer » sans qu'on le voie. Le
//     réglage web.allow_framing, par fichier, le permet de nouveau (D-005).
//   - Le navigateur ne devine pas le type d'une réponse, et ne garde pas celles
//     de l'API, où passent les codes du clavier.
//   - L'adresse de la caméra n'est pas donnée aux autres sites. « same-origin »
//     et non « no-referrer » : avec ce dernier, un navigateur peut écrire
//     « Origin: null » sur les ordres de la page, que blockOtherSites refuse.
func (s *Server) protectHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		if !s.store.Get().Web.AllowFraming {
			h.Set("X-Frame-Options", "DENY")
			h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		}
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}
