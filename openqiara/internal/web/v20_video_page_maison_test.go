package web

// V20, lot 3, Q-02 (D-027) : la vidéo de la page suit la règle du flux RTSP. Hors de la maison, elle est refusée même
// avec le bon mot de passe ; le reste de la page, lui, reste accessible avec le mot de passe.

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/caligone/openqiara/internal/camera"
	"github.com/caligone/openqiara/internal/config"
)

func TestVideoDeLaPageReserveeALaMaison(t *testing.T) {
	s, h := maison(t, "secret", "192.168.1.20/24", "2a01:e0a:1:2::20/64")
	s.SetHLS(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("video")) }))
	bon := func(r *http.Request) { r.SetBasicAuth("admin", "secret") }
	voit := func(remote, path string) (int, bool) {
		rec := depuis(h, remote, "GET", path, "", bon)
		return rec.Code, rec.Body.String() == "video"
	}
	for _, src := range sources {
		for _, path := range []string{"/stream/index.m3u8", "/stream/720p/HLS_TEST.m3u8", "/stream/seg1.ts"} {
			if code, video := voit(src.remote, path); video != src.maison || (!src.maison && code != http.StatusForbidden) {
				t.Errorf("%s, %s, bon mot de passe : code %d, vidéo %v, attendu %v", src.nom, path, code, video, src.maison)
			}
		}
	}
	rec := depuis(h, "203.0.113.9:40000", "GET", "/stream/index.m3u8", "", bon)
	for _, mot := range []string{"maison", "VPN"} {
		if !strings.Contains(rec.Body.String(), mot) {
			t.Errorf("refus sans %q : %s", mot, rec.Body.String())
		}
	}
	if rec := depuis(h, "203.0.113.9:40000", "GET", "/api/v1/status", "", bon); rec.Code != http.StatusOK {
		t.Errorf("la page, de l'extérieur avec le mot de passe : code %d", rec.Code)
	}
	// Ouverte exprès, par le même réglage que le flux RTSP.
	if err := s.store.Update(func(c *config.Config) { c.RTSP.AllowRemote = true }); err != nil {
		t.Fatal(err)
	}
	if _, video := voit("203.0.113.9:40000", "/stream/index.m3u8"); !video {
		t.Error("rtsp.allow_remote n'ouvre pas la vidéo de la page")
	}
	if rec := depuis(h, "203.0.113.9:40000", "GET", "/stream/index.m3u8", "", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("rtsp.allow_remote sans le mot de passe de la page : code %d, 401 attendu", rec.Code)
	}
}

// Le bouton « voir la vidéo » ouvre le cache : refusé hors de la maison, il ne doit pas l'ouvrir pour rien.
func TestFluxRefuseNOuvrePasLeCache(t *testing.T) {
	s, h := maison(t, "secret")
	cam := &cameraCache{Client: s.cam}
	s.cam = cam
	bon := func(r *http.Request) { r.SetBasicAuth("admin", "secret") }
	if rec := depuis(h, "203.0.113.9:40000", "POST", "/api/v1/commands/stream/start", "", bon); rec.Code != http.StatusForbidden || cam.ouvert != 0 {
		t.Errorf("de l'extérieur : code %d, cache ouvert %d fois", rec.Code, cam.ouvert)
	}
	if rec := depuis(h, "192.168.1.50:40000", "POST", "/api/v1/commands/stream/start", "", bon); rec.Code != http.StatusOK || cam.ouvert != 1 {
		t.Errorf("de la maison : code %d, cache ouvert %d fois", rec.Code, cam.ouvert)
	}
}

type cameraCache struct {
	camera.Client
	ouvert int
}

func (c *cameraCache) SetShutter(context.Context, bool) error { c.ouvert++; return nil }
