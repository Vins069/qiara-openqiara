package camera

// Constat E1-09 de la V19, corrigé en V20 (lot 3, G-05) : le cache déplacé pendant que hlcamd ne répond pas a bougé ; la
// configuration et Home Assistant doivent l'apprendre tout de suite, sans attendre hlcamd.

import (
	"context"
	"errors"
	"testing"

	"github.com/caligone/openqiara/internal/config"
)

func TestCacheFermePendantQueHlcamdManque(t *testing.T) {
	c, _, store := newRadio(t)
	old := nightModeExec
	nightModeExec = func(context.Context, string) ([]byte, error) {
		return []byte("hlcamd: no such service"), errors.New("exit status 1")
	}
	defer func() { nightModeExec = old }()
	appele := false
	c.OnShutter = func(_ context.Context, open bool) {
		appele = true
		_ = store.Update(func(cfg *config.Config) { cfg.ShutterClosed = !open })
	}
	defer c.waitShutter()
	err := c.SetShutter(context.Background(), false) // le microcontrôleur ferme le cache
	if err != nil {
		t.Fatalf("le cache a bougé : pas d'erreur à rendre, et pourtant %v", err)
	}
	if !appele || !store.Get().ShutterClosed {
		t.Fatalf("cache fermé par le microcontrôleur, mais OnShutter appelé=%v et ShutterClosed=%v", appele, store.Get().ShutterClosed)
	}
}
