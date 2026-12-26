package alarm

import (
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// G-01 : l'annonce d'un nouvel état (onChange : page, Home Assistant) peut attendre ; l'ordre à la sirène
// part donc avant elle, quel que soit le chemin.
func TestSireneAvantAnnonce(t *testing.T) {
	siren := &fakeSiren{}
	var ordres []string // ordres déjà donnés à la sirène quand chaque état est annoncé
	e := New(filepath.Join(t.TempDir(), "alarm.json"), siren,
		func(id int) SensorConfig { return SensorConfig{Instant: id == 1, NightAllowed: id == 3} },
		func(s Snapshot) {
			dernier := ""
			if n := len(siren.calls); n > 0 {
				dernier = siren.calls[n-1]
			}
			ordres = append(ordres, string(s.State)+"/"+dernier)
		}, nil)
	t.Cleanup(e.Close)
	for _, c := range []struct {
		nom     string
		fait    func()
		attendu []string
	}{
		{"armer pour la nuit", func() { e.HandleCommand("arm_night", SourceRemote) }, []string{"armed_night/arm night"}},
		{"passer à absent", func() { e.HandleCommand("arm_away", SourceRemote) }, []string{"armed_away/arm"}},
		{"détecteur retardé", func() { e.HandleSensorEvent(2, "DWS", true) }, []string{"pending/entry delay"}},
		{"détecteur instantané", func() { e.HandleSensorEvent(1, "PIR", true) }, []string{"triggered/alert"}},
		{"désarmer", func() { e.HandleCommand("disarm", SourceLocal) }, []string{"disarmed/disarm"}},
	} {
		ordres = nil
		if c.fait(); !slices.Equal(ordres, c.attendu) {
			t.Errorf("%s : à l'annonce, état/dernier ordre = %q, attendu %q", c.nom, ordres, c.attendu)
		}
	}
}

// Fin du délai d'entrée sans rapport de la sirène : même ordre.
func TestSireneAvantAnnonceFinDeDelai(t *testing.T) {
	siren := &fakeSiren{}
	vu := make(chan bool, 1)
	e := New(filepath.Join(t.TempDir(), "alarm.json"), siren, nil, func(s Snapshot) {
		if s.State == StateTriggered {
			vu <- slices.Contains(siren.calls, "alert")
		}
	}, nil)
	t.Cleanup(e.Close)
	short(t, e)
	e.HandleCommand("arm_away", SourceRemote)
	e.HandleSensorEvent(2, "DWS", true)
	select {
	case avant := <-vu:
		if !avant {
			t.Error("alarme annoncée déclenchée avant l'ordre à la sirène")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("alarme jamais déclenchée")
	}
}
