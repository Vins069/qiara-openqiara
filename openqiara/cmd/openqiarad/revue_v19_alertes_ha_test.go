package main

// Revue V19 (lot A) : le paquet d'alertes de sécurité de Home Assistant ne se
// déclenche que sur des états que la caméra publie vraiment.

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/caligone/openqiara/internal/sigupdate"
)

const alertesV19 = "../../../home-assistant/packages/openqiara_claude_v19_alertes.yaml"

func TestAlertesV19Etats(t *testing.T) {
	b, err := os.ReadFile(alertesV19)
	if err != nil {
		t.Fatalf("paquet d'alertes V19 absent : %v", err)
	}
	texte := string(b)
	labels := map[string]bool{"Pas encore vérifiée": true}
	for _, l := range signedUpdateLabels {
		labels[l] = true
	}
	// tout état de l'entité « Mise à jour signée » cité entre guillemets après « to: », « from: » ou dans is_state()
	cites := regexp.MustCompile(`(?:to|from|not_to|not_from):\s*"([^"]+)"|is_state\('sensor\.openqiara_camera_mise_a_jour_signee',\s*'([^']+)'\)`).FindAllStringSubmatch(texte, -1)
	vus := map[string]bool{}
	for _, m := range cites {
		e := m[1] + m[2]
		if e == "on" || e == "off" || e == "unavailable" || e == "unknown" {
			continue
		}
		vus[e] = true
		if !labels[e] {
			t.Errorf("état %q cité par le paquet, jamais publié par la caméra", e)
		}
	}
	for _, e := range []string{signedUpdateLabels[sigupdate.ResDisabled], signedUpdateLabels[sigupdate.ResNetwork]} {
		if !vus[e] {
			t.Errorf("état %q non surveillé par le paquet", e)
		}
	}
	// les quatre alertes demandées, par leur identifiant
	for _, id := range []string{"openqiara_maj_signee_desactivee", "openqiara_maj_signee_verification_en_retard",
		"openqiara_horloge_non_synchronisee", "openqiara_page_sans_mot_de_passe"} {
		if strings.Count(texte, "- id: "+id+"\n") != 1 {
			t.Errorf("automatisation %s absente ou en double", id)
		}
	}
	// le relevé publie bien ce que ces alertes lisent
	if d := webDiag(false); d["web_no_password"] != "ON" {
		t.Errorf("page sans mot de passe : relevé %v", d)
	}
	if d := webDiag(true); d["web_no_password"] != "OFF" {
		t.Errorf("page avec mot de passe : relevé %v", d)
	}
	if d := signedDiag(sigupdate.Status{Keys: 1, Result: sigupdate.ResUpToDate}); d["su_result"] != "Désactivée" {
		t.Errorf("coupée : relevé %v", d)
	}
}
