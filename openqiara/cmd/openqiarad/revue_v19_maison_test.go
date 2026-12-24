package main

// Revue V19 (lot A), constat E3-02 : le filtre des connexions RTSP suit le mot
// de passe de la page.

import (
	"net"
	"testing"

	"github.com/caligone/openqiara/internal/homenet"
)

func TestFiltreRTSPSuitLeMotDePasse(t *testing.T) {
	home := &homenet.Guard{Interfaces: func() ([]net.Addr, error) {
		_, n, _ := net.ParseCIDR("2a01:e0a:1:2::/64")
		return []net.Addr{&net.IPNet{IP: net.ParseIP("2a01:e0a:1:2::20"), Mask: n.Mask}}, nil
	}}
	password := false
	accept := rtspAccept(func() bool { return password }, home)
	tcp := func(ip string) net.Addr { return &net.TCPAddr{IP: net.ParseIP(ip), Port: 51000} }
	for ip, maison := range map[string]bool{
		"127.0.0.1": true, "192.168.1.50": true, "10.1.2.3": true, "100.100.1.1": true, "fe80::1": true, "fd00::5": true,
		"2a01:e0a:1:2::99": true, // IPv6 global du même réseau que la caméra
		"203.0.113.9":      false, "2001:db8::9": false, "2a01:e0a:1:3::99": false,
	} {
		password = false
		if got := accept(tcp(ip)); got != maison {
			t.Errorf("sans mot de passe, %s : servi = %v, attendu %v", ip, got, maison)
		}
		password = true
		if !accept(tcp(ip)) {
			t.Errorf("avec un mot de passe, %s refusé : le comportement d'avant doit rester", ip)
		}
	}
	password = false
	if accept(nil) {
		t.Error("adresse inconnue servie sans mot de passe")
	}
}
