package main

import (
	"log/slog"

	"github.com/caligone/openqiara/internal/bootsh"
	"github.com/caligone/openqiara/internal/config"
	"github.com/caligone/openqiara/internal/qplus"
	"github.com/caligone/openqiara/scripts"
)

// bootScriptPath : le script de démarrage de la caméra.
var bootScriptPath = "/data/boot.sh"

// hlcamdFallbackOK : la relance « de repli » du gardien de hlcamd (aucun hlcamd vu en marche
// depuis le démarrage de la caméra) n'est permise que si le boot.sh en place est un script publié
// par la distribution, reconnu comme pour son remplacement (bootsh.Distribution). La ligne de
// repli est celle de ces scripts. Un boot.sh personnel lance hlcamd à sa façon (autre débit,
// autres options) : le gardien ne la devine pas. Lecture seule.
// La même réponse sert au gardien pour retenir la ligne d'un hlcamd vu en marche : avec un boot.sh
// personnel, seulement une fois ce hlcamd en vie depuis six minutes (lot D, LC-1).
func hlcamdFallbackOK() bool {
	return bootsh.Distribution(bootScriptPath, scripts.CameraBoot)
}

// bootScriptUpdater : la tâche qui met /data/boot.sh à jour après une mise à jour signée validée
// (internal/bootsh). Depuis la V19 c'est un réglage (signed_update.boot_script), relu à chaque
// regard : coupé, rien n'est écrit sur /data. Sa valeur d'origine est config.DefaultBootScriptUpdate.
func bootScriptUpdater(store *config.Store, logger *slog.Logger) *bootsh.Updater {
	return &bootsh.Updater{
		Path: bootScriptPath, Backup: "/data/boot.sh.avant-v19", Done: "/data/boot.sh.pose-v19",
		New: scripts.CameraBoot, Shell: "/bin/bash", Validated: qplus.Default.Validated,
		Enabled: func() bool { return store.Get().SignedUpdate.BootScriptEnabled() },
		Log:     logger,
	}
}

// bootScriptState : l'état de boot.sh pour le relevé de diagnostic ; nil hors OpenQIARA Claude.
func bootScriptState(u *bootsh.Updater) func() string {
	if u == nil {
		return nil
	}
	return u.State
}

// bootScriptLabels : l'état de boot.sh, en clair pour Home Assistant (entité « Script de démarrage »).
var bootScriptLabels = map[string]string{
	bootsh.StateUnknown:  "Pas encore regardé",
	bootsh.StateWaiting:  "En attente (version pas encore validée par QIARA Plus)",
	bootsh.StateCurrent:  "À jour",
	bootsh.StateCustom:   "Personnel (jamais touché)",
	bootsh.StateHeld:     "Plus récent disponible (réglage coupé)",
	bootsh.StateReplaced: "Remplacé (en service au prochain démarrage)",
	bootsh.StateError:    "Erreur",
}

// bootScriptDiag est la part de boot.sh dans le relevé : boot_script, l'état en clair.
func bootScriptDiag(state string) map[string]any {
	l, ok := bootScriptLabels[state]
	if !ok {
		l = state
	}
	return map[string]any{"boot_script": l}
}
