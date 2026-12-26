package web

// V20, lot 2, constats G-03 et G-02 côté page : la page ne dit jamais
// « armée » quand rien ne l'est. Mode d'alarme changé mais pas encore en
// service : armement refusé, redémarrage demandé. Ordre non transmis : erreur.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caligone/openqiara/internal/config"
)

// moteur est un faux moteur d'alarme (mode autonome).
type moteur struct {
	etat   string
	ordres []string
}

func (m *moteur) Snapshot() AlarmSnapshot { return AlarmSnapshot{State: m.etat} }
func (m *moteur) HandleCommand(c string) {
	m.ordres = append(m.ordres, c)
	m.etat = map[string]string{"arm_away": "armed_away", "arm_night": "armed_night", "disarm": "disarmed"}[c]
}
func (m *moteur) SetTimings(time.Duration, time.Duration) {}

// demarre rend une page lancée dans ce mode d'alarme, et les ordres transmis.
func demarre(t *testing.T, mode string) (*Server, func(method, path, body string) (int, map[string]any), *[]string) {
	t.Helper()
	s0, _ := maison(t, "", "192.168.1.20/24")
	if err := s0.store.Update(func(c *config.Config) { c.Alarm.Mode = mode; c.MQTT.Broker = "tcp://h:1883" }); err != nil {
		t.Fatal(err)
	}
	var ordres []string
	s := NewServer(s0.cam, s0.store, s0.mqttOK, &MQTTCallbacks{OnAlarmCommand: func(_ context.Context, c string) { ordres = append(ordres, c) }}, s0.staticFS, s0.log)
	mux, err := s.routes()
	if err != nil {
		t.Fatal(err)
	}
	h := s.handler(mux)
	return s, func(method, path, body string) (int, map[string]any) {
		r := depuis(h, "192.168.1.50:4000", method, "/api/v1"+path, body, nil)
		var m map[string]any
		_ = json.Unmarshal(r.Body.Bytes(), &m)
		return r.Code, m
	}, &ordres
}

func TestModeAlarmeChangePasEncoreEnService(t *testing.T) {
	t.Run("Alarmo vers autonome", func(t *testing.T) {
		s, api, ordres := demarre(t, "alarmo")
		s.SetAlarmState("armed_away") // ce qu'Alarmo disait avant le changement
		if code, r := api("PUT", "/config/alarm", `{"mode":"standalone"}`); code != 200 || r["restart_required"] != true {
			t.Errorf("changement de mode : %d %v, restart_required attendu", code, r)
		}
		for _, a := range []string{"arm_away", "arm_night"} {
			code, r := api("POST", "/commands/alarm", `{"action":"`+a+`"}`)
			if msg, _ := r["error"].(string); code != http.StatusConflict || !strings.Contains(msg, "edémarrez") {
				t.Errorf("%s : %d %v, refus expliqué attendu", a, code, r)
			}
		}
		if len(*ordres) != 0 {
			t.Errorf("ordres partis malgré le refus : %v", *ordres)
		}
		// R3-02 : Alarmo commande la maison jusqu'au redémarrage. La page dit son état, et désarmer lui parvient.
		if _, r := api("GET", "/alarm", ""); r["state"] != "armed_away" || r["restart_required"] != true {
			t.Errorf("état montré : %v ; Alarmo, en service, est armé", r)
		}
		s.mqttCB.OnAlarmOrder = func(context.Context, string) error { return errors.New("injoignable") }
		if code, _ := api("POST", "/commands/alarm", `{"action":"disarm"}`); code != http.StatusServiceUnavailable {
			t.Errorf("désarmement non transmis à Alarmo : %d", code)
		}
		if _, r := api("GET", "/alarm", ""); r["state"] != "armed_away" {
			t.Errorf("désarmement non transmis, état montré : %v", r)
		}
		s.mqttCB.OnAlarmOrder = nil
		if code, r := api("POST", "/commands/alarm", `{"action":"disarm"}`); code != 200 || !slices.Equal(*ordres, []string{"disarm"}) {
			t.Errorf("désarmement : %d %v, ordres %v", code, r, *ordres)
		}
		if _, r := api("GET", "/alarm", ""); r["state"] != "disarmed" || r["restart_required"] != true {
			t.Errorf("après le désarmement : %v", r)
		}
		*ordres = nil
		if _, r := api("GET", "/config/alarm", ""); r["restart_required"] != true {
			t.Errorf("configuration : %v", r)
		}
		// revenu au mode en service : tout remarche sans redémarrer
		if _, r := api("PUT", "/config/alarm", `{"mode":"alarmo"}`); r["restart_required"] != false {
			t.Errorf("retour au mode en service : %v", r)
		}
		if code, _ := api("POST", "/commands/alarm", `{"action":"arm_away"}`); code != 200 || !slices.Equal(*ordres, []string{"arm_away"}) {
			t.Errorf("retour au mode en service : %d, ordres %v", code, *ordres)
		}
	})
	t.Run("Alarmo en service, moteur présent", func(t *testing.T) {
		s, api, _ := demarre(t, "alarmo")
		m := &moteur{etat: "disarmed"} // main.go n'en donne pas dans ce mode ; il ne compterait pas
		s.SetAlarmProvider(m)
		s.SetAlarmState("armed_away")
		api("PUT", "/config/alarm", `{"mode":"standalone"}`)
		if _, r := api("GET", "/alarm", ""); r["state"] != "armed_away" {
			t.Errorf("état montré : %v", r)
		}
		if code, _ := api("POST", "/commands/alarm", `{"action":"disarm"}`); code != 200 || len(m.ordres) != 0 {
			t.Errorf("désarmement : %d, ordres au moteur %v", code, m.ordres)
		}
	})
	t.Run("autonome vers Alarmo", func(t *testing.T) {
		s, api, ordres := demarre(t, "standalone")
		m := &moteur{etat: "armed_away"}
		s.SetAlarmProvider(m)
		if _, r := api("PUT", "/config/alarm", `{"mode":"alarmo"}`); r["restart_required"] != true {
			t.Errorf("changement de mode : %v", r)
		}
		// R3-02 : l'état est celui du moteur en service, pas celui d'Alarmo, pas encore écouté
		if _, r := api("GET", "/alarm", ""); r["state"] != "armed_away" || r["restart_required"] != true {
			t.Errorf("état montré : %v ; le moteur en service est armé", r)
		}
		if code, r := api("POST", "/commands/alarm", `{"action":"arm_night"}`); code != http.StatusConflict {
			t.Errorf("armement : %d %v", code, r)
		}
		// désarmer atteint toujours le moteur en service, qui peut sonner
		if code, _ := api("POST", "/commands/alarm", `{"action":"disarm"}`); code != 200 || m.etat != "disarmed" || !slices.Equal(*ordres, []string{"disarm"}) {
			t.Errorf("désarmement : %d, moteur %s, ordres %v", code, m.etat, *ordres)
		}
	})
	t.Run("autonome vers Alarmo, Home Assistant injoignable", func(t *testing.T) {
		s, api, _ := demarre(t, "standalone")
		m := &moteur{etat: "armed_away"}
		s.SetAlarmProvider(m)
		s.mqttCB.OnAlarmOrder = func(context.Context, string) error { return errors.New("injoignable") }
		api("PUT", "/config/alarm", `{"mode":"alarmo"}`)
		if code, r := api("POST", "/commands/alarm", `{"action":"disarm"}`); code != 200 || m.etat != "disarmed" {
			t.Errorf("le moteur est désarmé, la page doit le dire : %d %v, moteur %s", code, r, m.etat)
		}
	})
	t.Run("autres réglages", func(t *testing.T) {
		_, api, _ := demarre(t, "standalone")
		if _, r := api("PUT", "/config/alarm", `{"mode":"standalone","arming_delay_seconds":30}`); r["restart_required"] != false {
			t.Errorf("mode inchangé : %v", r)
		}
		if code, _ := api("POST", "/commands/alarm", `{"action":"arm_away"}`); code != 200 {
			t.Errorf("armement en mode autonome : %d", code)
		}
	})
	t.Run("mode dit par main.go", func(t *testing.T) {
		s, api, _ := demarre(t, "alarmo")
		s.SetAlarmModeInService("standalone")
		if code, _ := api("POST", "/commands/alarm", `{"action":"arm_away"}`); code != http.StatusConflict {
			t.Errorf("armement : %d", code)
		}
	})
}

func TestOrdreDAlarmeNonTransmis(t *testing.T) {
	s, api, _ := demarre(t, "alarmo")
	s.SetAlarmState("disarmed")
	var recu []string
	var panne error
	s.mqttCB.OnAlarmOrder = func(_ context.Context, c string) error { recu = append(recu, c); return panne }
	ch := s.hub.Subscribe()
	defer s.hub.Unsubscribe(ch)

	panne = errors.New("Home Assistant ne répond pas")
	code, r := api("POST", "/commands/alarm", `{"action":"arm_away"}`)
	if msg, _ := r["error"].(string); code != http.StatusServiceUnavailable || !strings.Contains(msg, "non transmis") || !strings.Contains(msg, "Home Assistant ne répond pas") {
		t.Errorf("ordre non transmis : %d %v", code, r)
	}
	if _, r := api("GET", "/alarm", ""); r["state"] != "disarmed" || len(ch) != 0 {
		t.Errorf("après l'échec : état %v, %d événement(s) envoyé(s) aux pages ouvertes", r, len(ch))
	}
	panne = nil
	if code, r := api("POST", "/commands/alarm", `{"action":"arm_away"}`); code != 200 || r["state"] != "armed_away" || len(ch) != 1 {
		t.Errorf("ordre transmis : %d %v", code, r)
	}
	if !slices.Equal(recu, []string{"arm_away", "arm_away"}) {
		t.Errorf("ordres reçus %v : OnAlarmOrder doit remplacer OnAlarmCommand, une fois par clic", recu)
	}
}

// Le redémarrage n'est demandé pour MQTT que si un réglage n'est pas en service.
func TestRedemarrageMQTTSeulementSiUtile(t *testing.T) {
	_, api, _ := demarre(t, "standalone")
	for _, c := range []struct {
		corps string
		veut  bool
	}{{`{"broker":"tcp://h:1883"}`, false}, {`{"broker":"tcp://autre:1883"}`, true}, {`{"topic_prefix":""}`, true}, {`{"broker":"tcp://h:1883"}`, false}} {
		if code, r := api("PUT", "/config/mqtt", c.corps); code != 200 || r["reboot_required"] != c.veut {
			t.Errorf("%s : %d %v, attendu %v", c.corps, code, r, c.veut)
		}
	}
}

// Page ouverte avant que l'alarme soit lancée (la caméra démarre, le courtier
// tarde) : la V19 répondait « armée » sans que rien ne le soit.
func TestOrdreDAlarmePendantLeDemarrage(t *testing.T) {
	s, api, _ := demarre(t, "standalone")
	s.mqttCB.OnAlarmCommand = nil
	if code, r := api("POST", "/commands/alarm", `{"action":"arm_away"}`); code != http.StatusServiceUnavailable || r["error"] == nil {
		t.Errorf("armement pendant le démarrage : %d %v", code, r)
	}
	if _, r := api("GET", "/alarm", ""); r["state"] != "disarmed" {
		t.Errorf("état montré : %v", r)
	}
}
