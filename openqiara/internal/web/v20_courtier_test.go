package web

// V20, lot 2, constat X-03 : le mot de passe MQTT ne suit pas un changement de
// courtier fait sans lui.

import (
	"net/http"
	"strings"
	"testing"

	"github.com/caligone/openqiara/internal/config"
)

func TestChangerDeCourtierDemandeLeMotDePasseMQTT(t *testing.T) {
	const chez, ailleurs = "tcp://192.168.1.10:1883", "tcp://192.168.1.66:1883"
	for _, c := range []struct {
		nom, garde, corps string
		code              int
		broker, mdp       string
	}{
		{"courtier détourné", "secret-d-essai", `{"broker":"` + ailleurs + `"}`, 400, chez, "secret-d-essai"},
		{"détourné, mot de passe masqué", "secret-d-essai", `{"broker":"` + ailleurs + `","password":"********"}`, 400, chez, "secret-d-essai"},
		{"détourné, avec un autre compte", "secret-d-essai", `{"broker":"` + ailleurs + `","username":"x"}`, 400, chez, "secret-d-essai"},
		{"même hôte, autre port", "secret-d-essai", `{"broker":"tcp://192.168.1.10:1884"}`, 400, chez, "secret-d-essai"},
		{"courtier changé, mot de passe retapé", "secret-d-essai", `{"broker":"` + ailleurs + `","password":"neuf"}`, 200, ailleurs, "neuf"},
		{"page enregistrée sans rien changer", "secret-d-essai", `{"broker":"` + chez + `","username":"camera","topic_prefix":"openqiara"}`, 200, chez, "secret-d-essai"},
		{"autre réglage seul", "secret-d-essai", `{"topic_prefix":"maison"}`, 200, chez, "secret-d-essai"},
		{"aucun mot de passe enregistré", "", `{"broker":"` + ailleurs + `"}`, 200, ailleurs, ""},
	} {
		s, h := maison(t, "", "192.168.1.20/24")
		if err := s.store.Update(func(cfg *config.Config) {
			cfg.MQTT = config.MQTTConfig{Broker: chez, Username: "camera", Password: c.garde, TopicPrefix: "openqiara"}
		}); err != nil {
			t.Fatal(err)
		}
		r := depuis(h, "192.168.1.66:4000", "PUT", "/api/v1/config/mqtt", c.corps, nil)
		m := s.store.Get().MQTT
		if r.Code != c.code || m.Broker != c.broker || m.Password != c.mdp {
			t.Errorf("%s : code %d, courtier %s, mot de passe gardé %v ; attendu %d, %s", c.nom, r.Code, m.Broker, m.Password == c.garde, c.code, c.broker)
		}
		if c.code == http.StatusBadRequest && (!strings.Contains(r.Body.String(), "retapez") || m.Username != "camera") {
			t.Errorf("%s : refus mal expliqué, ou réglage en partie enregistré : %s, compte %s", c.nom, r.Body, m.Username)
		}
	}
}
