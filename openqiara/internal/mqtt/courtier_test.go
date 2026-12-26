package mqtt

// Petit courtier MQTT 3.1.1 d'essai : le vrai client (paho) y est branché par TCP, sur la boucle locale.
//
// Ce qu'il imite d'un courtier comme Mosquitto : connexion et session gardée (CleanSession=false),
// abonnements, dernière valeur retenue, accusés de réception, messages QoS 1 gardés pour un client absent,
// arrêt et retour sur le même port, liaison ouverte mais muette, client tenu à l'écart.
// Ce qu'il n'imite pas : mot de passe, TLS, droits, QoS 2, limites de taille ou de file, dernier message
// (« will »), délais réels d'un Wi-Fi. Il ne dit donc rien d'un vrai Mosquitto ni de Home Assistant.

import (
	"context"
	"log/slog"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eclipse/paho.mqtt.golang/packets"
)

type recu struct {
	topic, valeur string
	retenu, bis   bool // drapeaux RETAIN et DUP
	a             time.Time
}

type session struct {
	abonnements map[string]byte // filtre → QoS
	attente     []recu          // messages QoS 1 arrivés pendant l'absence du client
	conn        net.Conn        // nil : client absent
}

type courtier struct {
	mu       sync.Mutex
	addr     string
	l        net.Listener
	conns    map[net.Conn]bool
	sessions map[string]*session
	retenus  map[string]string
	recus    []recu
	lent     time.Duration // attente avant chaque accusé : un Wi-Fi moyen
	muet     bool          // accepte et lit, mais ne répond plus rien
	ecarte   bool          // coupe tout client qui se présente
	id       uint16
}

func nouveauCourtier(t *testing.T) *courtier {
	t.Helper()
	b := &courtier{conns: map[net.Conn]bool{}, sessions: map[string]*session{}, retenus: map[string]string{}}
	b.demarre(t)
	t.Cleanup(b.arrete)
	return b
}

// demarre écoute, sur le port d'avant s'il y en a eu un.
func (b *courtier) demarre(t *testing.T) {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	a := b.addr
	if a == "" {
		a = "127.0.0.1:0"
	}
	l, err := net.Listen("tcp", a)
	if err != nil {
		t.Fatalf("courtier d'essai : %v", err)
	}
	b.l, b.addr = l, l.Addr().String()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			b.mu.Lock()
			if b.ecarte || b.l != l {
				b.mu.Unlock()
				_ = c.Close()
				continue
			}
			b.conns[c] = true
			b.mu.Unlock()
			go b.sert(c)
		}
	}()
}

// arrete ferme le port et toutes les liaisons ; sessions et valeurs retenues sont gardées, comme par un
// Mosquitto qui les écrit sur le disque.
func (b *courtier) arrete() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.l != nil {
		_ = b.l.Close()
		b.l = nil
	}
	b.coupeLocked()
}

func (b *courtier) coupeLocked() {
	for c := range b.conns {
		_ = c.Close()
	}
	b.conns = map[net.Conn]bool{}
	for _, s := range b.sessions {
		s.conn = nil
	}
}

// ecarter coupe les clients et refuse leur retour (caméra sans Wi-Fi, courtier en marche), ou les laisse revenir.
func (b *courtier) ecarter(v bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ecarte = v
	if v {
		b.coupeLocked()
	}
}

func (b *courtier) rendMuet(v bool) { b.mu.Lock(); b.muet = v; b.mu.Unlock() }

func (b *courtier) sert(c net.Conn) {
	defer func() {
		b.mu.Lock()
		delete(b.conns, c)
		for _, s := range b.sessions {
			if s.conn == c {
				s.conn = nil
			}
		}
		b.mu.Unlock()
		_ = c.Close()
	}()
	for {
		p, err := packets.ReadPacket(c)
		if err != nil {
			return
		}
		b.mu.Lock()
		if !b.muet && b.conns[c] {
			b.traiteLocked(c, p)
		}
		b.mu.Unlock()
	}
}

func (b *courtier) traiteLocked(c net.Conn, p packets.ControlPacket) {
	switch p := p.(type) {
	case *packets.ConnectPacket:
		s := b.sessions[p.ClientIdentifier]
		a := packets.NewControlPacket(packets.Connack).(*packets.ConnackPacket)
		a.SessionPresent = s != nil && !p.CleanSession
		if s == nil || p.CleanSession {
			s = &session{abonnements: map[string]byte{}}
			b.sessions[p.ClientIdentifier] = s
		}
		s.conn = c
		_ = a.Write(c)
		attente := s.attente
		s.attente = nil
		for _, m := range attente {
			b.envoieLocked(c, m, 1)
		}
	case *packets.PublishPacket:
		b.recus = append(b.recus, recu{p.TopicName, string(p.Payload), p.Retain, p.Dup, time.Now()})
		b.diffuseLocked(p.TopicName, string(p.Payload), p.Qos, p.Retain)
		time.Sleep(b.lent)
		if p.Qos == 1 {
			a := packets.NewControlPacket(packets.Puback).(*packets.PubackPacket)
			a.MessageID = p.MessageID
			_ = a.Write(c)
		}
	case *packets.SubscribePacket:
		a := packets.NewControlPacket(packets.Suback).(*packets.SubackPacket)
		a.MessageID = p.MessageID
		for i, f := range p.Topics {
			a.ReturnCodes = append(a.ReturnCodes, min(p.Qoss[i], 1))
			for _, s := range b.sessions {
				if s.conn == c {
					s.abonnements[f] = min(p.Qoss[i], 1)
				}
			}
		}
		_ = a.Write(c)
		for _, f := range p.Topics {
			for topic, v := range b.retenus {
				if filtre(f, topic) {
					b.envoieLocked(c, recu{topic: topic, valeur: v, retenu: true}, 0)
				}
			}
		}
	case *packets.UnsubscribePacket:
		for _, s := range b.sessions {
			if s.conn == c {
				for _, f := range p.Topics {
					delete(s.abonnements, f)
				}
			}
		}
		a := packets.NewControlPacket(packets.Unsuback).(*packets.UnsubackPacket)
		a.MessageID = p.MessageID
		_ = a.Write(c)
	case *packets.PingreqPacket:
		_ = packets.NewControlPacket(packets.Pingresp).Write(c)
	case *packets.DisconnectPacket:
		_ = c.Close()
	}
}

func (b *courtier) diffuseLocked(topic, valeur string, qos byte, retenir bool) {
	if retenir {
		if valeur == "" {
			delete(b.retenus, topic)
		} else {
			b.retenus[topic] = valeur
		}
	}
	for _, s := range b.sessions {
		for f, q := range s.abonnements {
			if !filtre(f, topic) {
				continue
			}
			if m := (recu{topic: topic, valeur: valeur}); s.conn != nil {
				b.envoieLocked(s.conn, m, min(q, qos))
			} else if min(q, qos) == 1 {
				s.attente = append(s.attente, m)
			}
			break
		}
	}
}

func (b *courtier) envoieLocked(c net.Conn, m recu, qos byte) {
	p := packets.NewControlPacket(packets.Publish).(*packets.PublishPacket)
	p.TopicName, p.Payload, p.Retain, p.Qos = m.topic, []byte(m.valeur), m.retenu, qos
	if qos > 0 {
		b.id++
		p.MessageID = b.id
	}
	_ = p.Write(c)
}

// filtre : correspondance d'un sujet avec un filtre d'abonnement (+ et # compris).
func filtre(f, topic string) bool {
	fs, ts := strings.Split(f, "/"), strings.Split(topic, "/")
	for i, x := range fs {
		if x == "#" {
			return true
		}
		if i >= len(ts) || x != "+" && x != ts[i] {
			return false
		}
	}
	return len(fs) == len(ts)
}

// pousse publie comme le ferait un autre client (Home Assistant).
func (b *courtier) pousse(topic, valeur string, qos byte, retenir bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.diffuseLocked(topic, valeur, qos, retenir)
}

// sur rend ce que la caméra a publié sur un sujet, dans l'ordre d'arrivée.
func (b *courtier) sur(topic string) (out []recu) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, m := range b.recus {
		if m.topic == topic {
			out = append(out, m)
		}
	}
	return
}

func (b *courtier) abonne(f string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, s := range b.sessions {
		if _, ok := s.abonnements[f]; ok && s.conn != nil {
			return true
		}
	}
	return false
}

func attend(t *testing.T, quoi string, d time.Duration, f func() bool) {
	t.Helper()
	for fin := time.Now().Add(d); time.Now().Before(fin); time.Sleep(10 * time.Millisecond) {
		if f() {
			return
		}
	}
	t.Fatalf("attendu en vain pendant %v : %s", d, quoi)
}

// branche connecte le vrai client de la caméra au courtier d'essai.
func branche(t *testing.T) (*courtier, *HAPublisher, context.Context) {
	t.Helper()
	b := nouveauCourtier(t)
	ctx, cancel := context.WithCancel(context.Background())
	p := NewHAPublisher(slog.New(slog.DiscardHandler))
	t.Cleanup(func() {
		cancel()
		if p.client != nil {
			p.client.Disconnect(0)
		}
	})
	if err := p.Connect(ctx, Config{Broker: "tcp://" + b.addr}, nil); err != nil {
		t.Fatal(err)
	}
	// La configuration du cache est la dernière publication faite à la connexion.
	topic, _ := ShutterDiscoveryPayload("openqiara")
	attend(t, "découverte publiée", 10*time.Second, func() bool { return len(b.sur(topic)) > 0 && p.LinkUp() })
	return b, p, ctx
}

func coupe(t *testing.T, b *courtier, p *HAPublisher) {
	t.Helper()
	b.arrete()
	attend(t, "coupure vue par le client", 5*time.Second, func() bool { return !p.LinkUp() })
}

func retour(t *testing.T, b *courtier, p *HAPublisher) {
	t.Helper()
	b.demarre(t)
	attend(t, "retour de la liaison", 40*time.Second, p.LinkUp)
}

// defautConnu tient un défaut constaté dans la V19 et pas encore corrigé. sain dit si le bon comportement est là.
//   - Défaut présent : l'essai passe et l'écrit au journal (go test -v).
//   - Défaut corrigé : l'essai échoue, pour que le lot qui corrige remplace cet appel par un contrôle ordinaire.
//   - OQ_DEFAUTS=stricts : le défaut fait échouer l'essai. C'est la preuve « vu échouer avant la correction ».
func defautConnu(t *testing.T, constat string, sain bool, format string, args ...any) {
	t.Helper()
	strict := os.Getenv("OQ_DEFAUTS") == "stricts"
	switch {
	case sain && !strict:
		t.Errorf("%s semble corrigé : remplacer defautConnu par un contrôle ordinaire. "+format, append([]any{constat}, args...)...)
	case !sain && strict:
		t.Errorf("%s : "+format, append([]any{constat}, args...)...)
	case !sain:
		t.Logf("DÉFAUT CONNU %s : "+format, append([]any{constat}, args...)...)
	}
}
