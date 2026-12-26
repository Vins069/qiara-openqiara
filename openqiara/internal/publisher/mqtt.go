package publisher

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/caligone/openqiara/internal/camera"
	"github.com/caligone/openqiara/internal/mqtt"
)

// MQTTPublisher wraps the existing HAPublisher to implement the Publisher interface.
type MQTTPublisher struct {
	pub *mqtt.HAPublisher
	cfg mqtt.Config
	log *slog.Logger

	// PublishAlarmEntity controls whether HA auto-discovery publishes an
	// alarm_control_panel entity for openqiara. Set to false when running
	// in "alarmo" mode so Alarmo is the only alarm entity in HA.
	PublishAlarmEntity bool

	kpdID int // first KPD sensor ID (for alarm)

	queue chan func() // publications to come (later)

	latestMu sync.Mutex
	latest   map[int]int // what each sensor said last: a number, bumped by each state (latestMu)
}

// queueSize holds what a camera says in the minute paho takes, at worst, to
// give up on a silent connection.
const queueSize = 256

var errQueueFull = errors.New("mqtt: too many publications waiting")

// later has a publication made by run, in order. The caller is the alarm's
// loop: with a broker that takes the messages and does not answer, each one
// waits 5 s, and the keypad would wait behind them.
func (m *MQTTPublisher) later(what string, publish func() error) error {
	select {
	case m.queue <- func() {
		if err := publish(); err != nil {
			m.log.Warn("mqtt publish failed", "what", what, "error", err)
		}
	}:
		return nil
	default:
		return errQueueFull
	}
}

func (m *MQTTPublisher) run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case publish := <-m.queue:
			publish()
		}
	}
}

// NewMQTTPublisher creates a new MQTT publisher adapter.
// publishAlarmEntity controls whether the alarm_control_panel discovery
// is published (standalone mode) or skipped (alarmo mode).
func NewMQTTPublisher(cfg mqtt.Config, logger *slog.Logger) *MQTTPublisher {
	return &MQTTPublisher{
		pub:                mqtt.NewHAPublisher(logger),
		cfg:                cfg,
		log:                logger,
		PublishAlarmEntity: true,
		queue:              make(chan func(), queueSize),
	}
}

// HAPublisher returns the underlying HAPublisher for backward compatibility.
func (m *MQTTPublisher) HAPublisher() *mqtt.HAPublisher {
	return m.pub
}

// IsConnected reports the live MQTT connection state.
func (m *MQTTPublisher) IsConnected() bool {
	return m.pub.IsConnected()
}

func (m *MQTTPublisher) Start(ctx context.Context, sensors []camera.Sensor, cmds *CommandHandler) error {
	// The panel: announced, or removed in alarmo mode (a duplicate of
	// Alarmo's), at every connection. No initial state here: a hardcoded
	// "disarmed" made HA see a phantom disarm at every boot (#58). main
	// publishes the real state after the alarm engine starts, and on every
	// connect.
	kpd := 0
	if i := slices.IndexFunc(sensors, func(s camera.Sensor) bool { return s.Type == "KPD" }); i >= 0 {
		kpd = sensors[i].ID
	}
	m.pub.SetAlarmPanel(kpd, m.PublishAlarmEntity)
	go m.run(ctx)
	if err := m.pub.Connect(ctx, m.cfg, sensors); err != nil {
		return err
	}

	// Find KPD for alarm
	for _, s := range sensors {
		if s.Type == "KPD" {
			m.kpdID = s.ID

			// Subscribe to alarm commands from HA
			if cmds != nil && cmds.OnAlarmCommand != nil {
				// In order, but not on paho's thread: in alarmo mode the
				// order is passed on to Alarmo, and the broker's answer to
				// it can be behind the next message, which that thread
				// would not read.
				orders := make(chan string, 16)
				go func() {
					for {
						select {
						case <-ctx.Done():
							return
						case state := <-orders:
							cmds.OnAlarmCommand(state)
						}
					}
				}()
				m.pub.SetupAlarmCommandHandler(s.ID, func(command string) {
					state := m.alarmOrder(command)
					if state == "" {
						return
					}
					select {
					case orders <- state:
					case <-ctx.Done():
					}
				}, m.log)
			}
			break
		}
	}

	// Subscribe to siren commands
	if cmds != nil && cmds.OnSirenCommand != nil {
		m.pub.SetupSirenCommandHandler(sensors, func(sensorID int, command string) {
			on := strings.Contains(command, "true") || strings.Contains(command, "ON")
			cmds.OnSirenCommand(sensorID, on)
		}, m.log)
	}

	return nil
}

// alarmOrder is the state an order of Home Assistant asks for, "" for an
// order we do not have.
func (m *MQTTPublisher) alarmOrder(command string) string {
	switch command {
	case "ARM_AWAY":
		return "armed_away"
	case "ARM_NIGHT":
		return "armed_night"
	case "DISARM":
		return "disarmed"
	}
	m.log.Warn("unknown alarm order, nothing done", "command", command)
	return ""
}

// PublishSensorState, PublishNotice and PublishAlarmState never wait for the
// broker (later).
func (m *MQTTPublisher) PublishSensorState(ctx context.Context, sensor camera.Sensor) error {
	at := time.Now()
	m.latestMu.Lock()
	if m.latest == nil {
		m.latest = map[int]int{}
	}
	m.latest[sensor.ID]++
	n := m.latest[sensor.ID]
	m.latestMu.Unlock()
	return m.later("sensor state", func() error {
		m.latestMu.Lock()
		superseded := m.latest[sensor.ID] != n
		m.latestMu.Unlock()
		return m.pub.PublishSensorEvent(ctx, sensor, at, superseded)
	})
}

// PublishNotice sends a tamper, emergency or reboot notice of a sensor as a
// Home Assistant event.
func (m *MQTTPublisher) PublishNotice(ctx context.Context, sensor camera.Sensor, notice string) error {
	at := time.Now()
	return m.later("notice", func() error { return m.pub.PublishNotice(ctx, sensor, notice, at) })
}

func (m *MQTTPublisher) PublishAlarmState(ctx context.Context, state string) error {
	if m.kpdID == 0 {
		return nil
	}
	return m.later("alarm state", func() error { return m.pub.PublishAlarmState(ctx, m.kpdID, state) })
}

// PublishShutter says where the shutter is when its turn comes: moved twice
// meanwhile, the last position is said twice, never an old one last.
func (m *MQTTPublisher) PublishShutter(ctx context.Context, open func() bool) error {
	return m.later("shutter state", func() error { return m.pub.PublishShutterState(ctx, open()) })
}

// PublishAlarmSaved says whether the alarm's state is on the card.
func (m *MQTTPublisher) PublishAlarmSaved(ctx context.Context, saved bool) error {
	return m.later("alarm saved", func() error { return m.pub.PublishAlarmSaved(ctx, saved) })
}

func (m *MQTTPublisher) Close() error {
	return m.pub.Close()
}
