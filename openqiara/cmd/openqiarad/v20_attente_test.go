package main

// V20, lot 3, P-02 : une mise à jour signée qui attend dit pourquoi à Home Assistant.

import (
	"strings"
	"testing"

	"github.com/caligone/openqiara/internal/sigupdate"
)

func TestRaisonDeLAttente(t *testing.T) {
	place := "place insuffisante (12 Mo libres, 30 Mo nécessaires)"
	for _, c := range []struct {
		nom  string
		st   sigupdate.Status
		want any
	}{
		{"place insuffisante", sigupdate.Status{Keys: 1, Active: true, Result: sigupdate.ResWaiting, Message: place}, place},
		{"dépôt injoignable", sigupdate.Status{Keys: 1, Active: true, Result: sigupdate.ResNetwork, Message: "délai dépassé"}, "délai dépassé"},
		{"à jour", sigupdate.Status{Keys: 1, Active: true, Result: sigupdate.ResUpToDate, Message: "V20 en service"}, ""},
		{"installée", sigupdate.Status{Keys: 1, Active: true, Result: sigupdate.ResInstalled, Message: "ok"}, ""},
		{"coupée pendant l'attente", sigupdate.Status{Keys: 1, Result: sigupdate.ResWaiting, Message: place}, ""},
	} {
		if got := signedDiag(c.st)["su_reason"]; got != c.want {
			t.Errorf("%s : raison %v, attendue %q", c.nom, got, c.want)
		}
	}
	long := signedDiag(sigupdate.Status{Keys: 1, Active: true, Result: sigupdate.ResError, Message: strings.Repeat("é", 5000)})["su_reason"].(string)
	if n := len([]rune(long)); n != 300 {
		t.Errorf("raison de %d caractères, 300 au plus", n)
	}
}
