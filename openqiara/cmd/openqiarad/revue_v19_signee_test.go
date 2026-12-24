package main

// Revue V19 (lot A), constat E3-03 de l'audit de sécurité : une mise à jour
// signée coupée ne s'affiche plus « À jour » (ni aucun état d'avant la
// coupure) dans Home Assistant. Activée, les libellés sont inchangés, à la
// lettre : des automatisations les lisent.

import (
	"testing"

	"github.com/caligone/openqiara/internal/sigupdate"
)

func TestMiseAJourCoupeeJamaisAJour(t *testing.T) {
	for _, r := range []string{"", sigupdate.ResDisabled, sigupdate.ResUpToDate, sigupdate.ResWaiting, sigupdate.ResNetwork, sigupdate.ResSignature,
		sigupdate.ResRefused, sigupdate.ResInstalling, sigupdate.ResInstalled, sigupdate.ResRolledBack, sigupdate.ResError, "code-inconnu"} {
		got := signedDiag(sigupdate.Status{Keys: 1, RunningSeq: 19, Active: false, Result: r, SeenVersion: "v19", LastCheck: "2026-12-20T12:00:00Z"})
		if got["su_result"] != "Désactivée" {
			t.Errorf("coupée, dernier résultat %q : affichée %q, « Désactivée » attendu", r, got["su_result"])
		}
		// le reste du relevé ne change pas : la date de la dernière vérification vieillit, et se voit
		if got["su_last_check"] != "2026-12-20T12:00:00Z" || got["su_running_seq"] != int64(19) || got["su_seen_version"] != "v19" {
			t.Errorf("coupée : relevé %v", got)
		}
	}
}

// Activée : chaque résultat garde son libellé d'avant, à la lettre.
func TestLibellesDeLaMiseAJourSigneeInchanges(t *testing.T) {
	for r, want := range map[string]string{
		"":                      "Pas encore vérifiée",
		sigupdate.ResUpToDate:   "À jour",
		sigupdate.ResWaiting:    "En attente (alarme, essai, QIARA Plus ou flux vidéo)",
		sigupdate.ResNetwork:    "Dépôt injoignable ou réponse refusée",
		sigupdate.ResSignature:  "Signature refusée",
		sigupdate.ResRefused:    "Version refusée",
		sigupdate.ResInstalling: "Installation en essai",
		sigupdate.ResInstalled:  "Installée",
		sigupdate.ResRolledBack: "Retour arrière",
		sigupdate.ResError:      "Erreur",
		"code-inconnu":          "code-inconnu",
		// réactivée, pas encore revérifiée : le « désactivée » noté avant ne vaut plus
		sigupdate.ResDisabled: "Pas encore vérifiée",
	} {
		got := signedDiag(sigupdate.Status{Keys: 1, Active: true, Result: r})
		if got["su_result"] != want {
			t.Errorf("activée, résultat %q : %q, attendu %q", r, got["su_result"], want)
		}
	}
	if signedUpdateLabels[sigupdate.ResDisabled] != "Désactivée" || signedUpdateLabels[sigupdate.ResNoKey] != "Inactive (aucune clé de publication)" {
		t.Error("libellés « Désactivée » ou « Inactive » changés")
	}
}
