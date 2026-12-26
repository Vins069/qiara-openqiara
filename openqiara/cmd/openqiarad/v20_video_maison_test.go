package main

// V20, lot 2, constat X-01 (D-001) : la vidéo RTSP reste réservée à la maison,
// qu'un mot de passe soit réglé sur la page ou non.

import (
	"net"
	"os"
	"strings"
	"testing"

	"github.com/caligone/openqiara/internal/homenet"
)

var adressesVideo = map[string]bool{ // adresse : de la maison
	"127.0.0.1": true, "192.168.1.50": true, "10.1.2.3": true, "172.20.1.2": true, "169.254.3.4": true,
	"100.100.1.1": true, // réseau privé virtuel de type Tailscale
	"fe80::1":     true, "fd00::5": true, "::ffff:192.168.1.50": true,
	"2a01:e0a:1:2::99": true, // IPv6 global du même réseau que la caméra
	"203.0.113.9":      false, "2001:db8:7::9": false, "2a01:e0a:1:3::99": false, "100.128.0.1": false, "::ffff:203.0.113.9": false,
}

func gardeMaison() *homenet.Guard {
	return &homenet.Guard{Interfaces: func() ([]net.Addr, error) {
		_, n, _ := net.ParseCIDR("2a01:e0a:1:2::/64")
		return []net.Addr{&net.IPNet{IP: net.ParseIP("2a01:e0a:1:2::20"), Mask: n.Mask}}, nil
	}}
}

func TestVideoReserveeALaMaison(t *testing.T) {
	ferme, ouvert := rtspMaison(false, gardeMaison(), nil), rtspMaison(true, gardeMaison(), nil)
	for ip, maison := range adressesVideo {
		a := &net.TCPAddr{IP: net.ParseIP(ip), Port: 51000}
		if got := ferme(a); got != maison {
			t.Errorf("%s : vidéo servie = %v, attendu %v", ip, got, maison)
		}
		if !ouvert(a) {
			t.Errorf("%s : refusée alors que rtsp.allow_remote l'ouvre à tous", ip)
		}
	}
	if ferme(nil) {
		t.Error("adresse inconnue servie")
	}
}

// Les trois raccords que le lot 3 fait dans main.go.
func TestRaccordsDuLot3(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct{ constat, appel, dit string }{
		{"X-01", "rtspMaison(", "main.go pose encore l'ancien filtre rtspAccept : un mot de passe ouvre la vidéo à toute adresse"},
		{"G-02", "OnAlarmOrder", "main.go ne rend pas l'échec d'un ordre d'alarme à la page"},
		{"G-03", "SetAlarmModeInService(", "main.go ne dit pas à la page le mode d'alarme réellement lancé"},
	} {
		t.Run(r.constat, func(t *testing.T) {
			if !strings.Contains(string(src), r.appel) {
				t.Error(r.dit)
			}
		})
	}
}
