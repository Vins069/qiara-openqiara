package main

import (
	"net"

	"github.com/caligone/openqiara/internal/homenet"
)

// rtspAccept est le filtre posé à l'acceptation des connexions RTSP
// (rtspserver.Config.Accept) : le même que celui de la page. Tant qu'aucun mot
// de passe n'est réglé sur la page, seules les adresses de la maison sont
// servies (internal/homenet) ; avec un mot de passe, toute adresse l'est,
// comme avant. Le flux RTSP lui-même n'a pas d'authentification.
func rtspAccept(passwordSet func() bool, home *homenet.Guard) func(net.Addr) bool {
	return func(remote net.Addr) bool {
		return passwordSet() || home.NetAddr(remote)
	}
}
