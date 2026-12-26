package rtspserver

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bluenviron/gortsplib/v5"
	"github.com/bluenviron/gortsplib/v5/pkg/base"
	"github.com/bluenviron/gortsplib/v5/pkg/description"
	"github.com/bluenviron/gortsplib/v5/pkg/format"
	"github.com/bluenviron/gortsplib/v5/pkg/format/rtph264"
	"github.com/bluenviron/gortsplib/v5/pkg/format/rtph265"
	"github.com/pion/rtp"

	"github.com/caligone/openqiara/internal/camera/fakehlcamd"
	"github.com/caligone/openqiara/internal/mediahub"
	"github.com/caligone/openqiara/internal/nal"
)

// bench is an RTSP server on a fake hlcamd playing a synthetic stream:
// the codec configured may differ from the stream's.
type bench struct {
	addr  string
	state *nal.State
	dir   string
	srv   *Server
}

func newBench(t *testing.T, configured, stream nal.Codec) *bench {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	state := nal.NewState(configured, logger)
	hub := mediahub.New("fake", fakehlcamd.Source(stream, fakehlcamd.Stream(stream), 120, logger), nil, logger)
	hub.SetCodecState(state)
	dir := t.TempDir()
	srv := New(Config{Listen: addr, Path: "openqiara",
		ParamsFile: filepath.Join(dir, "h264"), ParamsFileH265: filepath.Join(dir, "h265")}, hub, logger)
	srv.SetCodecState(state)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if err := srv.Start(ctx); err != nil {
		t.Fatal(err)
	}
	return &bench{addr: addr, state: state, dir: dir, srv: srv}
}

// decoder is what turns the packets of either codec back into access units.
type decoder interface {
	Decode(*rtp.Packet) ([][]byte, error)
}

func newDecoder(t *testing.T, f format.Format) (decoder, nal.Codec) {
	t.Helper()
	switch f := f.(type) {
	case *format.H264:
		d, err := f.CreateDecoder()
		if err != nil {
			t.Fatal(err)
		}
		return d, nal.H264
	case *format.H265:
		d, err := f.CreateDecoder()
		if err != nil {
			t.Fatal(err)
		}
		return d, nal.H265
	}
	t.Fatalf("video format %T", f)
	return nil, nal.Unknown
}

// play reads the stream with a real client for up to wait or n access
// units, and returns the video format advertised and the access units
// decoded. closed is whether the server ended the session.
func (b *bench) play(t *testing.T, n int, wait time.Duration) (f format.Format, aus [][][]byte, closed bool) {
	t.Helper()
	got := 0
	return b.playUntil(t, func([][]byte) bool { got++; return got == n }, wait)
}

// playUntil is play until enough says so, asked at each access unit
// received (from one goroutine), or wait has passed.
func (b *bench) playUntil(t *testing.T, enough func(au [][]byte) bool, wait time.Duration) (f format.Format, aus [][][]byte, closed bool) {
	t.Helper()
	c := gortsplib.Client{Scheme: "rtsp", Host: b.addr}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	u, err := base.ParseURL("rtsp://" + b.addr + "/openqiara")
	if err != nil {
		t.Fatal(err)
	}
	desc, _, err := c.Describe(u)
	if err != nil {
		t.Fatal(err)
	}
	var medi *description.Media
	for _, m := range desc.Medias {
		if m.Type == description.MediaTypeVideo {
			medi = m
		}
	}
	if medi == nil || len(medi.Formats) != 1 {
		t.Fatalf("medias %+v", desc.Medias)
	}
	f = medi.Formats[0]
	dec, _ := newDecoder(t, f)
	if err := c.SetupAll(desc.BaseURL, desc.Medias); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	done := make(chan struct{})
	over := false
	c.OnPacketRTP(medi, f, func(pkt *rtp.Packet) {
		au, err := dec.Decode(pkt)
		if errors.Is(err, rtph264.ErrMorePacketsNeeded) || errors.Is(err, rtph265.ErrMorePacketsNeeded) {
			return
		}
		if err != nil {
			t.Errorf("decode: %v", err)
			return
		}
		mu.Lock()
		aus = append(aus, au)
		if !over && enough(au) {
			over = true
			close(done)
		}
		mu.Unlock()
	})
	if _, err := c.Play(nil); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- c.Wait() }()
	select {
	case <-done:
	case err := <-ended:
		closed = err != nil
	case <-time.After(wait):
	}
	mu.Lock()
	defer mu.Unlock()
	return f, aus, closed
}

// kinds counts the parameter sets and key pictures of an access unit.
func kinds(c nal.Codec, au [][]byte) (vps, sps, pps, key int) {
	for _, n := range au {
		switch {
		case c == nal.H265 && nal.H265Type(n) == nal.H265VPS:
			vps++
		case nal.Type(c, n) == paramTypeSPS(c):
			sps++
		case nal.Type(c, n) == paramTypePPS(c):
			pps++
		case nal.IsKey(c, n):
			key++
		}
	}
	return
}

func lines(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	return len(strings.Fields(string(b)))
}

// An H.265 camera served as configured: the description is H265, the
// first access unit a reader gets is a key picture with VPS, SPS and PPS,
// the parameter sets are persisted and advertised to the next DESCRIBE.
func TestRTSPServesH265(t *testing.T) {
	b := newBench(t, nal.H265, nal.H265)
	f, aus, closed := b.play(t, 35, 15*time.Second)
	if _, ok := f.(*format.H265); !ok || closed {
		t.Fatalf("format %T, closed %v", f, closed)
	}
	if len(aus) < 35 {
		t.Fatalf("%d access units", len(aus))
	}
	if vps, sps, pps, key := kinds(nal.H265, aus[0]); vps != 1 || sps != 1 || pps != 1 || key != 1 {
		t.Fatalf("first access unit: vps %d sps %d pps %d key %d", vps, sps, pps, key)
	}
	keys := 0
	for _, au := range aus {
		if _, _, _, k := kinds(nal.H265, au); k > 0 {
			keys++
		}
	}
	if keys < 2 {
		t.Fatalf("%d key pictures in %d access units", keys, len(aus))
	}
	if lines(t, filepath.Join(b.dir, "h265")) != 3 || lines(t, filepath.Join(b.dir, "h264")) != 0 {
		t.Fatal("H.265 parameter sets not persisted as three lines")
	}
	f2, _, _ := b.play(t, 1, 5*time.Second)
	if h := f2.(*format.H265); len(h.VPS) == 0 || len(h.SPS) == 0 || len(h.PPS) == 0 || h.FMTP()["sprop-vps"] == "" {
		t.Fatalf("parameter sets not advertised: %v", h.FMTP())
	}
	if b.state.Mismatch() || b.state.Detected() != nal.H265 {
		t.Fatal("state")
	}
}

// The H.264 path on the synthetic stream, as earlier versions served it: SPS and
// PPS ahead of the IDR, profile-level-id advertised once seen.
func TestRTSPServesH264Stream(t *testing.T) {
	b := newBench(t, nal.H264, nal.H264)
	f, aus, closed := b.play(t, 35, 15*time.Second)
	if _, ok := f.(*format.H264); !ok || closed {
		t.Fatalf("format %T, closed %v", f, closed)
	}
	if len(aus) < 35 {
		t.Fatalf("%d access units", len(aus))
	}
	if vps, sps, pps, key := kinds(nal.H264, aus[0]); vps != 0 || sps != 1 || pps != 1 || key != 1 {
		t.Fatalf("first access unit: sps %d pps %d key %d", sps, pps, key)
	}
	if lines(t, filepath.Join(b.dir, "h264")) != 2 || lines(t, filepath.Join(b.dir, "h265")) != 0 {
		t.Fatal("H.264 parameter sets not persisted as two lines")
	}
	f2, _, _ := b.play(t, 1, 5*time.Second)
	if h := f2.(*format.H264); h.FMTP()["profile-level-id"] != "42C00B" {
		t.Fatalf("FMTP %v", h.FMTP())
	}
}

// video.codec says H.264 but hlcamd makes H.265: the reader keeps its
// H.264 description and session, and gets no video (no H.265 unit is
// packetized as H.264); the mismatch is recorded, and the next DESCRIBE
// is still H.264.
func TestRTSPMismatchServesNothing(t *testing.T) {
	b := newBench(t, nal.H264, nal.H265)
	f, aus, closed := b.play(t, 5, 4*time.Second)
	if _, ok := f.(*format.H264); !ok {
		t.Fatalf("first description %T", f)
	}
	if len(aus) != 0 || closed {
		t.Fatalf("H.264 reader got %d access units of H.265, closed %v", len(aus), closed)
	}
	if !b.state.Mismatch() || b.state.Detected() != nal.H265 {
		t.Fatal("mismatch not recorded")
	}
	f2, _, _ := b.play(t, 1, 2*time.Second)
	if _, ok := f2.(*format.H264); !ok {
		t.Fatalf("second description %T", f2)
	}
}

// Persisted parameter sets: an H.264 file is never read as H.265, a
// damaged file is ignored.
func TestParamsH265RoundTrip(t *testing.T) {
	var vps, sps, pps []byte
	for _, au := range fakehlcamd.AccessUnits(nal.H265, fakehlcamd.H265(), false)[:1] {
		for _, n := range au {
			switch nal.H265Type(n) {
			case nal.H265VPS:
				vps = n
			case nal.H265SPS:
				sps = n
			case nal.H265PPS:
				pps = n
			}
		}
	}
	path := filepath.Join(t.TempDir(), "h265")
	if _, _, _, ok := loadParamsH265(path); ok {
		t.Fatal("missing file loaded")
	}
	if err := saveParamSets(path, vps, sps, pps); err != nil {
		t.Fatal(err)
	}
	if gv, gs, gp, ok := loadParamsH265(path); !ok || string(gv) != string(vps) || string(gs) != string(sps) || string(gp) != string(pps) {
		t.Fatal("round trip")
	}
	if _, _, ok := loadParams(path); ok {
		t.Fatal("an H.265 file read as H.264")
	}
	if err := saveParamSets(path, []byte{0x67, 0x42, 0xc0, 0x0b}, []byte{0x68, 0xce}, pps); err != nil {
		t.Fatal(err)
	}
	if _, _, _, ok := loadParamsH265(path); ok {
		t.Fatal("H.264 sets read as H.265")
	}
	if err := os.WriteFile(path, []byte("not base64\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, _, ok := loadParamsH265(path); ok {
		t.Fatal("damaged file loaded")
	}
}

// A reader joining mid-GOP gets the parameter sets ahead of the next key
// picture even when the stream carried them only once, at its start
// (earlier versions did it for H.264 SPS/PPS; VPS joins them in H.265): the
// first reader has made the server cache them, the second gets them
// prepended.
func TestRTSPPrependsParamsForLateReaders(t *testing.T) {
	for _, c := range []nal.Codec{nal.H264, nal.H265} {
		aus := fakehlcamd.AccessUnits(c, fakehlcamd.Stream(c), false)
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := l.Addr().String()
		_ = l.Close()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		state := nal.NewState(c, logger)
		hub := mediahub.New("once", fakehlcamd.SourceAUs(c, aus[:1], fakehlcamd.WithoutParams(c, aus[1:]), 120, logger), nil, logger)
		hub.SetCodecState(state)
		srv := New(Config{Listen: addr, Path: "openqiara"}, hub, logger)
		srv.SetCodecState(state)
		ctx, cancel := context.WithCancel(context.Background())
		if err := srv.Start(ctx); err != nil {
			t.Fatal(err)
		}
		b := &bench{addr: addr, state: state}
		// The first reader stays until the late one is done: the pipeline
		// runs, and has seen the parameter sets of the first access unit.
		started, lateDone := make(chan struct{}), make(chan struct{})
		first := make(chan struct{})
		go func() {
			defer close(first)
			got := 0
			b.playUntil(t, func([][]byte) bool {
				if got++; got == 45 { // past the first access unit, and past a key picture
					close(started)
				}
				select {
				case <-lateDone:
					return true
				default:
					return false
				}
			}, 60*time.Second)
		}()
		select {
		case <-started:
		case <-time.After(30 * time.Second):
			t.Fatalf("%s: the first reader gets no stream", c)
		}
		// Read up to the first key picture, however many pictures come
		// before it: the loop played has none for 59 pictures at its end,
		// and where the late reader falls depends on the machine's load.
		_, late, _ := b.playUntil(t, func(au [][]byte) bool {
			_, _, _, key := kinds(c, au)
			return key > 0
		}, 30*time.Second)
		close(lateDone)
		<-first
		cancel()
		// The late reader gets the slices in flight (as earlier versions sent
		// them), then its first key picture, which must carry the sets.
		found := false
		for i, au := range late {
			vps, sps, pps, key := kinds(c, au)
			if key == 0 {
				continue
			}
			if sps != 1 || pps != 1 || (c == nal.H265 && vps != 1) {
				t.Fatalf("%s: late reader's first key picture (access unit %d): vps %d sps %d pps %d", c, i, vps, sps, pps)
			}
			found = true
			break
		}
		if !found {
			t.Fatalf("%s: no key picture in %d access units", c, len(late))
		}
	}
}
