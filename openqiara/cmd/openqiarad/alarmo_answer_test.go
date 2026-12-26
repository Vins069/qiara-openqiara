package main

import (
	"testing"
	"time"
)

// R1-02 : un ordre qui devait changer l'état d'Alarmo et n'a rien changé est signalé, et lui seul.
func TestOrdreSansReponseDAlarmo(t *testing.T) {
	ancien := alarmoAnswer
	alarmoAnswer = 30 * time.Millisecond
	defer func() { alarmoAnswer = ancien }()
	for _, c := range []struct {
		ordre, etat string
		reponse     bool
		signale     bool
	}{
		{"DISARM", "armed_away", false, true},
		{"DISARM", "armed_away", true, false},
		{"DISARM", "disarmed", false, false},
		{"DISARM", "", false, true}, // état inconnu : dans le doute, prévenir
		{"ARM_AWAY", "disarmed", false, true},
		{"ARM_AWAY", "arming", false, false},
		{"ARM_AWAY", "armed_night", false, true},
		{"ARM_NIGHT", "armed_night", false, false},
		{"ARM_NIGHT", "triggered", false, true},
	} {
		var w alarmoWatch
		perdu := make(chan bool, 1)
		attendre := w.sending(c.ordre, c.etat)
		if c.reponse {
			w.changes.Add(1) // la réponse peut précéder l'accusé du courtier
		}
		attendre(func() { perdu <- true })
		time.Sleep(100 * time.Millisecond)
		if (len(perdu) == 1) != c.signale {
			t.Errorf("%s, Alarmo %q, réponse %v : signalé %v", c.ordre, c.etat, c.reponse, !c.signale)
		}
	}
}
