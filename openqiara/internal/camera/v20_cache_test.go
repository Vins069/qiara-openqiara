package camera

// V20, lot 3, G-05 : le cache d'abord, hlcamd ensuite, dans une seule tâche qui n'exécute que le dernier mouvement.

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/caligone/openqiara/internal/config"
)

// hlcamd figé : chaque ordre attend « libre ».
type hlcamdLent struct {
	mu     sync.Mutex
	recus  []string
	libre  chan struct{}
	erreur error
}

func (h *hlcamdLent) dit(ordre string) ([]byte, error) {
	<-h.libre
	h.mu.Lock()
	defer h.mu.Unlock()
	h.recus = append(h.recus, ordre)
	return nil, h.erreur
}

func (h *hlcamdLent) ordres() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.recus)
}

func cacheLent(t *testing.T) (*RadioClient, *hlcamdLent, *config.Store) {
	t.Helper()
	c, _, store := newRadio(t)
	h := &hlcamdLent{libre: make(chan struct{})}
	r := NewHlcamdResumer(func() time.Time { return time.Time{} }, time.Second, 0, slog.New(slog.DiscardHandler))
	r.run = func(_ context.Context, m string) ([]byte, error) { return h.dit(m) }
	old := nightModeExec
	nightModeExec = func(_ context.Context, s string) ([]byte, error) {
		return h.dit("nuit " + s[strings.Index(s, `"val":`)+6:][:1])
	}
	t.Cleanup(func() { nightModeExec = old })
	c.OnShutter = func(_ context.Context, open bool) {
		r.SetOpen(open)
		_ = store.Update(func(cfg *config.Config) { cfg.ShutterClosed = !open })
	}
	c.FollowShutter = r.Follow
	return c, h, store
}

func TestDeuxMouvementsRapproches(t *testing.T) {
	c, h, store := cacheLent(t)
	debut := time.Now()
	for _, open := range []bool{true, false, true, false} { // le premier occupe la tâche, les deux suivants sont dépassés
		if err := c.SetShutter(context.Background(), open); err != nil {
			t.Fatal(err)
		}
		if store.Get().ShutterClosed == open {
			t.Fatalf("mouvement (ouvert : %v) pas enregistré tout de suite", open)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if d := time.Since(debut); d > time.Second {
		t.Errorf("hlcamd figé, quatre mouvements ont pris %v", d)
	}
	close(h.libre)
	c.waitShutter()
	// « nuit 1 » (automatique) du premier mouvement était partie ; sa reprise du flux, dépassée, ne part pas : la pause du
	// dernier part à sa place, une fois, puis sa vision de nuit.
	if got := h.ordres(); !slices.Equal(got, []string{"nuit 1", "pause_streams", "nuit 2"}) {
		t.Errorf("ordres à hlcamd : %q", got)
	}
}

// La vision de nuit refusée par un hlcamd absent est redonnée quand il revient, et seulement dans ce cas.
func TestVisionDeNuitRedonneeAuRetourDeHlcamd(t *testing.T) {
	c, h, _ := cacheLent(t)
	close(h.libre)
	h.erreur = errors.New("no such destination")
	c.FollowShutter = nil
	_ = c.SetShutter(context.Background(), false)
	c.waitShutter()
	h.erreur = nil
	for range 2 {
		c.HlcamdBack()
		c.waitShutter()
	}
	if got := h.ordres(); !slices.Equal(got, []string{"nuit 2", "nuit 2"}) {
		t.Errorf("ordres à hlcamd : %q", got)
	}
}

// Avertissement du 24/12 : « resume_streams failed […] signal: killed ». Le dernier lecteur part après une demi-seconde,
// l'ordre de reprise en cours doit aller à son terme.
func TestLecteurPartiNInterromptPasLaReprise(t *testing.T) {
	r := NewHlcamdResumer(func() time.Time { return time.Time{} }, time.Second, 0, slog.New(slog.DiscardHandler))
	fin := make(chan error, 1)
	r.run = func(ctx context.Context, _ string) ([]byte, error) {
		select {
		case <-ctx.Done():
		case <-time.After(300 * time.Millisecond):
		}
		if d, ok := ctx.Deadline(); !ok || time.Until(d) > busTimeout {
			t.Error("ordre sans délai maximal")
		}
		fin <- ctx.Err()
		return nil, ctx.Err()
	}
	ctx, part := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, part)
	r.ResumeIfStale(ctx)
	if err := <-fin; err != nil {
		t.Errorf("ordre interrompu : %v", err)
	}
}
