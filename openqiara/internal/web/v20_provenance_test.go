package web

// V20, lot 2, constat X-21 : les gestes sensibles faits par la page laissent
// au journal l'adresse d'où ils viennent, et jamais un secret.

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/caligone/openqiara/internal/config"
)

func TestGestesSensiblesAvecProvenance(t *testing.T) {
	s, h := maison(t, "", "192.168.1.20/24")
	var journal bytes.Buffer
	s.log = slog.New(slog.NewTextHandler(&journal, nil))
	s.SetAlarmProvider(&moteur{etat: "armed_away"})
	if err := s.store.Update(func(c *config.Config) {
		c.MQTT.Broker, c.MQTT.Password = "tcp://192.168.1.10:1883", "ancien-secret"
		c.Sensors = []config.SensorEntry{{ID: 4, Type: "KPD"}}
	}); err != nil {
		t.Fatal(err)
	}
	const qui = "192.168.1.66"
	for _, g := range []struct{ nom, methode, chemin, corps string }{
		{"désarmement", "POST", "/commands/alarm", `{"action":"disarm"}`},
		{"courtier changé sans le mot de passe", "PUT", "/config/mqtt", `{"broker":"tcp://192.168.1.66:1883"}`},
		{"courtier changé", "PUT", "/config/mqtt", `{"broker":"tcp://192.168.1.11:1883","password":"nouveau-secret"}`},
		{"courtier avec un compte dans l'adresse", "PUT", "/config/mqtt", `{"broker":"tcp://camera:nouveau-secret@192.168.1.12:1883","password":"nouveau-secret"}`},
		{"mode d'alarme changé", "PUT", "/config/alarm", `{"mode":"alarmo"}`},
		{"codes du clavier changés", "PUT", "/kpd/codes", `{"codes":[{"password":"4826"}]}`},
		{"mot de passe posé", "PUT", "/config/admin", `{"password":"mot-de-passe-page"}`},
	} {
		journal.Reset()
		depuis(h, qui+":4000", g.methode, "/api/v1"+g.chemin, g.corps, nil)
		if !strings.Contains(journal.String(), "depuis="+qui) {
			t.Errorf("%s : pas de provenance au journal : %q", g.nom, journal.String())
		}
		for _, secret := range []string{"ancien-secret", "nouveau-secret", "4826", "mot-de-passe-page"} {
			if strings.Contains(journal.String(), secret) {
				t.Errorf("%s : secret au journal : %q", g.nom, journal.String())
			}
		}
	}
	_ = s.store.Update(func(c *config.Config) { c.Admin.PasswordHash = "" })
	journal.Reset()
	depuis(h, qui+":4000", "DELETE", "/api/v1/config/admin", "", nil)
	if !strings.Contains(journal.String(), "depuis="+qui) {
		t.Errorf("mot de passe retiré : %q", journal.String())
	}
}
