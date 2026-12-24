package web

// Revue V19 (lot A), constat E3-03 : un changement des réglages de la mise à
// jour signée (coupure, autre dépôt) laisse une ligne au journal, avec
// l'adresse d'où il vient et ce qui a changé. Avant, rien ne le disait.

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

func TestChangementDeLaMiseAJourSigneeAuJournal(t *testing.T) {
	s, store, h := signedServer(t, true, true, true)
	var journal bytes.Buffer
	s.log = slog.New(slog.NewTextHandler(&journal, nil))
	if rec := call(h, http.MethodPut, `{"enabled":false,"repo":"quelquun/autre-depot"}`); rec.Code != http.StatusOK {
		t.Fatalf("code %d : %s", rec.Code, rec.Body.String())
	}
	if store.Get().SignedUpdate.IsEnabled() {
		t.Fatal("non coupée")
	}
	j := journal.String()
	for _, mot := range []string{"level=WARN", "192.0.2.1", "enabled=false", "quelquun/autre-depot"} {
		if !strings.Contains(j, mot) {
			t.Errorf("journal sans %q : %s", mot, j)
		}
	}
	// une demande refusée ou sans effet ne dit rien de tel
	journal.Reset()
	if rec := call(h, http.MethodPut, `{"repo":"pas un dépôt"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("code %d", rec.Code)
	}
	if strings.Contains(journal.String(), "level=WARN") {
		t.Errorf("demande refusée dite comme un changement : %s", journal.String())
	}
	// réactivée : dit aussi
	if rec := call(h, http.MethodPut, `{"enabled":true}`); rec.Code != http.StatusOK || !strings.Contains(journal.String(), "enabled=true") {
		t.Errorf("réactivation : code %d, journal %s", rec.Code, journal.String())
	}
}
