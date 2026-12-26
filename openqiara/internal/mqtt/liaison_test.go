package mqtt

// Liaison fermée : rien n'attend, et ce qui compte est repris au retour (courtier d'essai : courtier_test.go).

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/caligone/openqiara/internal/camera"
)

func clavier() camera.Sensor { return camera.Sensor{ID: 4, Type: "KPD"} }

// Courtier absent au démarrage : le panneau d'alarme est annoncé quand il arrive, puis à chaque retour, même
// si le courtier a tout oublié entre-temps.
func TestPanneauAnnonceAChaqueConnexion(t *testing.T) {
	t.Parallel()
	const panneau = "homeassistant/alarm_control_panel/openqiara_4/config"
	b := nouveauCourtier(t)
	b.arrete()
	ctx, cancel := context.WithCancel(context.Background())
	p := NewHAPublisher(slog.New(slog.DiscardHandler))
	t.Cleanup(func() { cancel(); p.client.Disconnect(0) })
	p.SetAlarmPanel(clavier().ID, true)
	if err := p.Connect(ctx, Config{Broker: "tcp://" + b.addr}, []camera.Sensor{clavier()}); err != nil {
		t.Fatal(err)
	}
	retour(t, b, p)
	attend(t, "panneau annoncé à la première connexion", 5*time.Second, func() bool { return len(b.sur(panneau)) == 1 })
	coupe(t, b, p)
	retour(t, b, p)
	attend(t, "panneau annoncé au retour", 5*time.Second, func() bool { return len(b.sur(panneau)) == 2 })
	for _, m := range b.sur(panneau) {
		if !m.retenu || !strings.Contains(m.valeur, `"command_topic":"openqiara/alarm/set"`) {
			t.Errorf("annonce du panneau : %+v", m)
		}
	}
}

// Q-01 (D-028) : un sabotage ou une urgence donnés pendant une coupure ne sont jamais rejoués, une automatisation qui
// fait sonner sur « urgence » sonnerait en retard. L'avis daté les dit, avec les portes, une fois.
func TestAvisJamaisRejouesMaisDates(t *testing.T) {
	t.Parallel()
	b, p, ctx := branche(t)
	const sujet, dates = "openqiara/sensor/4/notice", "openqiara/sensor/missed"
	if err := p.PublishNotice(ctx, clavier(), camera.NoticeTamper, time.Now()); err != nil {
		t.Fatal(err)
	}
	if m := b.sur(sujet); len(m) != 1 || m[0].retenu || m[0].valeur != `{"event_type":"tamper"}` || len(b.sur(dates)) != 0 {
		t.Fatalf("liaison en marche : %+v, avis daté %+v", m, b.sur(dates))
	}
	coupe(t, b, p)
	debut := time.Now()
	for _, n := range []string{camera.NoticeTamper, camera.NoticeEmergency, camera.NoticeRebooted} {
		if err := p.PublishNotice(ctx, clavier(), n, time.Now()); err == nil {
			t.Fatal("avis sans courtier rendu comme transmis")
		}
	}
	if d := time.Since(debut); d > bref {
		t.Errorf("trois avis ont retenu l'appelant %v", d)
	}
	time.Sleep(1200 * time.Millisecond)
	retour(t, b, p)
	attend(t, "avis daté", 5*time.Second, func() bool { return len(b.sur(dates)) == 1 })
	coupe(t, b, p)
	retour(t, b, p) // un second retour ne redit rien
	time.Sleep(time.Second)
	if m := b.sur(sujet); len(m) != 1 {
		t.Errorf("rejoués au retour : %+v", m[1:])
	}
	m := b.sur(dates)
	var v struct {
		Changes []struct {
			Sensor, Change string
			At             time.Time
		}
	}
	if err := json.Unmarshal([]byte(m[0].valeur), &v); err != nil || len(m) != 1 || len(v.Changes) != 3 {
		t.Fatalf("avis daté : %+v (%v)", m, err)
	}
	for i, c := range []string{"sabotage", "urgence", "redémarrage"} {
		if v.Changes[i].Change != c || v.Changes[i].Sensor == "" || v.Changes[i].At.Sub(debut).Abs() > 2*time.Second {
			t.Errorf("avis %d : %+v, attendu %s vers %v", i, v.Changes[i], c, debut)
		}
	}
	// Resté trop longtemps dans la file (liaison muette) : daté, pas envoyé.
	if err := p.PublishNotice(ctx, clavier(), camera.NoticeEmergency, time.Now().Add(-time.Minute)); err == nil || len(b.sur(sujet)) != 1 {
		t.Errorf("urgence vieille d'une minute envoyée : %v, %+v", err, b.sur(sujet))
	}
}

// Des sabotages répétés n'effacent pas de l'avis l'ouverture de la même porte.
func TestSabotagesNEffacentPasLOuverture(t *testing.T) {
	var m missedChanges
	m.add(missedChange{1, "Porte", "ouverture", time.Now()})
	for range missedPerSensor + 3 {
		m.add(missedChange{1, "Porte", "sabotage", time.Now()})
	}
	if len(m.list) != missedPerSensor+1 || m.list[0].change != "ouverture" || m.dropped != 3 {
		t.Errorf("gardés : %+v, laissés %d", m.list, m.dropped)
	}
}

// R1-05, D-020 : une porte ouverte puis refermée pendant la coupure n'est pas rejouée au retour, ni gardée pour plus
// tard ; un avis daté le dit. Les changements d'après la coupure n'y sont pas.
func TestPorteOuvertePendantLaCoupure(t *testing.T) {
	t.Parallel()
	b, p, ctx := branche(t)
	dit := func(ouvert bool) {
		_ = p.PublishSensorEvent(ctx, camera.Sensor{ID: 1, Type: "DWS", Label: "Porte", Open: &ouvert}, time.Now(), false)
	}
	dit(true)
	dit(false)
	n := len(b.sur("openqiara/sensor/1/state"))
	coupe(t, b, p)
	debut := time.Now()
	dit(true)
	dit(true) // la pile, par exemple : pas un changement
	dit(false)
	time.Sleep(1200 * time.Millisecond)
	retour(t, b, p)
	attend(t, "avis", 5*time.Second, func() bool { return len(b.sur("openqiara/sensor/missed")) == 1 })
	if m := b.sur("openqiara/sensor/1/state"); len(m) != n {
		t.Errorf("états rejoués au retour : %+v", m[n:])
	}
	dit(true)
	time.Sleep(200 * time.Millisecond)
	m := b.sur("openqiara/sensor/missed")
	var v struct {
		Changes []struct {
			Sensor, Change string
			At             time.Time
		}
	}
	if err := json.Unmarshal([]byte(m[len(m)-1].valeur), &v); err != nil || !m[0].retenu || len(m) != 1 || len(v.Changes) != 2 {
		t.Fatalf("avis : %+v (%v)", m, err)
	}
	for i, attendu := range []string{"ouverture", "fermeture"} {
		if c := v.Changes[i]; c.Sensor != "Porte" || c.Change != attendu || c.At.Sub(debut).Abs() > 1100*time.Millisecond {
			t.Errorf("changement %d : %+v, attendu %s vers %v", i, c, attendu, debut)
		}
	}
}

// Un état resté trop longtemps dans la file, et suivi d'un autre, est dépassé : signalé, pas publié.
func TestEtatDepasseNonPublie(t *testing.T) {
	p, c := newRecordingPublisher()
	p.prefix = "openqiara"
	ouvert, ferme := true, false
	il := time.Now().Add(-publishTimeout - time.Second)
	_ = p.PublishSensorEvent(context.Background(), camera.Sensor{ID: 1, Type: "DWS", Open: &ouvert}, il, true)
	_ = p.PublishSensorEvent(context.Background(), camera.Sensor{ID: 1, Type: "DWS", Open: &ferme}, il, false)
	if len(c.published) != 1 || !strings.Contains(c.published[0].payload, `"open":false`) || len(p.missed.list) != 2 {
		t.Errorf("publié : %+v, signalé : %+v", c.published, p.missed.list)
	}
}

// Borne par détecteur : un couloir passant n'efface pas la porte. Et l'heure, avant et après le réglage de l'horloge.
func TestAvisBorneEtDate(t *testing.T) {
	p, _ := newRecordingPublisher()
	p.addMissed(missedChange{1, "Porte", "ouverture", time.Now()})
	for range 12 {
		p.addMissed(missedChange{2, "Couloir", "mouvement", time.Now()})
	}
	if m := p.missed; len(m.list) != 1+missedPerSensor || m.list[0].name != "Porte" || m.dropped != 12-missedPerSensor {
		t.Errorf("gardé : %+v, laissés de côté %d", m.list, m.dropped)
	}
	t1970 := time.Unix(100, 0)
	m := missedChanges{list: []missedChange{{1, "Porte", "ouverture", t1970}}}
	if s := string(m.report(t1970.Add(90 * time.Second))); s != `{"changes":[{"sensor":"Porte","change":"ouverture","ago_s":90}],"dropped":0}` {
		t.Errorf("horloge non réglée : %s", s)
	}
}

// R1-01 : au retour, la caméra écoute ses ordres avant de tout réannoncer. Les annonces, une par une, prennent
// des secondes sur un Wi-Fi moyen, et la session neuve (C14) ne garde pas l'ordre donné pendant ce temps.
func TestOrdreEcouteDesLeRetour(t *testing.T) {
	t.Parallel()
	b := nouveauCourtier(t)
	ctx, cancel := context.WithCancel(context.Background())
	p := NewHAPublisher(slog.New(slog.DiscardHandler))
	t.Cleanup(func() { cancel(); p.client.Disconnect(0) })
	var capteurs []camera.Sensor
	for i, genre := range []string{"DWS", "PIR", "SRN", "KPD", "DWS", "PIR"} {
		capteurs = append(capteurs, camera.Sensor{ID: i + 1, Type: genre})
	}
	if err := p.Connect(ctx, Config{Broker: "tcp://" + b.addr}, capteurs); err != nil {
		t.Fatal(err)
	}
	ordres := make(chan string, 10)
	p.SetupAlarmCommandHandler(4, func(c string) { ordres <- c }, p.log)
	attend(t, "abonnement", 10*time.Second, func() bool { return b.abonne("openqiara/alarm/set") })
	b.mu.Lock()
	b.lent = 20 * time.Millisecond
	b.mu.Unlock()
	coupe(t, b, p)
	retour(t, b, p)
	time.Sleep(200 * time.Millisecond)
	b.pousse("openqiara/alarm/set", "DISARM", 0, false)
	recoit(t, ordres, "DISARM")
}

// R1-03 : une publication attend sa réponse pendant que la liaison tombe et revient, et que resend la reprend.
// L'accès concurrent ne se voit qu'avec -race.
func TestPublicationEnAttentePendantLeRetour(t *testing.T) {
	t.Parallel()
	b, p, ctx := branche(t)
	b.rendMuet(true)
	fait := make(chan error, 1)
	go func() { fait <- p.PublishAlarmState(ctx, 1, "armed_away") }()
	time.Sleep(300 * time.Millisecond)
	b.arrete()
	b.rendMuet(false)
	retour(t, b, p)
	<-fait
	attend(t, "état repris au retour", 5*time.Second, func() bool { return len(b.sur("openqiara/alarm/state")) > 0 })
}
