package sigupdate

// V20, constat G-07 : armée la nuit et pendant le travail, une caméra qui ne regardait que toutes les
// 12 h pouvait ne jamais installer une version annoncée. Horloge simulée : aucun de ces essais n'attend.

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"
)

// rythme lance Run avec une horloge simulée et rend les n premières attentes demandées. avant(i) est
// appelé avant la i-ème vérification (1 : la première).
func rythme(t *testing.T, g *rig, n int, avant func(i int)) []time.Duration {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	var vues []time.Duration
	g.u.After = func(d time.Duration) <-chan time.Time {
		vues = append(vues, d)
		c := make(chan time.Time, 1)
		if len(vues) == n {
			stop()
			return c
		}
		if avant != nil {
			avant(len(vues))
		}
		c <- time.Time{}
		return c
	}
	fini := make(chan struct{})
	go func() { g.u.Run(ctx); close(fini) }()
	select {
	case <-fini:
	case <-time.After(20 * time.Second):
		t.Fatal("Run ne suit pas l'horloge simulée")
	}
	return vues
}

func attendu(t *testing.T, vues []time.Duration, veut ...time.Duration) {
	t.Helper()
	if !slices.Equal(vues, veut) {
		t.Errorf("attentes %v, attendu %v", vues, veut)
	}
}

const (
	quart = 15 * time.Minute
	demi  = 30 * time.Minute
	h     = time.Hour
)

// Le cas du constat : armée au moment des vérifications, désarmée un peu plus tard. La version
// s'installe à la demi-heure qui suit le désarmement, pas 12 h après.
func TestVersionEnAttenteReessayeeToutesLesDemiHeures(t *testing.T) {
	g := newRig(t)
	g.rel.publish(20, fakeBinary(mb1, 1), nil)
	g.armed.Store(true)
	vues := rythme(t, g, 5, func(i int) { g.armed.Store(i < 4) })
	attendu(t, vues, quart, demi, demi, demi, 12*h)
	if g.restarts != 1 || g.rel.count("/openqiarad-test") != 1 {
		t.Errorf("relances %d, téléchargements %d", g.restarts, g.rel.count("/openqiarad-test"))
	}
}

// Dépôt injoignable (Wi-Fi absent au démarrage, horloge pas encore à l'heure) : une heure, puis le rythme normal.
func TestPanneDeReseauReessayeeApresUneHeure(t *testing.T) {
	g := newRig(t)
	g.u.RunningSeq = 20
	g.rel.publish(20, fakeBinary(mb1, 1), nil)
	panne := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) })
	vues := rythme(t, g, 5, func(i int) {
		g.rel.mu.Lock()
		defer g.rel.mu.Unlock()
		g.rel.handler = nil
		if i < 3 {
			g.rel.handler = panne
		}
	})
	attendu(t, vues, quart, h, h, 12*h, 12*h)
}

// Tout va bien, version refusée ou signature fausse : le rythme réglé, comme avant.
func TestRythmeInchangeQuandRienNAttend(t *testing.T) {
	for nom, c := range map[string]struct {
		regler func(g *rig)
		veut   time.Duration
	}{
		"à jour":            {func(g *rig) { g.u.RunningSeq = 20 }, 12 * h},
		"à jour, 24 h":      {func(g *rig) { g.u.RunningSeq = 20; g.settings.Every = 24 * h }, 24 * h},
		"signature fausse":  {func(g *rig) { g.u.Keys = newRelease(t).pub2() }, 12 * h},
		"désactivée":        {func(g *rig) { g.settings.Enabled = false }, 12 * h},
		"en attente, 7 j":   {func(g *rig) { g.armed.Store(true); g.settings.Every = 7 * 24 * h }, demi},
		"QIARA Plus absent": {func(g *rig) { g.readyErr = errTest }, demi},
	} {
		g := newRig(t)
		g.rel.publish(20, fakeBinary(mb1, 1), nil)
		c.regler(g)
		vues := rythme(t, g, 3, nil)
		if len(vues) != 3 || vues[1] != c.veut || vues[2] != c.veut {
			t.Errorf("%s : attentes %v, attendu %v", nom, vues, c.veut)
		}
	}
}

// La carte SD n'est pas usée : un téléchargement qui n'aboutit pas (fichier abîmé, QIARA Plus qui ne
// relance pas) n'est repris vite que trois fois pour une même version, puis au rythme normal.
func TestTelechargementsRatesBornes(t *testing.T) {
	g := newRig(t)
	g.rel.publish(20, fakeBinary(mb1, 1), nil)
	g.rel.files["/openqiarad-test"] = fakeBinary(mb1, 2) // pas celui qui est signé
	vues := rythme(t, g, 7, func(i int) {
		if i == 6 { // une version corrigée paraît : le compte repart
			g.rel.publish(21, fakeBinary(mb1, 1), nil)
			g.rel.files["/openqiarad-test"] = fakeBinary(mb1, 2)
		}
	})
	attendu(t, vues, quart, h, h, 12*h, 12*h, 12*h, h)
	if n := g.rel.count("/openqiarad-test"); n != 6 {
		t.Errorf("%d téléchargements", n)
	}

	g = newRig(t)
	g.rel.publish(20, fakeBinary(mb1, 1), nil)
	g.restartErr = errTest // l'ordre de relance n'est pas pris
	attendu(t, rythme(t, g, 5, nil), quart, demi, demi, 12*h, 12*h)

	// alarme armée ensuite : rien n'est téléchargé, le regard léger de la demi-heure revient
	g.armed.Store(true)
	if got := g.u.nextWait(g.check(t), 0); got != demi {
		t.Errorf("après des échecs, armée : %v", got)
	}
}

// Regarder toutes les 30 min n'écrit pas 48 fois par jour sur la carte : le même résultat n'est écrit
// qu'une fois par 6 h. La date affichée reste celle du dernier regard, et tout changement est écrit.
func TestLAttenteNUsePasLaCarte(t *testing.T) {
	g := newRig(t)
	g.rel.publish(20, fakeBinary(mb1, 1), nil)
	g.armed.Store(true)
	heure := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	g.u.Now = func() time.Time { return heure }
	ecritures, avant := 0, time.Time{}
	for range 48 {
		heure = heure.Add(demi)
		g.check(t)
		if s := loadState(g.u.StatePath); !s.LastCheck.Equal(avant) {
			ecritures, avant = ecritures+1, s.LastCheck
		}
		if got := g.u.Status().LastCheck; got != heure.Format(time.RFC3339) {
			t.Fatalf("dernière vérification affichée %s à %s", got, heure)
		}
	}
	if ecritures != 4 {
		t.Errorf("%d écritures en 24 h, attendu 4", ecritures)
	}
	g.readyErr = errTest
	g.armed.Store(false)
	g.check(t)
	if s := loadState(g.u.StatePath); s.Message != g.u.Status().Message {
		t.Errorf("changement non écrit : %q", s.Message)
	}
}
