package web

// Revue V19 (lot B), constat E2-03 : le remplacement automatique de boot.sh se
// règle par la même route que la mise à jour signée (PUT /api/v1/update/signed,
// champ boot_script), donc sous les mêmes protections que les autres réglages.

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/caligone/openqiara/internal/config"
)

func vue(t *testing.T, h http.Handler) signedUpdateView {
	t.Helper()
	rec := call(h, http.MethodGet, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("code %d : %s", rec.Code, rec.Body.String())
	}
	var v signedUpdateView
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// Sans rien régler : la valeur d'origine (config.DefaultBootScriptUpdate), et
// l'état de boot.sh quand le démon le donne.
func TestScriptDeDemarrageValeurDOrigineEtEtat(t *testing.T) {
	s, store, h := signedServer(t, true, true, true)
	v := vue(t, h)
	if v.BootScript != config.DefaultBootScriptUpdate || v.BootScriptState != "" {
		t.Fatalf("vue d'origine : %+v", v)
	}
	if !strings.Contains(call(h, http.MethodGet, "").Body.String(), `"boot_script":`) {
		t.Fatal("champ boot_script absent de la réponse")
	}
	s.SetBootScriptState(func() string { return "disponible" })
	if v := vue(t, h); v.BootScriptState != "disponible" {
		t.Fatalf("état non transmis : %+v", v)
	}
	if store.Get().SignedUpdate.BootScript != nil {
		t.Fatal("une lecture a écrit le réglage")
	}
}

// Le choix est écrit tel quel, activé comme coupé, sans toucher aux autres
// réglages ; il est dit au journal avec l'adresse d'où il vient.
func TestScriptDeDemarrageReglage(t *testing.T) {
	s, store, h := signedServer(t, true, true, true)
	var journal bytes.Buffer
	s.log = slog.New(slog.NewTextHandler(&journal, nil))
	for _, choix := range []bool{true, false, true} {
		journal.Reset()
		body := `{"boot_script":false}`
		if choix {
			body = `{"boot_script":true}`
		}
		rec := call(h, http.MethodPut, body)
		if rec.Code != http.StatusOK {
			t.Fatalf("code %d : %s", rec.Code, rec.Body.String())
		}
		got := store.Get().SignedUpdate
		if got.BootScript == nil || *got.BootScript != choix {
			t.Fatalf("choix %v non écrit : %+v", choix, got.BootScript)
		}
		if got.Enabled != nil || got.Repo != "" || got.Channel != "" || got.IntervalHours != 0 {
			t.Fatalf("autres réglages touchés : %+v", got)
		}
		var v signedUpdateView
		if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil || v.BootScript != choix || !v.Enabled {
			t.Fatalf("réponse %s", rec.Body.String())
		}
		j := journal.String()
		for _, mot := range []string{"level=WARN", "192.0.2.1", "boot_script=" + map[bool]string{true: "true", false: "false"}[choix]} {
			if !strings.Contains(j, mot) {
				t.Errorf("journal sans %q : %s", mot, j)
			}
		}
	}
	// un autre réglage ne remet pas le choix à sa valeur d'origine
	if rec := call(h, http.MethodPut, `{"interval_hours":24}`); rec.Code != http.StatusOK {
		t.Fatalf("code %d", rec.Code)
	}
	if got := store.Get().SignedUpdate; got.BootScript == nil || !*got.BootScript || got.IntervalHours != 24 {
		t.Fatalf("choix perdu : %+v", got)
	}
	// valeurs refusées : rien ne change
	for _, body := range []string{`{"boot_script":"oui"}`, `{"boot_script":1}`, `{"bootscript":true}`} {
		if rec := call(h, http.MethodPut, body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s : code %d, 400 attendu", body, rec.Code)
		}
	}
	if got := store.Get().SignedUpdate; got.BootScript == nil || !*got.BootScript {
		t.Fatalf("choix changé par une demande refusée : %+v", got)
	}
}

// Protégé comme les autres réglages : mot de passe, autre site, adresse hors
// de la maison quand aucun mot de passe n'est réglé.
func TestScriptDeDemarrageProtege(t *testing.T) {
	const route, body = "/api/v1/update/signed", `{"boot_script":true}`
	intact := func(t *testing.T, s *Server) {
		t.Helper()
		if s.store.Get().SignedUpdate.BootScript != nil {
			t.Fatal("réglage écrit malgré le refus")
		}
	}
	t.Run("sans le mot de passe", func(t *testing.T) {
		s, h := maison(t, "motdepasse-essai", "192.168.1.20/24")
		if rec := depuis(h, "192.168.1.30:5000", http.MethodPut, route, body, nil); rec.Code != http.StatusUnauthorized {
			t.Fatalf("code %d, 401 attendu", rec.Code)
		}
		intact(t, s)
	})
	t.Run("depuis un autre site", func(t *testing.T) {
		s, h := maison(t, "", "192.168.1.20/24")
		rec := depuis(h, "192.168.1.30:5000", http.MethodPut, route, body, func(r *http.Request) {
			r.Header.Set("Origin", "https://exemple.invalid")
			r.Header.Set("Sec-Fetch-Site", "cross-site")
		})
		if rec.Code != http.StatusForbidden {
			t.Fatalf("code %d, 403 attendu", rec.Code)
		}
		intact(t, s)
	})
	t.Run("hors de la maison sans mot de passe", func(t *testing.T) {
		s, h := maison(t, "", "192.168.1.20/24")
		if rec := depuis(h, "203.0.113.9:5000", http.MethodPut, route, body, nil); rec.Code != http.StatusForbidden {
			t.Fatalf("code %d, 403 attendu", rec.Code)
		}
		intact(t, s)
	})
}
