package mediahub

import (
	"log/slog"
	"testing"
	"time"

	"github.com/caligone/openqiara/internal/camera"
	"github.com/caligone/openqiara/internal/nal"
)

// V20, D-002 : seules les images comptent, et seulement tant que quelqu'un lit.
func TestWatchCompteLesImages(t *testing.T) {
	h := New("essai", freezingSource(0), nil, slog.New(slog.DiscardHandler))
	h.SetCodecState(nal.NewState(nal.H265, slog.New(slog.DiscardHandler)))
	if since, n := h.Watch(); !since.IsZero() || n != 0 {
		t.Fatalf("au repos : %v, %d", since, n)
	}
	sub := h.Subscribe()
	since, _ := h.Watch()
	if since.IsZero() || time.Since(since) > time.Second {
		t.Fatalf("lecteur présent : %v", since)
	}
	h.broadcast(camera.Sample{IsVideo: false, Data: []byte{1, 2}})         // son
	h.broadcast(camera.Sample{IsVideo: true, Data: []byte{32 << 1, 1, 0}}) // VPS
	h.broadcast(camera.Sample{IsVideo: true, Data: []byte{0x65, 0x88}})    // H.264
	if _, n := h.Watch(); n != 0 {
		t.Errorf("%d images comptées sans image", n)
	}
	h.broadcast(camera.Sample{IsVideo: true, Data: []byte{19 << 1, 1, 0x80}}) // image clé H.265
	if _, n := h.Watch(); n != 1 {
		t.Errorf("%d images comptées, 1 attendue", n)
	}
	sub.Close()
	if since, _ := h.Watch(); !since.IsZero() {
		t.Error("lecteur parti, toujours présent")
	}
}
