package mqtt

// Revue V19 (lot B), constat E2-03 : l'entité « Script de démarrage » dit où en
// est /data/boot.sh. Une information (pas un problème : coupé est le réglage
// d'origine), publiée par le démon lui-même.

import "testing"

func TestEntiteScriptDeDemarrage(t *testing.T) {
	for _, f := range diagFields {
		if f.Key != "boot_script" {
			continue
		}
		if f.Domain != "sensor" || f.DeviceClass != "" || f.Category != "diagnostic" || f.Name != "Script de démarrage" {
			t.Fatalf("entité %+v", f)
		}
		if guardFed(f.Key) {
			t.Fatal("tenue pour une entité du surveillant de QIARA Plus")
		}
		topic, d := (&HAPublisher{prefix: "openqiara"}).diagDiscovery(f)
		if topic != "homeassistant/sensor/openqiara_diag_boot_script/config" || d.StateTopic != "openqiara/diag/state" || d.UniqueID != "openqiara_diag_boot_script" {
			t.Fatalf("découverte %s %+v", topic, d)
		}
		return
	}
	t.Fatal("entité boot_script absente de diagFields")
}
