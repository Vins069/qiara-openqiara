package mqtt

// R1-12 : ce que Home Assistant n'a pas encore appris survit à une relance pendant la coupure (joué avec le vrai
// programme dans essais/banc-demon, cas relance-pendant-la-coupure).

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/caligone/openqiara/internal/camera"
)

func present(chemin string) bool { _, err := os.Lstat(chemin); return err == nil }

// horsLigne : une caméra sans liaison, qui garde ses avis dans ce fichier.
func horsLigne(t *testing.T, chemin string) *HAPublisher {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	p := NewHAPublisher(slog.New(slog.DiscardHandler))
	p.KeepMissed(ctx, chemin)
	return p
}

func porteDit(p *HAPublisher, ouvert bool) {
	_ = p.PublishSensorEvent(context.Background(), camera.Sensor{ID: 1, Type: "DWS", Label: "Porte", Open: &ouvert}, time.Now(), false)
}

// Deux relances pendant la coupure, dont la première avant que l'horloge soit réglée. Au retour : tout, daté quand on
// le peut, une seule fois, et le fichier disparaît.
func TestAvisGardesPendantUneRelance(t *testing.T) {
	t.Parallel()
	chemin := filepath.Join(t.TempDir(), "avis.json")
	p := horsLigne(t, chemin)
	// Une horloge jamais réglée : l'heure manque dans le fichier (dated).
	p.addMissed(missedChange{1, "Porte", "ouverture", time.Time{}})
	p.keepMissedSoon()
	attend(t, "premier changement écrit", 3*time.Second, func() bool { return present(chemin) })

	p = horsLigne(t, chemin)
	debut := time.Now()
	porteDit(p, false) // un changement : la porte était ouverte avant la relance
	porteDit(p, false)
	p.OrderLost("ARM_AWAY", "not_sent", debut)
	p.OrderLost("DISARM", "not_sent", debut)
	_ = p.Close() // l'arrêt écrit ce qui attend

	b := nouveauCourtier(t)
	p = horsLigne(t, chemin)
	t.Cleanup(func() { p.client.Disconnect(0) })
	if err := p.Connect(context.Background(), Config{Broker: "tcp://" + b.addr}, nil); err != nil {
		t.Fatal(err)
	}
	attend(t, "avis reçus", 5*time.Second, func() bool {
		return len(b.sur("openqiara/sensor/missed")) == 1 && len(b.sur("openqiara/alarm/lost_order")) == 1
	})
	heure := debut.UTC().Format(time.RFC3339)
	v := b.sur("openqiara/sensor/missed")[0].valeur
	if attendu := `{"changes":[{"sensor":"Porte","change":"ouverture"},{"sensor":"Porte","change":"fermeture","at":"` + heure + `","ago_s":`; !strings.HasPrefix(v, attendu) {
		t.Errorf("changements : %s\nattendu : %s…", v, attendu)
	}
	if v, attendu := b.sur("openqiara/alarm/lost_order")[0].valeur, `{"at":"`+heure+`","count":2,"order":"DISARM","reason":"not_sent"}`; v != attendu {
		t.Errorf("ordre : %s, attendu %s", v, attendu)
	}
	attend(t, "fichier effacé", 2*missedFileEvery, func() bool { return !present(chemin) })
}

// Un fichier abîmé, un lien ou un tube n'arrêtent pas le démarrage, et n'empêchent pas la suite.
func TestAvisFichierAbime(t *testing.T) {
	t.Parallel()
	for nom, poser := range map[string]func(string) error{
		"coupé": func(c string) error {
			return os.WriteFile(c, []byte(`{"order":{"order":"DISARM"},"changes":[{`), 0o600)
		},
		"énorme": func(c string) error { return os.WriteFile(c, make([]byte, missedFileMax+1), 0o600) },
		"lien":   func(c string) error { return os.Symlink("/etc/passwd", c) },
		"tube":   func(c string) error { return syscall.Mkfifo(c, 0o600) },
	} {
		t.Run(nom, func(t *testing.T) {
			t.Parallel()
			chemin := filepath.Join(t.TempDir(), "avis.json")
			if err := poser(chemin); err != nil {
				t.Fatal(err)
			}
			t0 := time.Now()
			p := horsLigne(t, chemin)
			if d := time.Since(t0); d > bref || p.lost != nil || len(p.missed.list) != 0 {
				t.Errorf("démarrage en %v, repris : %+v %+v", d, p.lost, p.missed.list)
			}
			attend(t, "fichier écarté", 3*time.Second, func() bool { return !present(chemin) })
			porteDit(p, true)
			p.keepMissedNow()
			if s, err := readMissed(chemin); err != nil || len(s.Changes) != 1 {
				t.Errorf("changement suivant : %+v (%v)", s, err)
			}
		})
	}
}

// Une carte qui bloque ne retient ni le fil de l'alarme (OrderLost), ni l'arrêt, ni l'avis lui-même.
func TestAvisCarteBloquee(t *testing.T) {
	t.Parallel()
	chemin := filepath.Join(t.TempDir(), "avis.json")
	if err := syscall.Mkfifo(chemin+".tmp", 0o600); err != nil { // ouvrir un tube sans lecteur attend
		t.Fatal(err)
	}
	b, p, ctx := branche(t)
	coupe(t, b, p)
	p.KeepMissed(ctx, chemin)
	t0 := time.Now()
	porteDit(p, true)
	time.Sleep(100 * time.Millisecond) // l'écriture est bloquée
	for range 5 {
		p.OrderLost("DISARM", "not_sent", time.Now())
	}
	if d := time.Since(t0); d > bref {
		t.Errorf("carte bloquée : l'alarme a attendu %v", d)
	}
	retour(t, b, p)
	attend(t, "avis reçus", 5*time.Second, func() bool {
		return len(b.sur("openqiara/sensor/missed")) == 1 && len(b.sur("openqiara/alarm/lost_order")) == 1
	})
	t0 = time.Now()
	_ = p.Close()
	if d := time.Since(t0); d > missedFileStop+bref {
		t.Errorf("carte bloquée : arrêt en %v", d)
	}
	f, err := os.Open(chemin + ".tmp") // libère l'écriture
	if err == nil {
		_ = f.Close()
	}
}

// L'heure, selon ce que la caméra sait : horloge réglée ou non, changement de cette marche ou d'une précédente.
func TestHeureDUnChangement(t *testing.T) {
	t.Parallel()
	regle := time.Date(2026, 12, 25, 18, 12, 0, 0, time.UTC)
	for _, c := range []struct {
		nom     string
		at, now time.Time
		date    string
		ago     int // -1 : inconnu
	}{
		{"horloge réglée", regle.Add(-10 * time.Minute), regle, "2026-12-25T18:02:00Z", 600},
		{"horloge non réglée", time.Unix(100, 0), time.Unix(190, 0), "", 90},
		{"d'avant la relance, horloge pas encore réglée depuis", regle, time.Unix(30, 0), "2026-12-25T18:12:00Z", -1},
		{"d'avant la relance, heure jamais connue", time.Time{}, regle, "", -1},
	} {
		date, ago := dated(c.at, c.now)
		if date != c.date || (ago == nil) != (c.ago < 0) || ago != nil && *ago != c.ago {
			t.Errorf("%s : %q %v", c.nom, date, ago)
		}
	}
	// L'horloge passe de 1970 à l'heure pendant la coupure : le temps écoulé, lui, n'a pas sauté.
	at := time.Now().Add(-time.Minute)
	if date, _ := dated(at, time.Now()); date != at.UTC().Format(time.RFC3339) {
		t.Errorf("temps écoulé : %s", date)
	}
}

// Un ordre perdu sans heure connue le dit, au lieu de 1970.
func TestOrdrePerduSansHeure(t *testing.T) {
	p, c := newRecordingPublisher()
	p.prefix = "openqiara"
	p.lost = &lostOrder{order: "DISARM", reason: "not_sent", count: 1}
	p.publishLostOrder()
	var v map[string]any
	if len(c.published) != 1 || json.Unmarshal([]byte(c.published[0].payload), &v) != nil || v["at"] != nil || v["order"] != "DISARM" {
		t.Errorf("publié : %+v", c.published)
	}
}
