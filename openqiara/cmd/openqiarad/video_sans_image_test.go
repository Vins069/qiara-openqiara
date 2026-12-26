package main

// V20, lot 3, D-002 et P-02 : « Vidéo sans image » ne dit jamais une panne qui n'existe pas, et la dit quand elle existe.

import (
	"testing"
	"time"

	"github.com/caligone/openqiara/internal/camera"
)

// joue fait passer d secondes, par pas de 2 s ; regarde et image sont lues à chaque pas (t : secondes depuis le début).
type spectateur struct {
	w        noPictureWatch
	t        time.Time
	since    time.Time
	images   uint64
	changes  int
	cacheFer bool
}

func nouveau() *spectateur {
	s := &spectateur{t: time.Now()}
	s.w.last = s.t
	return s
}

func (s *spectateur) joue(duree time.Duration, regarde, image bool) string {
	if !regarde {
		s.since = time.Time{}
	} else if s.since.IsZero() {
		s.since = s.t
	}
	for fin := s.t.Add(duree); s.t.Before(fin); {
		s.t = s.t.Add(noPictureEvery)
		if image && regarde {
			s.images += 60
		}
		if s.w.step(s.t, s.since, s.images, !s.cacheFer) {
			s.changes++
		}
	}
	return s.w.state
}

func TestVideoFigeeAvecEtSansLecteur(t *testing.T) {
	s := nouveau()
	if got := s.joue(time.Hour, false, false); got != "" || s.changes != 0 {
		t.Errorf("personne ne regarde : %q, inconnu attendu", got)
	}
	if got := s.joue(30*time.Second, true, true); got != "OFF" {
		t.Errorf("un lecteur voit des images : %q", got)
	}
	if got := s.joue(100*time.Second, true, false); got != "OFF" {
		t.Errorf("figée depuis 100 s : %q, trop tôt", got)
	}
	if got := s.joue(30*time.Second, true, false); got != "ON" {
		t.Errorf("figée depuis plus de 2 minutes : %q", got)
	}
	if got := s.joue(4*time.Second, true, true); got != "OFF" {
		t.Errorf("image revenue : %q", got)
	}
	if s.joue(2*time.Minute, false, false); s.w.state != "" {
		t.Errorf("lecteur parti : %q, inconnu attendu", s.w.state)
	}
	if s.changes != 4 {
		t.Errorf("%d changements d'état, 4 attendus", s.changes)
	}
}

func TestLecteursBrefsNeFontPasDePanne(t *testing.T) {
	s := nouveau()
	for range 500 { // une vignette toutes les 30 s, partie avant la première image
		s.joue(2*time.Second, true, false)
		s.joue(28*time.Second, false, false)
	}
	if s.changes != 0 {
		t.Errorf("lecteurs partis aussitôt : %q, %d changements", s.w.state, s.changes)
	}
}

func TestLecteurQuiReessaieEstUneAttente(t *testing.T) {
	s := nouveau()
	var au time.Duration
	for ; s.w.state != "ON" && au < 10*time.Minute; au += 25 * time.Second { // Frigate : 20 s d'essai, 5 s de pause
		s.joue(20*time.Second, true, false)
		s.joue(5*time.Second, false, false)
	}
	if s.w.state != "ON" || au > 3*time.Minute {
		t.Errorf("lecteur qui réessaie sans image : %q après %v", s.w.state, au)
	}
}

func TestCacheFermePasDePanne(t *testing.T) {
	s := nouveau()
	s.cacheFer = true
	if got := s.joue(time.Hour, true, false); got != "" {
		t.Errorf("cache fermé : %q, inconnu attendu", got)
	}
	s.cacheFer = false
	if got := s.joue(time.Minute, true, false); got != "" {
		t.Errorf("cache rouvert depuis 1 minute : %q, l'attente repart de zéro", got)
	}
}

func TestReleveVideoSansImage(t *testing.T) {
	var w noPictureWatch
	d := w.diag(camera.KeeperReport{})
	if v, la := d["video_no_picture"]; !la || v != nil {
		t.Errorf("inconnu : %v (présent : %v), une valeur nulle est attendue pour que l'entité existe", v, la)
	}
	d = w.diag(camera.KeeperReport{Restarts: 1, Reason: "motif", NoPicture: true})
	if d["video_no_picture"] != "ON" || d["video_restarts"] != 1 || d["video_last_reason"] != "motif" {
		t.Errorf("arrêtée par le gardien : %v", d)
	}
	w.state = "ON"
	if d = w.diag(camera.KeeperReport{Restarts: 2, Reason: "vieux"}); d["video_no_picture"] != "ON" || d["video_last_reason"] != noPictureReason {
		t.Errorf("lecteur sans image : %v", d)
	}
}
