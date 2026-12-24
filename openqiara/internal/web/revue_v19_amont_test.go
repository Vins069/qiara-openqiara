package web

// Revue V19 (lot A), constat E3-09 de l'audit de sécurité : sur OpenQIARA
// Claude, ouvrir la page n'appelle plus GitHub (dépôt amont). La caméra ne
// s'installe jamais depuis l'amont : cet appel ne servait à rien, contredisait
// le README (« une seule connexion sortante ») et pouvait être provoqué à
// volonté par n'importe quelle page ouverte dans la maison (GET, ?force=1).

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/caligone/openqiara/internal/config"
	"github.com/caligone/openqiara/internal/ota"
)

func serveurVersion(t *testing.T, version string, qplus bool) http.Handler {
	t.Helper()
	installed := qplusInstalled
	qplusInstalled = func() bool { return qplus }
	t.Cleanup(func() { qplusInstalled = installed })
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	staticFS := fstest.MapFS{"static/index.html": &fstest.MapFile{Data: []byte("<html>ui</html>")}}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := NewServer(&stubCamera{}, store, func() bool { return false }, &MQTTCallbacks{}, staticFS, logger)
	s.SetVersion(version)
	c := ota.NewClient(version, logger)
	s.SetOTA(c, ota.NewInstaller(c, ota.InstallConfig{}, nil))
	mux, err := s.routes()
	if err != nil {
		t.Fatalf("routes: %v", err)
	}
	return s.basicAuth(mux)
}

// Le contexte de la demande est déjà terminé : tout appel au réseau échoue
// aussitôt (502 avant la correction). La réponse ne doit pas en dépendre.
func TestLaPageNAppellePlusGitHubAmont(t *testing.T) {
	const v = "v0.1.0-rc.25-claude-v19 (claude-v19, 2026-12-24)"
	for nom, h := range map[string]http.Handler{
		"version -claude":                    serveurVersion(t, v, false),
		"version -claude avec QIARA Plus":    serveurVersion(t, v, true),
		"version publiée mais QIARA Plus là": serveurVersion(t, "v0.1.0-rc.25 (abc1234, 2026-12-01)", true),
	} {
		for _, path := range []string{"/api/v1/update", "/api/v1/update?force=1"} {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx))
			if rec.Code != http.StatusOK {
				t.Errorf("%s, %s : code %d (%s) : la page a voulu joindre GitHub", nom, path, rec.Code, rec.Body.String())
				continue
			}
			var d struct {
				Current      string `json:"current"`
				UpdateNeeded *bool  `json:"update_needed"`
				Latest       struct {
					TagName string `json:"tag_name"`
				} `json:"latest"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
				t.Fatalf("%s : %v : %s", nom, err, rec.Body.String())
			}
			// la forme que la page attend : update_needed présent et faux, version courante
			if d.UpdateNeeded == nil || *d.UpdateNeeded || d.Current == "" || d.Latest.TagName != "" {
				t.Errorf("%s, %s : réponse %s", nom, path, rec.Body.String())
			}
		}
	}
}

// Une version publiée par l'amont, sans QIARA Plus, interroge toujours son
// dépôt : rien ne change pour elle (ici, l'appel échoue : contexte terminé).
func TestUneVersionAmontInterrogeToujoursSonDepot(t *testing.T) {
	h := serveurVersion(t, "v0.1.0-rc.25 (abc1234, 2026-12-01)", false)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/update?force=1", nil).WithContext(ctx))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("version amont : code %d, 502 attendu (appel tenté, contexte terminé)", rec.Code)
	}
}
