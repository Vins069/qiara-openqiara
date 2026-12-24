package main

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/caligone/openqiara/internal/sigupdate"
)

const signedHAPackage = "../../../home-assistant/packages/openqiara_claude_v17_mise_a_jour_signee.yaml"

// Revue V17 : le paquet Home Assistant d'alertes ne déclenche que sur des états réellement publiés par
// la caméra (libellés de signedUpdateLabels), et jamais au retour de l'entité (indisponible ou inconnue
// puis le dernier résultat, gardé par la caméra) : sur claude17, chaque redémarrage de la caméra ou de
// Home Assistant renvoyait la dernière alerte.
func TestSignedUpdateHAPackage(t *testing.T) {
	b, err := os.ReadFile(signedHAPackage)
	if err != nil {
		t.Skip("paquet Home Assistant absent")
	}
	labels := map[string]bool{}
	for _, l := range signedUpdateLabels {
		labels[l] = true
	}
	blocks := strings.Split(string(b), "- trigger: state")[1:]
	if len(blocks) != 4 {
		t.Fatalf("%d déclencheurs, 4 attendus", len(blocks))
	}
	quoted := regexp.MustCompile(`"([^"]+)"`)
	for i, blk := range blocks {
		blk = strings.SplitN(blk, "actions:", 2)[0]
		if !strings.Contains(blk, "entity_id: sensor.openqiara_camera_mise_a_jour_signee") {
			t.Errorf("déclencheur %d : autre entité", i+1)
		}
		if !regexp.MustCompile(`not_from: \["unavailable", "unknown"(, "[^"]+")*\]`).MatchString(blk) {
			t.Errorf("déclencheur %d : se déclenche au retour de l'entité (not_from manquant)", i+1)
		}
		// CF-05 (contrôle final de la V19) : coupée, l'entité vaut « Désactivée » ; réactivée, elle
		// reprend son dernier résultat jusqu'à la vérification suivante. Ce passage n'est pas une
		// installation, un essai ou un retour arrière : les trois premières alertes ne partent pas.
		if desactivee := signedUpdateLabels[sigupdate.ResDisabled]; i < 3 {
			if desactivee == "" {
				t.Fatal("libellé de la mise à jour coupée introuvable")
			}
			nf := regexp.MustCompile(`not_from: \[([^\]]*)\]`).FindStringSubmatch(blk)
			if nf == nil || !strings.Contains(nf[1], `"`+desactivee+`"`) {
				t.Errorf("déclencheur %d : part quand la mise à jour signée est réactivée (not_from sans %q)", i+1, desactivee)
			}
		}
		to := strings.SplitN(blk, "to:", 2)
		if len(to) != 2 {
			t.Fatalf("déclencheur %d sans « to »", i+1)
		}
		states := quoted.FindAllStringSubmatch(strings.SplitN(to[1], "for:", 2)[0], -1)
		if len(states) == 0 {
			t.Errorf("déclencheur %d : aucun état", i+1)
		}
		for _, s := range states {
			if !labels[s[1]] {
				t.Errorf("déclencheur %d : état %q jamais publié par la caméra", i+1, s[1])
			}
		}
	}
}
