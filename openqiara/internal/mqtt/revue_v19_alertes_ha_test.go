package mqtt

// Revue V19 (lot A) : le paquet d'alertes de sécurité fourni aux utilisateurs
// (home-assistant/packages/openqiara_claude_v19_alertes.yaml) ne cite que des
// entités que la découverte MQTT de la caméra crée vraiment.

import (
	"os"
	"regexp"
	"testing"
)

const alertesV19 = "../../../home-assistant/packages/openqiara_claude_v19_alertes.yaml"

func TestAlertesV19Entites(t *testing.T) {
	b, err := os.ReadFile(alertesV19)
	if err != nil {
		t.Fatalf("paquet d'alertes V19 absent : %v", err)
	}
	dev := haSlug(cameraDevice().Name)
	known := map[string]bool{}
	for _, f := range diagFields {
		known[f.Domain+"."+dev+"_"+haSlug(f.Name)] = true
	}
	_, online := (&HAPublisher{prefix: "openqiara"}).onlineDiscovery()
	known["binary_sensor."+dev+"_"+haSlug(online.Name)] = true
	used := regexp.MustCompile(`(sensor|binary_sensor)\.openqiara_[a-z0-9_]+`).FindAllString(string(b), -1)
	seen := map[string]bool{}
	for _, e := range used {
		seen[e] = true
		if !known[e] {
			t.Errorf("entité %s citée par le paquet, absente de la découverte MQTT", e)
		}
	}
	// les quatre alertes demandées ont chacune leur entité
	for _, e := range []string{
		"sensor.openqiara_camera_mise_a_jour_signee",
		"sensor.openqiara_camera_derniere_verification_des_mises_a_jour_signees",
		"binary_sensor.openqiara_camera_horloge_synchronisee",
		"binary_sensor.openqiara_camera_page_sans_mot_de_passe",
		"binary_sensor.openqiara_camera_en_ligne",
	} {
		if !seen[e] {
			t.Errorf("entité %s non utilisée par le paquet", e)
		}
	}
}

// L'entité « Page sans mot de passe » : un problème, publié par le démon
// lui-même (elle ne disparaît pas quand QIARA Plus est absent).
func TestEntitePageSansMotDePasse(t *testing.T) {
	for _, f := range diagFields {
		if f.Key != "web_no_password" {
			continue
		}
		if f.Domain != "binary_sensor" || f.DeviceClass != "problem" || f.Category != "diagnostic" || f.Name != "Page sans mot de passe" {
			t.Fatalf("entité %+v", f)
		}
		if guardFed(f.Key) {
			t.Fatal("tenue pour une entité du surveillant de QIARA Plus")
		}
		topic, d := (&HAPublisher{prefix: "openqiara"}).diagDiscovery(f)
		if topic != "homeassistant/binary_sensor/openqiara_diag_web_no_password/config" || d.StateTopic != "openqiara/diag/state" || d.UniqueID != "openqiara_diag_web_no_password" {
			t.Fatalf("découverte %s %+v", topic, d)
		}
		return
	}
	t.Fatal("entité web_no_password absente de diagFields")
}
