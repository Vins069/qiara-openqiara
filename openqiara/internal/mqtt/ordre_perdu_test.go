package mqtt

// D-004 : un ordre qu'Alarmo n'a pas confirmé est oublié pour de bon, et la personne est prévenue au retour.

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"syscall"
	"testing"
	"time"

	"github.com/eclipse/paho.mqtt.golang/packets"

	"github.com/caligone/openqiara/internal/camera"
)

// Un ordre resté sans réponse fait tomber la liaison tout de suite : sinon le noyau, qui réessaie de son côté,
// pourrait le livrer dès que le Wi-Fi revient (joué en vrai dans essais/banc-demon, cas ordre-wifi-brouille).
func TestOrdreSansReponseCoupeLaLiaison(t *testing.T) {
	t.Parallel()
	b, p, ctx := branche(t)
	b.rendMuet(true)
	if err := p.PublishCommand(ctx, "alarmo/command", []byte("DISARM")); err == nil {
		t.Fatal("ordre sans accusé de réception rendu comme transmis")
	}
	attend(t, "liaison lâchée", bref, func() bool { return !p.LinkUp() })
	b.rendMuet(false)
	attend(t, "retour de la liaison", 40*time.Second, p.LinkUp)
	if err := p.PublishCommand(ctx, "alarmo/command", []byte("ARM_AWAY")); err != nil {
		t.Errorf("ordre suivant : %v", err)
	}
	if m := b.sur("alarmo/command"); len(m) != 1 || m[0].valeur != "ARM_AWAY" {
		t.Errorf("reçu par Alarmo : %+v", m)
	}
}

// Au retour, Home Assistant apprend quel ordre n'est pas passé, combien, et l'heure du dernier ; une seule fois.
func TestOrdrePerduAnnonceAuRetour(t *testing.T) {
	t.Parallel()
	const sujet = "openqiara/alarm/lost_order"
	b, p, _ := branche(t)
	coupe(t, b, p)
	p.OrderLost("ARM_AWAY", "not_sent", time.Now())
	avant := time.Now()
	p.OrderLost("DISARM", "not_sent", avant)
	time.Sleep(1200 * time.Millisecond)
	retour(t, b, p)
	attend(t, "avis d'ordre perdu", 5*time.Second, func() bool { return len(b.sur(sujet)) > 0 })
	var v struct {
		At    time.Time `json:"at"`
		Order string    `json:"order"`
		Count int       `json:"count"`
	}
	m := b.sur(sujet)[0]
	if err := json.Unmarshal([]byte(m.valeur), &v); err != nil || !m.retenu {
		t.Fatalf("avis %+v : %v", m, err)
	}
	if v.Order != "DISARM" || v.Count != 2 || v.At.Sub(avant).Abs() > 1100*time.Millisecond {
		t.Errorf("avis : %+v, attendu DISARM, 2 ordres, vers %v", v, avant)
	}
	coupe(t, b, p)
	retour(t, b, p)
	time.Sleep(time.Second)
	if n := len(b.sur(sujet)); n != 1 {
		t.Errorf("avis redit : %d fois", n)
	}
}

// Une liaison que paho ferme lui-même (coupure constatée) ne laisse rien au noyau non plus : fermée d'un coup
// (RST), elle jette ce qui n'était pas parti, au lieu de réessayer des minutes durant. Et une liaison perdue
// pendant qu'un ordre attend ne fait pas tomber la suivante.
func TestLiaisonFermeeSansReste(t *testing.T) {
	t.Parallel()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	fin := make(chan error, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			fin <- err
			return
		}
		_, _ = packets.ReadPacket(c)
		_ = packets.NewControlPacket(packets.Connack).Write(c)
		for err == nil {
			_, err = packets.ReadPacket(c)
		}
		fin <- err
	}()
	p := NewHAPublisher(slog.New(slog.DiscardHandler))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := p.Connect(ctx, Config{Broker: "tcp://" + l.Addr().String()}, nil); err != nil {
		t.Fatal(err)
	}
	p.client.Disconnect(100)
	select {
	case err := <-fin:
		if !errors.Is(err, syscall.ECONNRESET) {
			t.Errorf("fin de liaison vue par le courtier : %v, attendu ECONNRESET", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("liaison jamais fermée")
	}
}

func TestOrdrePerduAvecLaLiaisonEpargneLaSuivante(t *testing.T) {
	t.Parallel()
	b, p, ctx := branche(t)
	b.rendMuet(true)
	fait := make(chan error, 1)
	go func() { fait <- p.PublishCommand(ctx, "alarmo/command", []byte("DISARM")) }()
	time.Sleep(200 * time.Millisecond)
	b.arrete()
	b.rendMuet(false)
	retour(t, b, p)
	if err := <-fait; err == nil {
		t.Fatal("ordre perdu rendu comme transmis")
	}
	n := p.reconnects.Load()
	time.Sleep(3 * time.Second)
	if !p.LinkUp() || p.reconnects.Load() != n {
		t.Error("la nouvelle liaison est tombée à cause d'un ordre de la précédente")
	}
	if m := b.sur("alarmo/command"); len(m) != 0 {
		t.Errorf("ordre reçu au retour : %+v", m)
	}
}

// R1-13 : « Home Assistant est arrêté » ne vaut que pour la liaison où il l'a dit (son « online » a pu passer pendant
// la coupure). Mais dit juste après le retour, pendant que la caméra réannonce ses entités, il compte.
func TestArretDeHomeAssistantDitDesLeRetour(t *testing.T) {
	t.Parallel()
	const sujet = "homeassistant/status"
	b := nouveauCourtier(t)
	ctx, cancel := context.WithCancel(context.Background())
	p := NewHAPublisher(slog.New(slog.DiscardHandler))
	t.Cleanup(func() { cancel(); p.client.Disconnect(0) })
	annonces := make(chan struct{}, 2)
	p.SetOnConnect(func() { annonces <- struct{}{} })
	if err := p.Connect(ctx, Config{Broker: "tcp://" + b.addr}, []camera.Sensor{{ID: 1, Type: "DWS"}, {ID: 2, Type: "PIR"}, {ID: 4, Type: "KPD"}}); err != nil {
		t.Fatal(err)
	}
	p.Subscribe(sujet, func(_ string, v []byte) { p.SetHAStopped(string(v) == "offline") })
	attend(t, "abonnement", 5*time.Second, func() bool { return b.abonne(sujet) })
	<-annonces
	b.pousse(sujet, "offline", 0, false)
	attend(t, "arrêt lu", 3*time.Second, p.HAStopped)
	b.mu.Lock()
	b.lent = 50 * time.Millisecond
	b.mu.Unlock()
	coupe(t, b, p)
	retour(t, b, p)
	attend(t, "arrêt d'avant la coupure oublié", 3*time.Second, func() bool { return b.abonne(sujet) && !p.HAStopped() })
	b.pousse(sujet, "offline", 0, false)
	attend(t, "arrêt lu au retour", 3*time.Second, p.HAStopped)
	select {
	case <-annonces:
		t.Fatal("arrêt d'avant la coupure oublié trop tard, après les annonces")
	default:
	}
	<-annonces
	time.Sleep(200 * time.Millisecond)
	if !p.HAStopped() {
		t.Error("« offline » reçu dès le retour, puis effacé")
	}
}
