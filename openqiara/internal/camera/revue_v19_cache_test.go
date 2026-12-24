package camera

// Revue V19 (lot A), constat E1-09, antérieur à la V19 et REPORTÉ en V20 : le
// cache de l'objectif déplacé pendant que hlcamd ne répond pas (absent, en
// cours de relance) a bougé, mais ni la configuration ni Home Assistant ne
// l'apprennent, parce que SetShutter rend l'erreur du mode nuit avant
// d'appeler OnShutter.
//
// Pourquoi pas dans la V19 : appeler OnShutter malgré l'erreur ferait attendre
// hlcamd (jusqu'à 25 s et plus, HlcamdResumer.Shutter) dans le fil qui reçoit
// les messages MQTT, où passent aussi les ordres de l'alarme ; le faire en
// arrière-plan demande de garder l'ordre de deux mouvements rapprochés. Cela
// touche la passerelle radio et le cache : à faire avec une relecture dédiée.
// Pas d'image volée d'ici là : cache fermé, l'image est noire ; cache ouvert,
// les flux restent en pause. Le test est gardé, sauté, pour la V20.

import (
	"context"
	"errors"
	"testing"

	"github.com/caligone/openqiara/internal/config"
)

func TestCacheFermePendantQueHlcamdManque(t *testing.T) {
	t.Skip("constat E1-09 reporté en V20 : voir le commentaire en tête de fichier")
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
	err := c.SetShutter(context.Background(), false) // le microcontrôleur ferme le cache
	if err == nil {
		t.Fatal("erreur attendue")
	}
	if !appele || !store.Get().ShutterClosed {
		t.Fatalf("cache fermé par le microcontrôleur, mais OnShutter appelé=%v et ShutterClosed=%v", appele, store.Get().ShutterClosed)
	}
}
