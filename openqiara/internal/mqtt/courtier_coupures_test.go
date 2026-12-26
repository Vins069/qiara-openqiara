package mqtt

// Le vrai client MQTT de la caméra face à un courtier qui s'arrête, se tait ou revient (courtier_test.go).

import (
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/caligone/openqiara/internal/camera"
)

const bref = time.Second // une publication ou un refus « immédiat », machine chargée comprise

func detecteur() camera.Sensor {
	ouvert := true
	return camera.Sensor{ID: 1, Type: "DWS", Open: &ouvert}
}

// Le courtier d'essai lui-même, et ce qui marche déjà : publication, ordre reçu, valeur retenue, retour.
func TestCourtierNormalPuisRetour(t *testing.T) {
	t.Parallel()
	b, p, ctx := branche(t)
	ordres := make(chan string, 10)
	p.SetupAlarmCommandHandler(1, func(c string) { ordres <- c }, p.log)
	attend(t, "abonnement aux ordres", 5*time.Second, func() bool { return b.abonne("openqiara/alarm/set") })

	t0 := time.Now()
	if err := p.PublishAlarmState(ctx, 1, "armed_away"); err != nil || time.Since(t0) > bref {
		t.Fatalf("publication normale : %v en %v", err, time.Since(t0))
	}
	if m := b.sur("openqiara/alarm/state"); len(m) != 1 || m[0].valeur != "armed_away" || !m[0].retenu {
		t.Fatalf("reçu par le courtier : %+v", m)
	}
	if err := p.PublishCommand(ctx, "alarmo/command", []byte("ARM_AWAY")); err != nil {
		t.Fatal(err)
	}
	if m := b.sur("alarmo/command"); len(m) != 1 || m[0].retenu {
		t.Fatalf("un ordre part une fois, non retenu : %+v", m)
	}
	b.pousse("openqiara/alarm/set", "DISARM", 0, false)
	recoit(t, ordres, "DISARM")

	coupe(t, b, p)
	retour(t, b, p)
	attend(t, "réabonnement", 10*time.Second, func() bool { return b.abonne("openqiara/alarm/set") })
	b.pousse("openqiara/alarm/set", "ARM_AWAY", 0, false)
	recoit(t, ordres, "ARM_AWAY")
}

func recoit(t *testing.T, c <-chan string, attendu string) {
	t.Helper()
	select {
	case v := <-c:
		if v != attendu {
			t.Fatalf("ordre reçu %q, attendu %q", v, attendu)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("ordre %q jamais reçu", attendu)
	}
}

// Un ordre retenu par le courtier est rendu à chaque abonnement : il ne doit rien commander.
func TestCourtierOrdreRetenuIgnore(t *testing.T) {
	t.Parallel()
	b, p, _ := branche(t)
	b.pousse("openqiara/alarm/set", "DISARM", 1, true)
	ordres := make(chan string, 10)
	p.SetupAlarmCommandHandler(1, func(c string) { ordres <- c }, p.log)
	attend(t, "abonnement", 5*time.Second, func() bool { return b.abonne("openqiara/alarm/set") })
	b.pousse("openqiara/alarm/set", "ARM_NIGHT", 0, false) // arrive après la valeur retenue
	recoit(t, ordres, "ARM_NIGHT")
}

// G-01 : courtier arrêté, une publication ne doit pas retenir son appelant (la sirène attend derrière).
func TestCourtierArretePublicationImmediate(t *testing.T) {
	t.Parallel()
	b, p, ctx := branche(t)
	coupe(t, b, p)
	t0 := time.Now()
	err := p.PublishState(ctx, detecteur())
	d := time.Since(t0)
	if err == nil {
		t.Fatal("publication sans courtier rendue comme réussie")
	}
	if d > bref {
		t.Errorf("courtier arrêté, PublishState rend la main après %v (%v)", d.Round(10*time.Millisecond), err)
	}
}

// Liaison ouverte mais muette (Wi-Fi brouillé, box figée) : une erreur, dans un délai borné. La V20 garde
// cette attente ; c'est l'ordre « sirène d'abord » qui la rend sans effet (essais/banc-demon).
func TestCourtierMuetDelaiBorne(t *testing.T) {
	t.Parallel()
	b, p, ctx := branche(t)
	b.rendMuet(true)
	t0 := time.Now()
	err := p.PublishState(ctx, detecteur())
	if d := time.Since(t0); err == nil || d > publishTimeout+bref {
		t.Fatalf("courtier muet : %v après %v", err, d)
	}
}

// G-02 : un ordre d'alarme déclaré en échec pendant la coupure ne doit pas partir au retour du courtier.
func TestCourtierOrdreEnEchecJamaisRejoue(t *testing.T) {
	t.Parallel()
	b, p, ctx := branche(t)
	coupe(t, b, p)
	if err := p.PublishCommand(ctx, "alarmo/command", []byte("DISARM")); err == nil {
		t.Fatal("ordre donné sans courtier rendu comme transmis")
	}
	retour(t, b, p)
	time.Sleep(2 * time.Second) // le rejeu de paho suit la connexion
	if m := b.sur("alarmo/command"); len(m) != 0 {
		t.Errorf("ordre en échec reçu %d fois au retour", len(m))
	}
}

// G-02, liaison muette puis perdue : même exigence, l'ordre a pu être écrit sur la liaison morte.
func TestCourtierMuetOrdreJamaisRejoue(t *testing.T) {
	t.Parallel()
	b, p, ctx := branche(t)
	b.rendMuet(true)
	if err := p.PublishCommand(ctx, "alarmo/command", []byte("DISARM")); err == nil {
		t.Fatal("ordre sans accusé de réception rendu comme transmis")
	}
	coupe(t, b, p)
	b.rendMuet(false)
	retour(t, b, p)
	time.Sleep(2 * time.Second)
	if m := b.sur("alarmo/command"); len(m) != 0 {
		t.Errorf("ordre en échec sur liaison muette reçu %d fois au retour", len(m))
	}
}

// G-13 : après une coupure, le courtier doit garder la dernière valeur émise.
func TestCourtierDerniereValeurApresCoupure(t *testing.T) {
	t.Parallel()
	const n = 60 // assez pour que l'ordre d'émission ne sorte jamais par hasard du rejeu de paho
	b, p, ctx := branche(t)
	coupe(t, b, p)
	for i := 0; i < n; i++ {
		fini := make(chan struct{})
		go func() {
			defer close(fini)
			_ = p.publish(ctx, "openqiara/alarm/state", []byte(strconv.Itoa(i)), retained)
		}()
		select { // la V19 attend 5 s : on n'attend que la mise en réserve
		case <-fini:
		case <-time.After(5 * time.Millisecond):
		}
	}
	retour(t, b, p)
	time.Sleep(2 * time.Second)
	m := b.sur("openqiara/alarm/state")
	ordre, vu := true, -1
	for _, x := range m {
		v, _ := strconv.Atoi(x.valeur)
		ordre = ordre && v > vu
		vu = v
	}
	if !ordre || vu != n-1 {
		t.Errorf("%d valeurs émises, %d reçues, ordre gardé=%v, le courtier garde « %d » au lieu de « %d »", n, len(m), ordre, vu, n-1)
	}
}

// C14 : caméra absente, courtier en marche. Un ordre donné pendant l'absence n'est jamais exécuté au retour, trop
// tard ; en V19, le courtier gardait ceux envoyés en QoS 1 (session gardée).
func TestCourtierOrdreGardePendantAbsence(t *testing.T) {
	for _, qos := range []byte{0, 1} {
		t.Run("qos"+strconv.Itoa(int(qos)), func(t *testing.T) {
			t.Parallel()
			b, p, _ := branche(t)
			ordres := make(chan string, 10)
			p.SetupAlarmCommandHandler(1, func(c string) { ordres <- c }, p.log)
			attend(t, "abonnement", 5*time.Second, func() bool { return b.abonne("openqiara/alarm/set") })
			b.ecarter(true)
			attend(t, "coupure vue", 5*time.Second, func() bool { return !p.LinkUp() })
			b.pousse("openqiara/alarm/set", "DISARM", qos, false)
			b.ecarter(false)
			attend(t, "retour", 40*time.Second, p.LinkUp)
			time.Sleep(2 * time.Second)
			if len(ordres) != 0 {
				t.Fatalf("ordre QoS %d donné pendant l'absence, exécuté %d fois au retour", qos, len(ordres))
			}
			attend(t, "réabonnement", 5*time.Second, func() bool { return b.abonne("openqiara/alarm/set") })
			b.pousse("openqiara/alarm/set", "ARM_AWAY", qos, false)
			recoit(t, ordres, "ARM_AWAY")
		})
	}
}

// G-05 : un ordre de cache qui dure (hlcamd absent ou figé) ne doit pas retarder un ordre d'alarme.
func TestCourtierOrdreLentNeRetardePasLAlarme(t *testing.T) {
	t.Parallel()
	const lent = 3 * time.Second
	b, p, _ := branche(t)
	var t0 atomic.Int64
	recu := make(chan time.Duration, 1)
	p.SetupShutterCommandHandler(func(bool) { time.Sleep(lent) }, p.log)
	p.SetupAlarmCommandHandler(1, func(string) { recu <- time.Since(time.UnixMilli(t0.Load())) }, p.log)
	attend(t, "abonnements", 5*time.Second, func() bool {
		return b.abonne("openqiara/shutter/set") && b.abonne("openqiara/alarm/set")
	})
	b.pousse("openqiara/shutter/set", "close", 0, false)
	t0.Store(time.Now().UnixMilli())
	b.pousse("openqiara/alarm/set", "DISARM", 0, false)
	select {
	case d := <-recu:
		defautConnu(t, "G-05", d < bref, "DISARM traité %v après son envoi, derrière un ordre de cache de %v", d.Round(10*time.Millisecond), lent)
	case <-time.After(20 * time.Second):
		t.Fatal("DISARM jamais traité")
	}
}
