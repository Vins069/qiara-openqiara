package mqtt

// V20, lot 3, Q-05 (D-036) : le dernier état de chaque détecteur survit à une relance pendant la coupure. Joué avec le
// vrai programme dans essais/banc-demon, cas dernier-etat.

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/caligone/openqiara/internal/camera"
)

func TestDernierEtatGarde(t *testing.T) {
	t.Parallel()
	chemin := filepath.Join(t.TempDir(), "avis.json")
	p := horsLigne(t, chemin)
	dit := func(s camera.Sensor) { _ = p.PublishSensorEvent(context.Background(), s, time.Now(), false) }
	porte := func(id int, ouvert, joignable bool) camera.Sensor {
		return camera.Sensor{ID: id, Type: "DWS", Open: &ouvert, Reachable: joignable}
	}
	pir := func(id int, m bool) camera.Sensor {
		return camera.Sensor{ID: id, Type: "PIR", Motion: &m, Reachable: true}
	}
	dit(porte(1, true, true))
	dit(porte(2, false, true))
	dit(porte(3, true, true))
	dit(porte(3, true, false)) // perdu depuis : on ne sait plus
	dit(pir(4, true))          // un mouvement est passé
	dit(pir(5, true))
	dit(pir(5, false))
	dit(porte(6, true, true)) // retiré, son numéro donné à un détecteur de mouvement
	dit(porte(7, true, true)) // retiré
	_ = p.Close()

	b := nouveauCourtier(t)
	p = horsLigne(t, chemin)
	inconnus := []camera.Sensor{{ID: 1, Type: "DWS"}, {ID: 2, Type: "DWS"}, {ID: 3, Type: "DWS"}, {ID: 4, Type: "PIR"}, {ID: 5, Type: "PIR"}, {ID: 6, Type: "PIR"}, {ID: 8, Type: "DWS"}}
	if err := p.Connect(context.Background(), Config{Broker: "tcp://" + b.addr}, inconnus); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.client.Disconnect(0) })
	attend(t, "liaison", 5*time.Second, p.LinkUp)
	for i, attendu := range []string{"true", "false", "", "", "false", "", ""} {
		s := inconnus[i]
		lu := ""
		if r, _ := p.withLast(s); r.StateKnown() {
			v := r.Open
			if s.Type == "PIR" {
				v = r.Motion
			}
			lu = map[bool]string{true: "true", false: "false"}[*v]
		}
		if lu != attendu || p.HasLast(s) != (attendu != "") {
			t.Errorf("détecteur %d : %q, attendu %q", s.ID, lu, attendu)
		}
	}
	if p.HasLast(camera.Sensor{ID: 7, Type: "DWS"}) {
		t.Error("détecteur retiré encore connu")
	}
	// Le 2 a parlé avant la publication de son ancien état : c'est ce qu'il a dit qui part.
	dit(porte(2, true, true))
	for _, s := range inconnus[:5] {
		if p.HasLast(s) {
			dit(s)
		}
	}
	for sujet, attendu := range map[string]string{"1": `"open":true`, "2": `"open":true`} {
		r := b.sur("openqiara/sensor/" + sujet + "/state")
		if len(r) == 0 || r[len(r)-1].valeur[1:len(attendu)+1] != attendu {
			t.Errorf("détecteur %s : %v", sujet, r)
		}
	}
	attend(t, "fichier effacé", 2*missedFileEvery, func() bool { return !present(chemin) })
}

// R3-01 : un fichier resté sur la carte. Au-delà de 26 h sans avoir entendu le détecteur, son état ne vaut plus rien :
// ni publié, ni gardé. Plus récent, ou d'âge inconnu : publié (Q-05).
func TestDernierEtatTropVieux(t *testing.T) {
	t.Parallel()
	chemin := filepath.Join(t.TempDir(), "avis.json")
	il := func(d time.Duration) string { return time.Now().Add(-d).UTC().Format(time.RFC3339) }
	etats := `{"states":[{"id":1,"on":true,"at":"` + il(27*time.Hour) + `"},{"id":2,"on":true,"at":"` + il(time.Hour) + `"},{"id":3,"on":true}]}`
	if err := os.WriteFile(chemin, []byte(etats), 0o600); err != nil {
		t.Fatal(err)
	}
	b := nouveauCourtier(t)
	p := horsLigne(t, chemin)
	portes := []camera.Sensor{{ID: 1, Type: "DWS"}, {ID: 2, Type: "DWS"}, {ID: 3, Type: "DWS"}}
	if err := p.Connect(context.Background(), Config{Broker: "tcp://" + b.addr}, portes); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.client.Disconnect(0) })
	attend(t, "liaison", 5*time.Second, p.LinkUp)
	for _, s := range portes {
		if p.HasLast(s) != (s.ID != 1) {
			t.Errorf("détecteur %d : état gardé %v", s.ID, p.HasLast(s))
		}
		if p.HasLast(s) {
			_ = p.PublishSensorEvent(context.Background(), s, time.Now(), false)
		}
	}
	for id, attendu := range map[string]int{"1": 0, "2": 1, "3": 1} {
		if r := b.sur("openqiara/sensor/" + id + "/state"); len(r) != attendu {
			t.Errorf("détecteur %s : %v, %d publication(s) attendue(s)", id, r, attendu)
		}
	}
	p.keepMissedNow()
	if present(chemin) {
		t.Error("fichier encore là : l'état trop vieux est encore attendu")
	}
}

// R3-01 : l'âge se compte depuis la dernière fois où le détecteur a été entendu, pas depuis son dernier changement. Une
// porte laissée ouverte ne dit rien pendant des jours, sauf ses battements (toutes les 12 h environ).
func TestDernierEtatEntenduDepuis(t *testing.T) {
	t.Parallel()
	porte := camera.Sensor{ID: 1, Type: "DWS"}
	maintenant := time.Now().Truncate(time.Second)
	for nom, c := range map[string]struct {
		dit, entendu, horloge time.Time // zéro : heure absente du fichier, pas entendu depuis la relance
		garde                 bool
		heure                 time.Time
	}{
		"battement depuis":           {maintenant.Add(-20 * time.Hour), maintenant.Add(-8 * time.Hour), maintenant, true, maintenant.Add(-8 * time.Hour)},
		"battement tout récent":      {maintenant.Add(-20 * time.Minute), maintenant, maintenant, true, maintenant.Add(-20 * time.Minute)},
		"entendu après des semaines": {maintenant.Add(-500 * time.Hour), maintenant, maintenant, false, time.Time{}},
		"silencieux depuis 27 h":     {maintenant.Add(-27 * time.Hour), time.Time{}, maintenant, false, time.Time{}},
		"silencieux depuis 25 h":     {maintenant.Add(-25 * time.Hour), time.Time{}, maintenant, true, maintenant.Add(-25 * time.Hour)},
		"heure du fichier absente":   {time.Time{}, time.Time{}, maintenant, true, time.Time{}},
		"horloge pas réglée":         {maintenant.Add(-500 * time.Hour), time.Unix(600, 0), time.Unix(660, 0), true, maintenant.Add(-500 * time.Hour)},
	} {
		p := NewHAPublisher(slog.New(slog.DiscardHandler))
		p.SetSensors(func() []camera.Sensor {
			s := porte
			if !c.entendu.IsZero() {
				s.LastSeen = c.entendu.Unix()
			}
			return []camera.Sensor{s}
		})
		dit := stateSaved{SensorID: 1, On: true}
		if !c.dit.IsZero() {
			dit.At = c.dit.UTC().Format(time.RFC3339)
		}
		p.takeBack(missedSaved{States: []stateSaved{dit}})
		// À la publication, sans attendre le passage de la tâche du fichier (toutes les 30 s).
		if vieux := !c.dit.IsZero() && maintenant.Sub(c.dit) > 26*time.Hour; p.HasLast(porte) == vieux {
			t.Errorf("%s : à publier %v", nom, !vieux)
		}
		p.ageLast(c.horloge)
		_, s := p.toKeep(c.horloge)
		if len(s.States) == 1 != c.garde {
			t.Errorf("%s : gardé %v, attendu %v", nom, s.States, c.garde)
			continue
		}
		attendu := ""
		if !c.heure.IsZero() {
			attendu = c.heure.UTC().Format(time.RFC3339)
		}
		if c.garde && s.States[0].At != attendu {
			t.Errorf("%s : heure %q, attendu %q", nom, s.States[0].At, attendu)
		}
		if !c.garde && len(p.missed.unsaid) != 0 {
			t.Errorf("%s : oublié, mais le fichier l'attend encore", nom)
		}
	}
}

// Redire l'état connu à chaque reconnexion ne le rajeunit pas.
func TestDernierEtatRedit(t *testing.T) {
	t.Parallel()
	ouvert, entendu := true, time.Now().Add(-10*time.Hour).Truncate(time.Second)
	p := NewHAPublisher(slog.New(slog.DiscardHandler))
	_ = p.PublishSensorEvent(context.Background(), camera.Sensor{ID: 1, Type: "DWS", Open: &ouvert, Reachable: true, LastSeen: entendu.Unix()}, time.Now(), false)
	if at := p.missed.last[1].at; !at.Equal(entendu) {
		t.Errorf("entendu %v, noté %v", entendu, at)
	}
}
