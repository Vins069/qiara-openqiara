package web

import (
	"net"
	"net/http"
	"slices"
	"strings"
	"time"
)

// blockOtherSites keeps the websites a user has open in their browser from
// driving the camera: the browser sits on the LAN, so any page could ask it
// to disarm the alarm. Requests that do not come from a browser carry no
// Origin and go through.
//
//   - An order (POST, PUT, DELETE) from another site's page is refused. A GET
//     is served, but with no CORS header the browser hides it from the page.
//   - Without an admin password, so is any request naming the camera by a
//     domain that is not a home network's: a site can point its own domain at
//     the camera's IP (DNS rebinding) and pass for the camera's page. With a
//     password, that site has no credentials to send, and a reverse proxy
//     under its own domain keeps working.
//   - Sans mot de passe, toute demande qui ne vient pas d'une adresse de la
//     maison est refusée aussi (internal/homenet), quelle que soit la route :
//     la page désarme l'alarme et lit les codes du clavier, et répondait à
//     toute adresse, IPv6 publique de la caméra comprise. Seule l'adresse de la
//     connexion est lue, jamais un en-tête comme X-Forwarded-For. Avec un mot
//     de passe, rien ne change. V20 : la plupart sont coupées dès l'acceptation
//     (accept.go) ; ce contrôle-ci vaut pour les connexions déjà ouvertes.
func (s *Server) blockOtherSites(next http.Handler) http.Handler {
	crossOrigin := http.NewCrossOriginProtection()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := crossOrigin.Check(r); err != nil {
			s.log.Warn("order from another site refused", "path", r.URL.Path)
			writeErr(w, http.StatusForbidden, "ordre refusé : il vient d'un autre site que la page de la caméra")
			return
		}
		open := !s.store.Get().Admin.AuthEnabled()
		if open {
			if from, home := s.home.Remote(r.RemoteAddr); !home {
				s.noteOutsider(from.String(), r.URL.Path, "no admin password is set")
				who := ""
				if from.IsValid() {
					who = " (votre adresse : " + from.String() + ")"
				}
				writeErr(w, http.StatusForbidden, "accès refusé : aucun mot de passe n'est réglé sur cette caméra, et sa page ne répond alors qu'aux appareils du réseau de la maison"+who+
					". Pour un accès distant, réglez d'abord un mot de passe depuis la maison (page Configuration, « Nouveau mot de passe admin »), ou passez par un VPN.")
				return
			}
		}
		if open && !fromCamera(r) && !homeName(r.Host) {
			writeErr(w, http.StatusForbidden, "adresse refusée : ouvrez http://openqiara.local ou l'adresse IP de la caméra, ou choisissez d'abord un mot de passe dans les réglages")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// fromCamera tells whether the request comes from the camera itself: boot.sh
// points the vendor daemons' dead cloud, by its name, at openqiarad.
func fromCamera(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	return err == nil && net.ParseIP(host).IsLoopback()
}

// homeDomains are the domains routers give their network. None can be bought,
// unlike .box.
var homeDomains = []string{"local", "lan", "home", "internal", "localdomain", "home.arpa"}

// homeName tells whether a Host header is an IP address, a bare name or a
// name of the home network, none of which a website can own.
func homeName(hostPort string) bool {
	host := hostPort
	if h, _, err := net.SplitHostPort(hostPort); err == nil {
		host = h
	}
	host = strings.ToLower(strings.TrimSuffix(strings.Trim(host, "[]"), "."))
	if !strings.Contains(host, ".") || net.ParseIP(host) != nil {
		return true
	}
	return slices.ContainsFunc(homeDomains, func(d string) bool { return strings.HasSuffix(host, "."+d) })
}

// noteOutsider dit au journal une demande refusée parce qu'elle vient d'hors
// de la maison, une ligne par minute au plus (avec le nombre de refus depuis
// la précédente) : un balayage d'Internet ne doit pas remplir le journal.
func (s *Server) noteOutsider(from, path, why string) {
	n := s.outsiders.Add(1)
	now := time.Now().Unix()
	last := s.outsiderSaid.Load()
	if now-last < 60 || !s.outsiderSaid.CompareAndSwap(last, now) {
		return
	}
	s.outsiders.Add(-n)
	s.log.Warn("request from outside the home network refused: "+why, "from", from, "path", path, "refused", n)
}
