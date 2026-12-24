package homenet

import (
	"errors"
	"net"
	"net/netip"
	"testing"
)

// ifaces simule les adresses des interfaces de la caméra.
func ifaces(cidrs ...string) func() ([]net.Addr, error) {
	return func() ([]net.Addr, error) {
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
}

func TestAdressesDeLaMaison(t *testing.T) {
	g := &Guard{Interfaces: ifaces()} // aucune interface : les plages fixes seules
	for _, tc := range []struct {
		addr string
		home bool
	}{
		// boucle locale
		{"127.0.0.1", true}, {"127.255.255.254", true}, {"::1", true},
		// 10/8
		{"10.0.0.0", true}, {"10.255.255.255", true}, {"9.255.255.255", false}, {"11.0.0.0", false},
		// 172.16/12
		{"172.16.0.0", true}, {"172.31.255.255", true}, {"172.15.255.255", false}, {"172.32.0.0", false},
		// 192.168/16
		{"192.168.0.0", true}, {"192.168.255.255", true}, {"192.167.255.255", false}, {"192.169.0.0", false},
		// 169.254/16
		{"169.254.0.1", true}, {"169.254.255.255", true}, {"169.253.255.255", false}, {"169.255.0.0", false},
		// 100.64/10 (VPN de type Tailscale, CGNAT)
		{"100.64.0.0", true}, {"100.127.255.255", true}, {"100.63.255.255", false}, {"100.128.0.0", false},
		// fe80::/10
		{"fe80::1", true}, {"febf:ffff::1", true}, {"fe7f::1", false}, {"fec0::1", false},
		// fc00::/7
		{"fc00::1", true}, {"fdff:ffff::1", true}, {"fbff::1", false}, {"fe00::1", false},
		// IPv4 mappé IPv6 : jugé comme l'IPv4
		{"::ffff:192.168.1.5", true}, {"::ffff:10.1.2.3", true}, {"::ffff:127.0.0.1", true}, {"::ffff:100.64.0.1", true},
		{"::ffff:8.8.8.8", false}, {"::ffff:172.32.0.1", false},
		// avec une zone
		{"fe80::1%ssv0", true},
		// publiques et particulières
		{"8.8.8.8", false}, {"1.1.1.1", false}, {"192.0.2.1", false}, {"203.0.113.7", false},
		{"2001:db8::1", false}, {"2a01:e0a:1:2::99", false}, {"2606:4700:4700::1111", false},
		{"0.0.0.0", false}, {"::", false}, {"224.0.0.1", false}, {"255.255.255.255", false}, {"ff02::1", false},
		{"64:ff9b::c0a8:105", false}, // NAT64 d'une adresse privée : ce n'est pas elle
	} {
		a, err := netip.ParseAddr(tc.addr)
		if err != nil {
			t.Fatalf("%s : %v", tc.addr, err)
		}
		if got := g.Home(a); got != tc.home {
			t.Errorf("%s : de la maison = %v, attendu %v", tc.addr, got, tc.home)
		}
	}
	if g.Home(netip.Addr{}) {
		t.Error("adresse vide tenue pour une adresse de la maison")
	}
}

func TestSousReseauxDesInterfaces(t *testing.T) {
	g := &Guard{Interfaces: ifaces(
		"192.168.1.20/24",                     // déjà privé
		"2a01:e0a:1:2:aaaa:bbbb:cccc:dddd/64", // IPv6 global annoncé par la box
		"203.0.113.10/24",                     // réseau local en adresses publiques
		"2a01:e0a:9:9::1/128",                 // adresse seule (DHCPv6)
		"198.51.100.1/0", "2001:db8::1/0",     // masques absurdes : ignorés
		"198.51.100.1/7", "2001:db8:ffff::1/24", // trop larges : ignorés
	)}
	for _, tc := range []struct {
		addr string
		home bool
	}{
		{"2a01:e0a:1:2::99", true}, {"2a01:e0a:1:2:ffff:ffff:ffff:ffff", true}, // même /64 que la caméra
		{"2a01:e0a:1:3::99", false}, {"2a01:e0a:1::99", false}, // préfixe voisin
		{"203.0.113.77", true}, {"203.0.114.1", false},
		{"::ffff:203.0.113.77", true},
		{"2a01:e0a:9:9::1", true}, {"2a01:e0a:9:9::2", false},
		{"198.51.100.200", false}, {"8.8.8.8", false}, {"2001:db8::2", false}, {"2001:db8:ff00::1", false},
		{"192.168.1.5", true}, {"10.0.0.1", true},
	} {
		if got := g.Home(netip.MustParseAddr(tc.addr)); got != tc.home {
			t.Errorf("%s : de la maison = %v, attendu %v", tc.addr, got, tc.home)
		}
	}
}

func TestAdresseDistanteDUneConnexion(t *testing.T) {
	g := &Guard{Interfaces: ifaces("2a01:e0a:1:2::20/64")}
	for remote, home := range map[string]bool{
		"192.168.1.5:51234":          true,
		"[::ffff:192.168.1.5]:51234": true,
		"[fe80::1%ssv0]:80":          true,
		"[2a01:e0a:1:2::99]:443":     true,
		"127.0.0.1:1":                true,
		"8.8.8.8:51234":              false,
		"[::ffff:8.8.8.8]:51234":     false,
		"[2a01:e0a:1:3::99]:443":     false,
		"192.168.1.5":                true, // sans port
		"":                           false,
		"@":                          false,
		"maison.local:80":            false, // un nom n'est pas une adresse
		"192.168.1.5:80, 10.0.0.1":   false,
		"999.1.1.1:80":               false,
	} {
		if _, got := g.Remote(remote); got != home {
			t.Errorf("%q : de la maison = %v, attendu %v", remote, got, home)
		}
	}
	if !g.NetAddr(&net.TCPAddr{IP: net.ParseIP("192.168.1.5"), Port: 554}) || g.NetAddr(&net.TCPAddr{IP: net.ParseIP("8.8.8.8"), Port: 554}) || g.NetAddr(nil) {
		t.Error("NetAddr")
	}
}

// Les interfaces illisibles : les plages fixes servent toujours, rien d'autre.
func TestInterfacesIllisibles(t *testing.T) {
	g := &Guard{Interfaces: func() ([]net.Addr, error) { return nil, errors.New("essai") }}
	if !g.Home(netip.MustParseAddr("192.168.1.5")) || g.Home(netip.MustParseAddr("2a01:e0a:1:2::99")) {
		t.Fatal("interfaces illisibles")
	}
}

// Les interfaces ne sont pas relues à chaque demande, et jamais pour une
// adresse des plages fixes.
func TestInterfacesGardeesUnMoment(t *testing.T) {
	n := 0
	g := &Guard{Interfaces: func() ([]net.Addr, error) { n++; return ifaces("203.0.113.10/24")() }}
	for i := 0; i < 50; i++ {
		g.Home(netip.MustParseAddr("192.168.1.5"))
	}
	if n != 0 {
		t.Fatalf("interfaces lues %d fois pour une adresse privée", n)
	}
	for i := 0; i < 50; i++ {
		if !g.Home(netip.MustParseAddr("203.0.113.77")) || g.Home(netip.MustParseAddr("8.8.8.8")) {
			t.Fatal("verdict")
		}
	}
	if n != 1 {
		t.Fatalf("interfaces lues %d fois en un instant, 1 attendue", n)
	}
}

// Sans rien régler, les vraies interfaces de la machine servent, sans erreur.
func TestVraiesInterfaces(t *testing.T) {
	g := &Guard{}
	if !g.Home(netip.MustParseAddr("127.0.0.1")) {
		t.Fatal("boucle locale")
	}
	g.Home(netip.MustParseAddr("192.0.2.1")) // lit les interfaces : le verdict dépend de la machine
	if g.Home(netip.MustParseAddr("ff02::1")) {
		t.Fatal("multidiffusion tenue pour une adresse de la maison")
	}
}
