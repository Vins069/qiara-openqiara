package web

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"net/netip"
	"sync"
	"time"

	"github.com/caligone/openqiara/internal/config"
)

// passGate vérifie le mot de passe de la page (V20, constats P-05, X-10 et
// G-19 ; idée de la demande amont 126). Le calcul bcrypt est lent exprès :
// environ une seconde sur la caméra, refait en V19 à chaque requête, sur le
// processeur qui porte aussi l'alarme.
//
//   - Le dernier mot de passe accepté est reconnu sans calcul, par une empreinte
//     à clé. La clé est tirée au démarrage ; ni elle ni l'empreinte ne quittent
//     la mémoire vive. L'empreinte couvre aussi le mot de passe réglé (son
//     condensé bcrypt) : dès qu'il change, d'où que ce soit, elle ne vaut plus.
//   - Les autres passent un par un : un seul calcul à la fois pour toute la
//     caméra, et une seule demande en cours par adresse, si bien qu'une adresse
//     qui insiste ne retarde les autres que d'un calcul.
//   - L'extérieur, toutes adresses réunies, n'a qu'une demande à la fois dans la
//     file du calcul : la maison n'attend jamais plus d'un calcul de l'extérieur.
//   - Après maxFails échecs de suite, une adresse attend failWait avant chaque
//     essai. Jamais de verrouillage. Le propriétaire déjà entré ne passe par
//     aucune de ces attentes, même s'il partage l'adresse de l'intrus.
type passGate struct {
	key     []byte
	log     *slog.Logger
	slot    chan struct{} // le calcul en cours
	outside chan struct{} // la demande de l'extérieur admise dans la file de slot

	mu    sync.Mutex
	known []byte // empreinte du dernier mot de passe accepté ; nil : aucun
	from  map[netip.Prefix]*source
}

// source est une adresse qui a donné un mot de passe non reconnu.
type source struct {
	turn  chan struct{} // sa demande en cours ; protège fails
	fails int

	users int       // demandes en cours ou en attente (sous passGate.mu)
	last  time.Time // fin de la dernière (sous passGate.mu)
}

const (
	maxFails   = 5
	failWait   = time.Second
	forgetFail = 15 * time.Minute // sans nouvel essai, les échecs sont oubliés
	maxSources = 256              // le double de maxConns : il en reste toujours une à oublier
)

func newPassGate(log *slog.Logger) *passGate {
	key := make([]byte, sha256.Size)
	_, _ = rand.Read(key) // n'échoue jamais (crypto/rand)
	return &passGate{key: key, log: log, slot: make(chan struct{}, 1), outside: make(chan struct{}, 1), from: make(map[netip.Prefix]*source)}
}

// print rend l'empreinte de pass, liée au mot de passe réglé.
func (g *passGate) print(admin config.AdminConfig, pass string) []byte {
	m := hmac.New(sha256.New, g.key)
	fmt.Fprintf(m, "%d:%s%d:%s", len(admin.PasswordHash), admin.PasswordHash, len(admin.Password), admin.Password)
	m.Write([]byte(pass))
	return m.Sum(nil)
}

// remember retient pass comme le mot de passe accepté ; forget l'efface.
func (g *passGate) remember(admin config.AdminConfig, pass string) {
	p := g.print(admin, pass)
	g.mu.Lock()
	g.known = p
	g.mu.Unlock()
}

func (g *passGate) forget() {
	g.mu.Lock()
	g.known = nil
	g.mu.Unlock()
}

func (g *passGate) recognized(print []byte) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.known != nil && hmac.Equal(g.known, print)
}

// check dit si pass est le mot de passe réglé, pour une demande venue de addr ;
// home : addr est de la maison (homenet).
// Faux aussi si le demandeur est parti (ctx) avant son tour.
func (g *passGate) check(ctx context.Context, admin config.AdminConfig, addr netip.Addr, home bool, pass string) bool {
	print := g.print(admin, pass)
	if g.recognized(print) {
		return true
	}
	src := g.enter(addr)
	defer g.leave(src)
	if !take(ctx, src.turn) {
		return false
	}
	defer func() { <-src.turn }()
	// Les requêtes d'une même page arrivent ensemble : la première a calculé.
	if g.recognized(print) {
		return true
	}
	if src.fails >= maxFails {
		select {
		case <-time.After(failWait):
		case <-ctx.Done():
			return false
		}
	}
	if !home {
		if !take(ctx, g.outside) {
			return false
		}
		defer func() { <-g.outside }()
	}
	if !take(ctx, g.slot) {
		return false
	}
	ok := g.recognized(print) || admin.CheckPassword(pass)
	<-g.slot
	if ok {
		src.fails = 0
		g.remember(admin, pass)
		return true
	}
	src.fails++
	if src.fails == maxFails {
		g.log.Warn("page : essais de mot de passe refusés, une seconde d'attente entre les suivants", "depuis", addr.String(), "échecs", src.fails)
	}
	return false
}

func take(ctx context.Context, c chan struct{}) bool {
	select {
	case c <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

// enter rend la source de addr. En IPv6 un appareil change d'adresse à volonté
// dans son /64 : c'est le /64 qui compte.
func (g *passGate) enter(addr netip.Addr) *source {
	bits := 32
	if addr.Is6() {
		bits = 64
	}
	key, _ := addr.Prefix(bits) // adresse illisible : une source commune
	g.mu.Lock()
	defer g.mu.Unlock()
	src := g.from[key]
	if src != nil && src.users == 0 && time.Since(src.last) > forgetFail {
		src = nil
	}
	if src == nil {
		if len(g.from) >= maxSources {
			g.evict()
		}
		src = &source{turn: make(chan struct{}, 1)}
		g.from[key] = src
	}
	src.users++
	return src
}

func (g *passGate) leave(src *source) {
	g.mu.Lock()
	src.users--
	src.last = time.Now()
	g.mu.Unlock()
}

// evict oublie la source au repos la plus ancienne (sous mu).
func (g *passGate) evict() {
	var old netip.Prefix
	var oldest *source
	for k, s := range g.from {
		if s.users == 0 && (oldest == nil || s.last.Before(oldest.last)) {
			old, oldest = k, s
		}
	}
	if oldest != nil {
		delete(g.from, old)
	}
}
