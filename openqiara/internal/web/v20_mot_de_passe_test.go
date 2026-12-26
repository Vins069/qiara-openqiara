package web

// V20, lot 2, constats P-05, X-10 et G-19 (demande amont 126) : le mot de passe
// de la page est calculé une fois et non à chaque requête, l'ancien ne vaut plus
// rien dès le changement, et les essais faux sont freinés sans jamais gêner le
// propriétaire.

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/caligone/openqiara/internal/config"
)

const chezMoi, intrus = "192.168.1.50:4000", "203.0.113.9:4000"

func essai(h http.Handler, remote, motDePasse string) int {
	return depuis(h, remote, "GET", "/api/v1/status", "", func(r *http.Request) { r.SetBasicAuth("admin", motDePasse) }).Code
}

// unCalcul mesure un calcul de mot de passe sur cette machine.
func unCalcul(t *testing.T) time.Duration {
	t.Helper()
	hash, err := config.HashAdminPassword("secret")
	if err != nil {
		t.Fatal(err)
	}
	d := time.Now()
	config.AdminConfig{PasswordHash: hash}.CheckPassword("faux")
	return time.Since(d)
}

func TestMotDePasseCalculeUneSeuleFois(t *testing.T) {
	_, h := maison(t, "secret", "192.168.1.20/24")
	un := unCalcul(t)
	d := time.Now()
	for i := 0; i < 40; i++ {
		if code := essai(h, chezMoi, "secret"); code != http.StatusOK {
			t.Fatalf("requête %d : code %d", i+1, code)
		}
	}
	if total := time.Since(d); total > 15*un {
		t.Errorf("40 requêtes avec le bon mot de passe : %v, soit %.0f calculs de %v ; un seul attendu", total.Round(time.Millisecond), float64(total)/float64(un), un.Round(time.Millisecond))
	}
}

func TestAncienMotDePasseRefuseDesLeChangement(t *testing.T) {
	s, h := maison(t, "ancien-secret", "192.168.1.20/24")
	attendu := func(quand, mdp string, code int) {
		t.Helper()
		if got := essai(h, chezMoi, mdp); got != code {
			t.Errorf("%s, « %s » : code %d, attendu %d", quand, mdp, got, code)
		}
	}
	change := func(methode, corps, avec string) {
		t.Helper()
		if r := depuis(h, chezMoi, methode, "/api/v1/config/admin", corps, func(r *http.Request) { r.SetBasicAuth("admin", avec) }); r.Code != http.StatusOK {
			t.Fatalf("%s : %d %s", methode, r.Code, r.Body)
		}
	}
	attendu("avant", "ancien-secret", 200)
	change("PUT", `{"password":"nouveau-secret"}`, "ancien-secret")
	attendu("changé par la page", "ancien-secret", 401)
	attendu("changé par la page", "nouveau-secret", 200)
	attendu("changé par la page", "", 401)
	// changé autrement que par la page (fichier relu, autre code) : pareil
	hash, _ := config.HashAdminPassword("troisieme-secret")
	_ = s.store.Update(func(c *config.Config) { c.Admin.PasswordHash = hash })
	attendu("changé ailleurs", "nouveau-secret", 401)
	attendu("changé ailleurs", "troisieme-secret", 200)
	change("DELETE", "", "troisieme-secret")
	attendu("retiré", "n'importe quoi", 200)
	change("PUT", `{"password":"quatrieme-secret"}`, "")
	attendu("remis", "troisieme-secret", 401)
	attendu("remis", "quatrieme-secret", 200)
	// un bon mot de passe ne sert pas sous un autre nom d'utilisateur
	if r := depuis(h, chezMoi, "GET", "/api/v1/status", "", func(r *http.Request) { r.SetBasicAuth("root", "quatrieme-secret") }); r.Code != 401 {
		t.Errorf("autre nom d'utilisateur : code %d", r.Code)
	}
}

func TestFreinAuxEssaisFaux(t *testing.T) {
	_, h := maison(t, "secret", "192.168.1.20/24")
	for i := 0; i < 5; i++ {
		if code := essai(h, intrus, "faux"+strconv.Itoa(i)); code != http.StatusUnauthorized {
			t.Fatalf("essai faux : code %d", code)
		}
	}
	d := time.Now()
	for i := 5; i < 7; i++ {
		essai(h, intrus, "faux"+strconv.Itoa(i))
	}
	if total := time.Since(d); total < 2*time.Second {
		t.Errorf("deux essais après cinq échecs : %v, au moins 2 s attendues", total.Round(time.Millisecond))
	}
}

// Dix essais faux en même temps, sans arrêt, depuis une adresse : le
// propriétaire entre aussitôt, d'ailleurs comme de cette adresse-là.
func TestLeFreinNeGeneJamaisLeProprietaire(t *testing.T) {
	_, h := maison(t, "secret", "192.168.1.20/24")
	un := unCalcul(t)
	ctx, stop := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := 0; ctx.Err() == nil; n++ {
				req := httptest.NewRequest("GET", "/api/v1/status", nil).WithContext(ctx)
				req.RemoteAddr, req.Host = intrus, "192.168.1.20"
				req.SetBasicAuth("admin", "faux"+strconv.Itoa(n))
				h.ServeHTTP(httptest.NewRecorder(), req)
			}
		}()
	}
	defer func() { stop(); wg.Wait() }()
	time.Sleep(10 * un) // les cinq premiers échecs sont passés
	entre := func(quoi, remote string, max time.Duration) {
		t.Helper()
		d := time.Now()
		if code := essai(h, remote, "secret"); code != http.StatusOK || time.Since(d) > max {
			t.Errorf("%s : code %d en %v, %v au plus attendu", quoi, code, time.Since(d).Round(time.Millisecond), max.Round(time.Millisecond))
		}
	}
	entre("première entrée, d'une autre adresse", chezMoi, 4*un+200*time.Millisecond) // au pire un calcul en cours, puis le sien
	entre("ensuite, de la même adresse que l'intrus", intrus, 100*time.Millisecond)
	entre("ensuite, d'une adresse jamais vue", "198.51.100.7:4000", 100*time.Millisecond)
}

// Une page qui s'ouvre envoie ses requêtes ensemble : un seul calcul pour toutes.
func TestRequetesDUnePageUnSeulCalcul(t *testing.T) {
	_, h := maison(t, "secret", "192.168.1.20/24")
	un := unCalcul(t)
	d := time.Now()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if code := essai(h, chezMoi, "secret"); code != http.StatusOK {
				t.Errorf("code %d", code)
			}
		}()
	}
	wg.Wait()
	if total := time.Since(d); total > 4*un {
		t.Errorf("8 requêtes ensemble : %v pour un calcul de %v", total.Round(time.Millisecond), un.Round(time.Millisecond))
	}
}

// La mémoire des adresses est bornée, et un /64 IPv6 compte pour une adresse.
func TestMemoireDesEssaisBornee(t *testing.T) {
	g := newPassGate(slog.New(slog.DiscardHandler))
	admin := config.AdminConfig{Password: "secret"} // ancien champ en clair : pas de calcul
	for i := 0; i < 3*maxSources; i++ {
		a := netip.AddrFrom4([4]byte{198, 18, byte(i >> 8), byte(i)})
		if g.check(context.Background(), admin, a, false, "faux") {
			t.Fatal("mot de passe faux accepté")
		}
	}
	if len(g.from) > maxSources {
		t.Errorf("%d adresses retenues, %d au plus", len(g.from), maxSources)
	}
	for i := 1; i <= maxFails; i++ {
		g.check(context.Background(), admin, netip.MustParseAddr("2001:db8:7::"+strconv.Itoa(i)), false, "faux")
	}
	if s := g.from[netip.MustParsePrefix("2001:db8:7::/64")]; s == nil || s.fails != maxFails {
		t.Errorf("adresses d'un même /64 comptées à part : %+v", s)
	}
}

// Relecture du lot 2, R2-01 et R2-02 : les garanties du frein, vues sur l'état
// et non au chronomètre. L'essai occupe lui-même les places ; qui doit attendre
// n'entre pas avant la fin de son délai.
func TestGarantiesDuFrein(t *testing.T) {
	admin := config.AdminConfig{Password: "secret"} // champ en clair : pas de calcul
	a, b := netip.MustParseAddr("192.168.1.50"), netip.MustParseAddr("203.0.113.9")
	essaie := func(g *passGate, de netip.Addr, mdp string) bool {
		ctx, stop := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer stop()
		return g.check(ctx, admin, de, de == a, mdp) // a est à la maison, b dehors
	}
	neuf := func() *passGate { return newPassGate(slog.New(slog.DiscardHandler)) }

	g := neuf()
	g.slot <- struct{}{} // un calcul en cours
	if essaie(g, a, "secret") {
		t.Error("deux calculs en même temps")
	}

	g = neuf()
	g.enter(b).turn <- struct{}{} // une demande en cours de cette adresse
	if essaie(g, b, "secret") {
		t.Error("deux demandes en même temps pour une adresse")
	}
	if !essaie(g, a, "secret") {
		t.Error("une adresse occupée retarde les autres")
	}

	g = neuf()
	g.outside <- struct{}{} // une demande de l'extérieur dans la file du calcul
	if essaie(g, b, "secret") {
		t.Error("deux demandes de l'extérieur en même temps dans la file du calcul")
	}
	if !essaie(g, a, "secret") {
		t.Error("l'extérieur prend la place de la maison")
	}

	g = neuf()
	for i := 0; i < 2; i++ {
		if !essaie(g, b, "secret") {
			t.Error("l'extérieur ne rend pas sa place")
		}
		g.forget()
	}

	g = neuf()
	essaie(g, a, "secret")
	essaie(g, a, "faux")
	g.slot <- struct{}{}
	g.enter(a).turn <- struct{}{}
	if !essaie(g, a, "secret") {
		t.Error("le propriétaire déjà entré attend après un essai faux")
	}

	g = neuf()
	for i := 0; i < maxFails-1; i++ {
		essaie(g, a, "faux")
	}
	essaie(g, a, "secret")
	if n := g.enter(a).fails; n != 0 {
		t.Errorf("%d échecs gardés après une entrée", n)
	}

	g = neuf()
	for i := 0; i < maxFails; i++ {
		essaie(g, a, "faux")
	}
	s := g.enter(a)
	g.leave(s)
	s.last = time.Now().Add(-forgetFail - time.Second)
	if g.enter(a).fails != 0 {
		t.Error("échecs jamais oubliés")
	}
}

// Relecture du lot 2, R2-02 : juste après une relance, vingt adresses
// extérieures attendent leur calcul quand le propriétaire arrive de la maison.
// Il passe après une seule d'entre elles, pas après les vingt.
func TestLExterieurNeRetardeLaMaisonQueDUnCalcul(t *testing.T) {
	s, h := maison(t, "secret", "192.168.1.20/24")
	attendues := func(n int) {
		t.Helper()
		for fin := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			s.pass.mu.Lock()
			vues := len(s.pass.from)
			s.pass.mu.Unlock()
			if vues == n {
				time.Sleep(50 * time.Millisecond) // le temps de se mettre en file
				return
			}
			if time.Now().After(fin) {
				t.Fatalf("%d demandes en file, %d attendues", vues, n)
			}
		}
	}
	ctx, stop := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	defer func() { stop(); wg.Wait() }()
	var passees atomic.Int32
	s.pass.slot <- struct{}{} // un calcul en cours : tout le monde se met en file
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest("GET", "/api/v1/status", nil).WithContext(ctx)
			req.RemoteAddr, req.Host = "203.0.113."+strconv.Itoa(10+i)+":4000", "192.168.1.20"
			req.SetBasicAuth("admin", "faux")
			h.ServeHTTP(httptest.NewRecorder(), req)
			passees.Add(1)
		}()
	}
	attendues(20)
	entre := make(chan int, 1)
	go func() { entre <- essai(h, chezMoi, "secret") }()
	attendues(21)
	<-s.pass.slot
	if code := <-entre; code != http.StatusOK {
		t.Errorf("le propriétaire, de la maison : code %d", code)
	}
	if n := passees.Load(); n > 2 {
		t.Errorf("%d adresses extérieures sur 20 sont passées avant la maison ; une attendue", n)
	}
}
