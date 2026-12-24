// Package homenet dit si une adresse est « de la maison » (OpenQIARA Claude
// V19) : sans mot de passe, la page de la caméra ne répond qu'à ces
// adresses-là. Avant, elle répondait à toute adresse, IPv6 publique comprise,
// alors que la page désarme l'alarme et lit les codes du clavier.
//
// Sont de la maison :
//   - la caméra elle-même (boucle locale) ;
//   - les plages privées : 10/8, 172.16/12, 192.168/16, fc00::/7 ;
//   - les plages de lien local : 169.254/16, fe80::/10 ;
//   - 100.64/10, la plage des réseaux privés virtuels de type Tailscale ;
//   - toute adresse d'un sous-réseau d'une interface de la caméra : l'IPv6
//     global que la box annonce au réseau local en fait partie.
//
// Le verdict ne lit que l'adresse de la connexion TCP, que l'on ne peut pas
// falsifier depuis ailleurs ; jamais un en-tête (X-Forwarded-For).
package homenet

import (
	"net"
	"net/netip"
	"sync"
	"time"
)

// fixed : les plages toujours tenues pour la maison.
var fixed = []netip.Prefix{
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("::1/128"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("fc00::/7"),
}

// Un masque d'interface plus large que cela n'est pas un réseau local (lien
// point à point, tunnel, masque absurde) : il ne compte pas, sinon il ferait
// passer Internet pour la maison.
const (
	minBits4 = 8
	minBits6 = 32
)

// keep : durée pendant laquelle la liste des interfaces est gardée.
const keep = 30 * time.Second

// Guard rend le verdict. La valeur zéro lit les interfaces de la machine.
type Guard struct {
	// Interfaces rend les adresses des interfaces, avec leur masque ; nil :
	// net.InterfaceAddrs. Les essais la remplacent.
	Interfaces func() ([]net.Addr, error)

	mu   sync.Mutex
	at   time.Time
	read bool
	nets []netip.Prefix
}

// Home dit si a est une adresse de la maison. Une adresse IPv4 écrite en IPv6
// (::ffff:192.168.1.5) est jugée comme l'adresse IPv4.
func (g *Guard) Home(a netip.Addr) bool {
	if !a.IsValid() {
		return false
	}
	a = a.Unmap().WithZone("")
	for _, p := range fixed {
		if p.Contains(a) {
			return true
		}
	}
	if a.IsUnspecified() || a.IsMulticast() {
		return false
	}
	for _, p := range g.subnets() {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// Remote juge l'adresse distante d'une connexion, « adresse:port » ou adresse
// seule (http.Request.RemoteAddr). Illisible : pas de la maison.
func (g *Guard) Remote(remote string) (netip.Addr, bool) {
	var a netip.Addr
	if ap, err := netip.ParseAddrPort(remote); err == nil {
		a = ap.Addr()
	} else if a, err = netip.ParseAddr(remote); err != nil {
		return netip.Addr{}, false
	}
	return a.Unmap().WithZone(""), g.Home(a)
}

// NetAddr juge l'adresse distante d'une connexion acceptée.
func (g *Guard) NetAddr(a net.Addr) bool {
	if a == nil {
		return false
	}
	_, home := g.Remote(a.String())
	return home
}

// subnets rend les sous-réseaux des interfaces, relus au plus toutes les 30 s
// (les adresses changent : bail DHCP, préfixe IPv6 de la box). Une lecture en
// échec garde la liste précédente.
func (g *Guard) subnets() []netip.Prefix {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.read && time.Since(g.at) < keep {
		return g.nets
	}
	g.read, g.at = true, time.Now()
	list := g.Interfaces
	if list == nil {
		list = net.InterfaceAddrs
	}
	addrs, err := list()
	if err != nil {
		return g.nets
	}
	nets := make([]netip.Prefix, 0, len(addrs))
	for _, ad := range addrs {
		n, ok := ad.(*net.IPNet)
		if !ok {
			continue
		}
		ip, ok := netip.AddrFromSlice(n.IP)
		ones, size := n.Mask.Size()
		if !ok || size == 0 {
			continue
		}
		ip = ip.Unmap()
		if ip.Is4() && size == 128 { // masque écrit sur 16 octets pour une adresse IPv4
			ones -= 96
		}
		if ones < 0 || (ip.Is4() && ones < minBits4) || (ip.Is6() && ones < minBits6) {
			continue
		}
		p, err := ip.Prefix(ones)
		if err != nil {
			continue
		}
		nets = append(nets, p)
	}
	g.nets = nets
	return g.nets
}
