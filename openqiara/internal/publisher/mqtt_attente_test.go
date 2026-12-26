package publisher

import (
	"bytes"
	"context"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/eclipse/paho.mqtt.golang/packets"

	"github.com/caligone/openqiara/internal/camera"
	"github.com/caligone/openqiara/internal/mqtt"
)

// G-01 : un courtier qui accepte la connexion puis se tait ne retient jamais l'alarme, qui publie ses états et
// ceux des détecteurs dans le même fil que le clavier.
func TestPublicationsSansAttente(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			if _, err := packets.ReadPacket(c); err == nil {
				_ = packets.NewControlPacket(packets.Connack).Write(c)
			}
		}
	}()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := NewMQTTPublisher(mqtt.Config{Broker: "tcp://" + l.Addr().String()}, slog.New(slog.DiscardHandler))
	if err := m.Start(ctx, []camera.Sensor{{ID: 4, Type: "KPD"}}, nil); err != nil {
		t.Fatal(err)
	}
	for !m.HAPublisher().LinkUp() {
		time.Sleep(10 * time.Millisecond)
	}
	t0 := time.Now()
	for range 20 {
		_ = m.PublishSensorState(ctx, camera.Sensor{ID: 1, Type: "DWS", Open: new(true)})
		_ = m.PublishAlarmState(ctx, "triggered")
		_ = m.PublishNotice(ctx, camera.Sensor{ID: 4, Type: "KPD"}, camera.NoticeTamper)
		if d := time.Since(t0); d > time.Second {
			t.Fatalf("une publication a retenu l'alarme %v", d)
		}
	}
}

// P-03 : un ordre inconnu (« Vacances ») n'arme rien, et le journal le dit.
func TestOrdreInconnuAuJournal(t *testing.T) {
	var journal bytes.Buffer
	m := NewMQTTPublisher(mqtt.Config{}, slog.New(slog.NewTextHandler(&journal, nil)))
	for ordre, attendu := range map[string]string{"ARM_AWAY": "armed_away", "ARM_NIGHT": "armed_night", "DISARM": "disarmed", "ARM_VACATION": ""} {
		if s := m.alarmOrder(ordre); s != attendu {
			t.Errorf("%s → %q, attendu %q", ordre, s, attendu)
		}
	}
	if s := journal.String(); !strings.Contains(s, "level=WARN") || !strings.Contains(s, "ARM_VACATION") || strings.Contains(s, "ARM_AWAY") {
		t.Errorf("journal : %q", s)
	}
}
