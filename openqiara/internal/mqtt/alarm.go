package mqtt

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
)

// alarmDiscoveryPayload is the HA MQTT auto-discovery config for alarm_control_panel.
type alarmDiscoveryPayload struct {
	Name          string   `json:"name"`
	UniqueID      string   `json:"unique_id"`
	StateTopic    string   `json:"state_topic"`
	CommandTopic  string   `json:"command_topic"`
	Features      []string `json:"supported_features"` // the modes: all six of Home Assistant's if absent
	CodeArmReq    bool     `json:"code_arm_required"`
	CodeDisarmReq bool     `json:"code_disarm_required"`
	Device        haDevice `json:"device"`
}

// alarmPanel is the alarm_control_panel of the keypad: announced
// (standalone mode), or removed (alarmo mode: Alarmo is the only panel).
type alarmPanel struct {
	sensorID int // the keypad, 0 for none: no panel either way
	announce bool
}

// SetAlarmPanel says whether the keypad's panel is announced or removed, at
// every connection: with the broker down at the start, or restarted without
// its retained messages, Home Assistant still gets it. Call it before
// Connect.
func (p *HAPublisher) SetAlarmPanel(sensorID int, announce bool) {
	p.panel = &alarmPanel{sensorID: sensorID, announce: announce}
}

// publishAlarmPanel applies SetAlarmPanel. Called on each connection, like
// republishDiscovery: without p.mu.
func (p *HAPublisher) publishAlarmPanel(ctx context.Context) {
	if p.panel == nil {
		return
	}
	p.publishLostOrderDiscovery(ctx, !p.panel.announce)
	p.publishUnsavedDiscovery(ctx, p.panel.announce)
	if p.panel.sensorID == 0 {
		return
	}
	topic := fmt.Sprintf("homeassistant/alarm_control_panel/openqiara_%d/config", p.panel.sensorID)
	payload := []byte{} // removes a panel left by an earlier standalone run
	if p.panel.announce {
		payload, _ = json.Marshal(alarmDiscoveryPayload{
			Name:          "OpenQiara Alarm",
			UniqueID:      "openqiara_alarm",
			StateTopic:    fmt.Sprintf("%s/alarm/state", p.prefix),
			CommandTopic:  fmt.Sprintf("%s/alarm/set", p.prefix),
			Features:      []string{"arm_away", "arm_night"},
			CodeArmReq:    false,
			CodeDisarmReq: false,
			Device: haDevice{
				Identifiers:  []string{"openqiara_alarm"},
				Name:         "OpenQiara Alarm",
				Manufacturer: "OpenQiara",
				Model:        "DomusRF Alarm",
			},
		})
	}
	if err := p.publish(ctx, topic, payload, retained); err != nil {
		p.log.Warn("alarm panel discovery failed", "error", err)
	}
}

func unsavedTopic(prefix string) string { return prefix + "/alarm/unsaved" }

// publishUnsavedDiscovery announces the "alarm state not saved" entity and
// its state (standalone mode), or removes it.
func (p *HAPublisher) publishUnsavedDiscovery(ctx context.Context, announce bool) {
	payload := []byte{}
	if announce {
		payload, _ = json.Marshal(discoveryPayload{
			Name:            "État de l'alarme non enregistré",
			UniqueID:        "openqiara_alarm_unsaved",
			DeviceClass:     "problem",
			StateTopic:      unsavedTopic(p.prefix),
			EntityCategory:  "diagnostic",
			Device:          cameraDevice(),
			DefaultEntityID: "binary_sensor.openqiara_camera_etat_de_l_alarme_non_enregistre",
		})
	}
	if err := p.publish(ctx, "homeassistant/binary_sensor/openqiara_alarm_unsaved/config", payload, retained); err != nil {
		p.log.Warn("alarm unsaved discovery failed", "error", err)
		return
	}
	if announce {
		_ = p.PublishAlarmSaved(ctx, !p.unsaved.Load())
	}
}

// PublishAlarmSaved says whether the alarm's state is on the card. When it
// is not, a restart brings an older state back.
func (p *HAPublisher) PublishAlarmSaved(ctx context.Context, saved bool) error {
	p.unsaved.Store(!saved)
	state := "ON"
	if saved {
		state = "OFF"
	}
	return p.publish(ctx, unsavedTopic(p.prefix), []byte(state), retained)
}

// lostOrder is what Home Assistant is told of the orders for Alarmo that
// could not be sent: the last one, and how many since the last report.
type lostOrder struct {
	order  string
	reason string
	at     time.Time
	count  int
}

func lostOrderTopic(prefix string) string { return prefix + "/alarm/lost_order" }

// publishLostOrderDiscovery announces the "last order not sent" entity
// (alarmo mode), or removes it. Retained, like its state: Home Assistant may
// come back after the camera has reported.
func (p *HAPublisher) publishLostOrderDiscovery(ctx context.Context, announce bool) {
	payload := []byte{}
	if announce {
		payload, _ = json.Marshal(discoveryPayload{
			Name:                "Dernier ordre non transmis",
			UniqueID:            "openqiara_alarm_lost_order",
			DeviceClass:         "timestamp",
			StateTopic:          lostOrderTopic(p.prefix),
			ValueTemplate:       "{{ value_json.at | default('None') }}", // None: the time is not known (dated)
			JSONAttributesTopic: lostOrderTopic(p.prefix),
			Icon:                "mdi:shield-alert-outline",
			Device:              cameraDevice(),
			DefaultEntityID:     "sensor.openqiara_camera_dernier_ordre_non_transmis",
		})
	}
	if err := p.publish(ctx, "homeassistant/sensor/openqiara_alarm_lost_order/config", payload, retained); err != nil {
		p.log.Warn("lost order discovery failed", "error", err)
	}
}

// OrderLost records an order that had no effect on Alarmo, given at at, and
// why ("not_sent", "home_assistant_stopped", "no_answer"). It is never sent
// again; Home Assistant learns of it as soon as the connection is back.
func (p *HAPublisher) OrderLost(order, reason string, at time.Time) {
	p.lostMu.Lock()
	n := 1
	if p.lost != nil {
		n += p.lost.count
	}
	p.lost = &lostOrder{order: order, reason: reason, at: at, count: n}
	p.lostMu.Unlock()
	if p.LinkUp() { // back already
		go p.publishLostOrder()
	} else {
		p.keepMissedSoon()
	}
}

// publishLostOrder reports the orders lost, once. Without lostMu while it
// waits for the broker: OrderLost is called by the alarm's loop.
func (p *HAPublisher) publishLostOrder() {
	p.lostMu.Lock()
	lost := p.lost
	p.lostMu.Unlock()
	if lost == nil {
		return
	}
	defer p.keepMissedSoon()
	v := map[string]any{"order": lost.order, "reason": lost.reason, "count": lost.count}
	if at, ago := dated(lost.at, time.Now()); at != "" {
		v["at"] = at
	} else if ago != nil {
		v["ago_s"] = *ago
	}
	payload, _ := json.Marshal(v)
	if err := p.publishOnce(lostOrderTopic(p.prefix), payload, retained); err != nil {
		p.log.Warn("lost order not reported yet", "error", err)
		return
	}
	p.lostMu.Lock()
	if p.lost == lost { // else another one was lost meanwhile: reported next
		p.lost = nil
	}
	p.lostMu.Unlock()
}

// PublishAlarmState publishes the current alarm state.
// action should be one of: "disarmed", "armed_away", "armed_night", "triggered"
func (p *HAPublisher) PublishAlarmState(ctx context.Context, _ int, action string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	topic := fmt.Sprintf("%s/alarm/state", p.prefix)
	if err := p.publish(ctx, topic, []byte(action), retained); err != nil {
		return err
	}
	// TODO: Alarmo integration — need to determine correct command format
	// (plain string vs JSON with code) for alarmo/command topic.
	return nil
}

// SetupAlarmCommandHandler subscribes to the command topic and calls the callback
// when HA sends a command (e.g., arm_away, disarm).
func (p *HAPublisher) SetupAlarmCommandHandler(sensorID int, callback func(command string), logger *slog.Logger) {
	topic := fmt.Sprintf("%s/alarm/set", p.prefix)
	handler := func(_ paho.Client, msg paho.Message) {
		cmd := string(msg.Payload())
		// A retained command is replayed by the broker at every
		// subscription, i.e. at every start of OpenQiara: a retained DISARM
		// would disarm the alarm (or ask Alarmo to) after each restart. A
		// command is a moment, never a state: ignored, as for the siren and
		// the shutter.
		if msg.Retained() {
			logger.Warn("retained alarm command ignored", "command", cmd, "topic", msg.Topic())
			return
		}
		logger.Info("alarm command received", "command", cmd, "topic", msg.Topic())
		if callback != nil {
			callback(cmd)
		}
	}

	p.subscribe(topic, qos, handler)
}
