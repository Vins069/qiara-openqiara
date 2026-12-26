package sigupdate

// V20, constat X-05 : une clé de secours est gravée à côté de la clé principale. Les paires d'essai
// sont jetables, tirées à chaque passage.

import (
	"crypto/ed25519"
	"testing"
)

func TestManifesteSigneParLaCleDeSecours(t *testing.T) {
	secours, inconnue := newRelease(t), newRelease(t)
	for _, c := range []struct {
		nom                 string
		signe               func(principale *release) ed25519.PrivateKey
		principale, secours bool // clés gravées
		veut                string
	}{
		{"principale", func(p *release) ed25519.PrivateKey { return p.priv }, true, true, ResInstalling},
		{"secours", func(*release) ed25519.PrivateKey { return secours.priv }, true, true, ResInstalling},
		{"secours, principale retirée", func(*release) ed25519.PrivateKey { return secours.priv }, false, true, ResInstalling},
		{"secours, sur une V19 qui ne la connaît pas", func(*release) ed25519.PrivateKey { return secours.priv }, true, false, ResSignature},
		{"principale retirée", func(p *release) ed25519.PrivateKey { return p.priv }, false, true, ResSignature},
		{"clé inconnue", func(*release) ed25519.PrivateKey { return inconnue.priv }, true, true, ResSignature},
	} {
		g := newRig(t)
		g.u.Keys = nil
		if c.principale {
			g.u.Keys = append(g.u.Keys, g.rel.pub)
		}
		if c.secours {
			g.u.Keys = append(g.u.Keys, secours.pub)
		}
		g.rel.priv = c.signe(g.rel)
		g.rel.publish(20, fakeBinary(mb1, 1), nil)
		if got := g.check(t); got != c.veut {
			t.Errorf("%s : %q, attendu %q (%s)", c.nom, got, c.veut, g.u.Status().Message)
		}
	}
}
