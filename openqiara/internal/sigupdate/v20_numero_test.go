package sigupdate

// V20, constat X-17 : un numéro signé par erreur (20000 au lieu de 20) était mémorisé, et toutes les
// versions suivantes refusées comme « plus anciennes ». Il est refusé avant d'être mémorisé.

import (
	"math"
	"strings"
	"testing"
)

func TestNumeroGeantRefuseSansEtreMemorise(t *testing.T) {
	for _, geant := range []int64{1020, 20000, math.MaxInt64} {
		g := newRig(t)
		g.u.RunningSeq = 19
		g.rel.publish(19, fakeBinary(mb1, 1), nil)
		g.check(t)
		g.rel.publish(geant, fakeBinary(mb1, 1), nil)
		if got := g.check(t); got != ResRefused || !strings.Contains(g.u.Status().Message, "invraisemblable") {
			t.Errorf("seq %d : résultat %q (%s)", geant, got, g.u.Status().Message)
		}
		if s := loadState(g.u.StatePath); s.HighSeq != 19 || s.SeenSeq != 19 || g.rel.count("/openqiarad-test") != 0 {
			t.Errorf("seq %d : mémorisé (%+v)", geant, s)
		}
		g.rel.publish(20, fakeBinary(mb1, 1), nil) // l'erreur est corrigée : la vraie V20 passe
		if got := g.check(t); got != ResInstalling {
			t.Errorf("après %d, la version 20 : %q (%s)", geant, got, g.u.Status().Message)
		}
	}
}

func TestSautsDeNumeroAcceptes(t *testing.T) {
	for _, c := range []struct{ enService, vu, publie int64 }{
		{19, 0, 1019},    // 1000 tout juste
		{0, 0, 20},       // binaire sans numéro (construction d'essai)
		{19, 5000, 5001}, // numéro géant déjà mémorisé par une V17 à V19 : la suite reste possible
	} {
		g := newRig(t)
		g.u.RunningSeq = c.enService
		if err := saveState(g.u.StatePath, State{HighSeq: c.vu}); err != nil {
			t.Fatal(err)
		}
		g.rel.publish(c.publie, fakeBinary(mb1, 1), nil)
		if got := g.check(t); got != ResInstalling {
			t.Errorf("%+v : %q (%s)", c, got, g.u.Status().Message)
		}
	}
}
