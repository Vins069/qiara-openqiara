package web

// V20, lot 2, constat X-07 : un libellé de capteur n'est qu'un nom. Il est
// borné à 64 caractères affichables ; la page ne l'écrit plus dans son code
// (essais/page-web/essai-page.py).

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/caligone/openqiara/internal/camera"
)

func TestLibelleDeCapteurBorne(t *testing.T) {
	s, mux := newTestServerAndMux(t, []camera.Sensor{{ID: 1, Type: "DWS"}})
	h := s.handler(mux)
	pose := func(label string) (int, string) {
		b, _ := json.Marshal(map[string]string{"label": label})
		r := depuis(h, "192.168.1.50:4000", "PUT", "/api/v1/sensors/1", string(b), nil)
		return r.Code, r.Body.String()
	}
	for _, bon := range []string{"Porte d'entrée", `Fenêtre "sud" <2>`, "Chambre d’Élodie", "Garage 🚗", "👨‍👩‍👧 Séjour", "", strings.Repeat("é", 64)} {
		if code, corps := pose(bon); code != http.StatusOK {
			t.Errorf("%q refusé : %d %s", bon, code, corps)
		}
		if got := s.store.Get().Sensors[0].Label; got != bon {
			t.Errorf("libellé enregistré %q, attendu %q", got, bon)
		}
	}
	avant := s.store.Get().Sensors[0].Label
	for _, mauvais := range []string{strings.Repeat("a", 65), "a\nb", "a\x00b", "a\x1b[31m", "a\u2028b", "a\u202eb"} {
		if code, corps := pose(mauvais); code != http.StatusBadRequest || !strings.Contains(corps, "64") {
			t.Errorf("%q accepté : %d %s", mauvais, code, corps)
		}
	}
	if got := s.store.Get().Sensors[0].Label; got != avant {
		t.Errorf("un libellé refusé a été enregistré : %q", got)
	}
}
