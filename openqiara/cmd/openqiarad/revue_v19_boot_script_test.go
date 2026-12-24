package main

// Revue V19 (lot B), constat E2-03 : la tâche qui remplace /data/boot.sh suit
// le réglage de la configuration, relu à chaque regard, et sa valeur d'origine
// est la constante config.DefaultBootScriptUpdate.

import (
	"io"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/caligone/openqiara/internal/bootsh"
	"github.com/caligone/openqiara/internal/config"
	"github.com/caligone/openqiara/scripts"
)

func TestLaTacheDeBootShSuitLeReglage(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "c.json"))
	u := bootScriptUpdater(store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if u.Enabled == nil {
		t.Fatal("tâche sans réglage : boot.sh serait remplacé d'office")
	}
	if got := u.Enabled(); got != config.DefaultBootScriptUpdate {
		t.Fatalf("rien de réglé : %v, la constante vaut %v", got, config.DefaultBootScriptUpdate)
	}
	for _, v := range []bool{true, false, true} {
		if err := store.Update(func(c *config.Config) { c.SignedUpdate.BootScript = &v }); err != nil {
			t.Fatal(err)
		}
		if u.Enabled() != v {
			t.Fatalf("réglage %v non suivi sans relance", v)
		}
	}
	// le reste de la tâche est celui d'avant le réglage
	if u.Path != "/data/boot.sh" || u.Backup != "/data/boot.sh.avant-v19" || u.Done != "/data/boot.sh.pose-v19" ||
		u.Shell != "/bin/bash" || string(u.New) != string(scripts.CameraBoot) || u.Validated == nil {
		t.Fatalf("tâche changée : %+v", u)
	}
}

// Chaque état de boot.sh a son libellé pour Home Assistant (l'entité : internal/mqtt).
func TestEtatsDuScriptDeDemarragePourHomeAssistant(t *testing.T) {
	for _, e := range []string{bootsh.StateUnknown, bootsh.StateWaiting, bootsh.StateCurrent, bootsh.StateCustom,
		bootsh.StateHeld, bootsh.StateReplaced, bootsh.StateError} {
		l, _ := bootScriptDiag(e)["boot_script"].(string)
		if l == "" || l == e {
			t.Errorf("état %q sans libellé", e)
		}
	}
	if l := bootScriptDiag("autre")["boot_script"]; l != "autre" {
		t.Errorf("état inconnu : %v", l)
	}
	if bootScriptState(nil) != nil {
		t.Error("état donné sans tâche")
	}
}
