package main

import (
	"log/slog"
	"net"

	"github.com/caligone/openqiara/internal/homenet"
)

// rtspMaison est le filtre RTSP de la V20 (constat X-01, décision D-001) : la
// vidéo, qui n'a pas de mot de passe, ne se donne qu'aux adresses de la maison
// (réseau local et VPN de type Tailscale compris), qu'un mot de passe soit réglé
// sur la page ou non. allowRemote (rtsp.allow_remote, par fichier, faux par
// défaut) l'ouvre à toute adresse, pour qui l'expose exprès ; c'est dit au
// journal. Le filtre juge la connexion, jamais le flux : l'image ne change pas.
func rtspMaison(allowRemote bool, home *homenet.Guard, log *slog.Logger) func(net.Addr) bool {
	if !allowRemote {
		return home.NetAddr
	}
	if log != nil {
		log.Warn("rtsp: vidéo ouverte à toute adresse, sans mot de passe (rtsp.allow_remote)")
	}
	return func(net.Addr) bool { return true }
}
