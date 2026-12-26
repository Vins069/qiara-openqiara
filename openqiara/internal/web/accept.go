package web

import (
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
)

// maxOutsideConns : connexions ouvertes à la fois par des adresses hors de la
// maison, quand un mot de passe leur ouvre la page. L'autre moitié des
// maxConns places reste à la maison, quoi que fasse l'extérieur.
const maxOutsideConns = maxConns / 2

// listen pose sur l'écoute de la page le tri des adresses, puis le plafond de
// connexions. Dans cet ordre (V20, constats X-09 et CF-04) : en V19, 128
// connexions muettes d'une adresse refusée prenaient toutes les places, et la
// page attendait dix secondes.
func (s *Server) listen(ln net.Listener, max int) net.Listener {
	return limitConns(&homeListener{Listener: ln, s: s}, max)
}

// homeListener rend telles quelles les connexions de la maison. Une adresse
// extérieure est coupée dès l'acceptation, sans réponse, si aucun mot de passe
// n'est réglé, ou si l'extérieur tient déjà maxOutsideConns connexions.
// blockOtherSites garde le même refus pour une connexion déjà ouverte.
type homeListener struct {
	net.Listener
	s       *Server
	outside atomic.Int64
}

func (l *homeListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		from, home := l.s.home.Remote(c.RemoteAddr().String())
		if home {
			return c, nil
		}
		why := "no admin password is set"
		if l.s.store.Get().Admin.AuthEnabled() {
			if l.outside.Add(1) <= maxOutsideConns {
				return &outsideConn{Conn: c, leave: sync.OnceFunc(func() { l.outside.Add(-1) })}, nil
			}
			l.outside.Add(-1)
			why = "too many connections from outside"
		}
		_ = c.Close()
		l.s.noteOutsider(from.String(), "", why)
	}
}

// outsideConn rend sa place quand elle se ferme.
type outsideConn struct {
	net.Conn
	leave func()
}

func (c *outsideConn) Close() error {
	defer c.leave()
	return c.Conn.Close()
}

// fromOtherSite dit si une lecture vient de la page d'un autre site, d'après ce
// que le navigateur en dit : Sec-Fetch-Site s'il l'envoie, sinon Origin ou
// Referer. Sans aucun des trois (application, script, page de la caméra), non :
// un site qui cache sa provenance passe donc encore. Même règle que
// http.CrossOriginProtection, qui ne juge que les ordres.
func fromOtherSite(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "same-origin", "none":
		return false
	case "":
	default:
		return true
	}
	from := r.Header.Get("Origin")
	if from == "" {
		from = r.Header.Get("Referer")
	}
	if from == "" {
		return false
	}
	u, err := url.Parse(from)
	return err != nil || !strings.EqualFold(u.Host, r.Host)
}
