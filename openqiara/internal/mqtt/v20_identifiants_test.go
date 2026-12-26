package mqtt

// V20, lot 3, P-01 : une version récente de Home Assistant met la pièce dans l'identifiant d'une entité neuve ; nos
// alertes ne la trouvaient plus. Chaque entité que citent nos alertes demande donc le sien (default_entity_id).

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/caligone/openqiara/internal/camera"
)

func TestEntitesCiteesParNosAlertes(t *testing.T) {
	p := &HAPublisher{prefix: "openqiara"}
	demandes := map[string]bool{}
	for _, f := range diagFields {
		if _, d := p.diagDiscovery(f); d.DefaultEntityID != "" {
			demandes[d.DefaultEntityID] = true
			if want := f.Domain + "." + haSlug(cameraDevice().Name) + "_" + haSlug(f.Name); d.DefaultEntityID != want {
				t.Errorf("%s demande %s : une installation existante a %s", f.Key, d.DefaultEntityID, want)
			}
		}
	}
	_, online := p.onlineDiscovery()
	demandes[online.DefaultEntityID] = true
	// les deux entités des coupures : ce que publient leurs découvertes (R6-01)
	rp, c := newRecordingPublisher()
	rp.prefix = "openqiara"
	rp.publishMissedDiscovery(context.Background())
	rp.publishLostOrderDiscovery(context.Background(), true)
	for _, m := range c.published {
		var d discoveryPayload
		if err := json.Unmarshal([]byte(m.payload), &d); err != nil || d.DefaultEntityID == "" {
			t.Fatalf("découverte %s sans identifiant demandé : %v", m.topic, err)
		}
		demandes[d.DefaultEntityID] = true
	}
	if len(c.published) != 2 {
		t.Fatalf("2 découvertes attendues, %d publiées", len(c.published))
	}
	fichiers, _ := filepath.Glob("../../../home-assistant/packages/*.yaml")
	if len(fichiers) < 3 {
		t.Fatalf("fichiers Home Assistant : %q", fichiers)
	}
	for _, f := range fichiers {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range regexp.MustCompile(`(?:binary_sensor|sensor)\.openqiara_camera_[a-z0-9_]+`).FindAllString(string(b), -1) {
			if !demandes[e] {
				t.Errorf("%s cite %s, que la caméra ne demande pas", filepath.Base(f), e)
			}
		}
	}
}

// Le détecteur sans nom choisi garde un identifiant que l'alerte « mouvement remis à zéro » reconnaît ; celui que
// l'utilisateur a nommé reste nommé par Home Assistant, comme avant.
func TestIdentifiantDuDetecteurDeMouvement(t *testing.T) {
	d, _ := buildDiscoveryPayload("openqiara", camera.Sensor{ID: 2, Type: "PIR"})
	motif := regexp.MustCompile(`^binary_sensor\.openqiara_pir_[0-9]+(_openqiara_pir_[0-9]+)?$`) // openqiara_claude_v16.yaml
	if !motif.MatchString(d.DefaultEntityID) {
		t.Errorf("détecteur sans nom : %q", d.DefaultEntityID)
	}
	for _, s := range []camera.Sensor{{ID: 2, Type: "PIR", Label: "Salon"}, {ID: 1, Type: "DWS"}} {
		d, _ := buildDiscoveryPayload("openqiara", s)
		if b, _ := json.Marshal(d); d.DefaultEntityID != "" || regexp.MustCompile("default_entity_id").Match(b) {
			t.Errorf("%+v : identifiant demandé %q", s, d.DefaultEntityID)
		}
	}
}
