package mqtt

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
)

// P-03 : sans la liste des modes, Home Assistant en propose six, dont quatre qui n'arment rien.
func TestPanneauNAnnonceQueLesModesReels(t *testing.T) {
	p, c := newRecordingPublisher()
	p.prefix = "openqiara"
	p.SetAlarmPanel(4, true)
	p.publishAlarmPanel(context.Background())
	for _, m := range c.published {
		if m.topic != "homeassistant/alarm_control_panel/openqiara_4/config" {
			continue
		}
		var d struct {
			Modes []string `json:"supported_features"`
		}
		if err := json.Unmarshal([]byte(m.payload), &d); err != nil || !slices.Equal(d.Modes, []string{"arm_away", "arm_night"}) {
			t.Errorf("modes annoncés : %q (%v)", d.Modes, err)
		}
		return
	}
	t.Fatal("panneau non annoncé")
}

// Mode Alarmo : pas de panneau à nous, mais l'entité des ordres non transmis ; en mode autonome, l'inverse.
func TestPanneauOuOrdresNonTransmis(t *testing.T) {
	for _, autonome := range []bool{true, false} {
		p, c := newRecordingPublisher()
		p.prefix = "openqiara"
		p.SetAlarmPanel(4, autonome)
		p.publishAlarmPanel(context.Background())
		annonce := map[string]bool{}
		for _, m := range c.published {
			annonce[m.topic] = m.payload != "" && m.retain
		}
		delete(annonce, "openqiara/alarm/unsaved") // un état, pas une annonce
		if annonce["homeassistant/alarm_control_panel/openqiara_4/config"] != autonome ||
			annonce["homeassistant/sensor/openqiara_alarm_lost_order/config"] == autonome ||
			annonce["homeassistant/binary_sensor/openqiara_alarm_unsaved/config"] != autonome || len(annonce) != 3 {
			t.Errorf("autonome=%v : %v", autonome, annonce)
		}
	}
}
