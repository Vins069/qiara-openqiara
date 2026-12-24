package rtspserver

import (
	"log/slog"
	"net"
	"sync/atomic"
	"time"
)

// acceptListener ferme, dès l'acceptation, les connexions dont l'adresse
// distante est refusée par accept (OpenQIARA Claude V19 : sans mot de passe
// sur la page, le flux RTSP, qui n'a pas d'authentification, ne se donne
// qu'aux adresses de la maison). Rien d'autre n'est touché : une connexion
// acceptée est rendue telle quelle à gortsplib, et le flux passe comme avant.
type acceptListener struct {
	net.Listener
	accept func(net.Addr) bool
	log    *slog.Logger

	refused atomic.Int64 // depuis la dernière ligne de journal
	said    atomic.Int64 // date de cette ligne, en secondes
}

func (l *acceptListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if l.accept(c.RemoteAddr()) {
			return c, nil
		}
		from := c.RemoteAddr().String()
		_ = c.Close()
		// une ligne par minute au plus : un balayage ne remplit pas le journal
		n := l.refused.Add(1)
		now, last := time.Now().Unix(), l.said.Load()
		if now-last >= 60 && l.said.CompareAndSwap(last, now) {
			l.refused.Add(-n)
			l.log.Warn("rtsp: connexion refusée, adresse hors du réseau de la maison (aucun mot de passe réglé sur la page)", "adresse", from, "refus", n)
		}
	}
}

// listenAccept rend la fonction d'écoute de gortsplib qui pose le filtre.
func listenAccept(accept func(net.Addr) bool, log *slog.Logger) func(network, address string) (net.Listener, error) {
	return func(network, address string) (net.Listener, error) {
		ln, err := net.Listen(network, address)
		if err != nil {
			return nil, err
		}
		return &acceptListener{Listener: ln, accept: accept, log: log}, nil
	}
}
