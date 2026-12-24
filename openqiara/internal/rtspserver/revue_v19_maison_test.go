package rtspserver

// Revue V19 (lot A), constat E3-02 de l'audit de sécurité : le filtre des
// adresses (Config.Accept) se pose à l'acceptation de la connexion RTSP et
// ne touche pas au flux. Preuve sur le banc existant (faux hlcamd) : le même
// flux H.265, unité d'accès par unité d'accès, avec et sans filtre.

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bluenviron/gortsplib/v5/pkg/format"

	"github.com/caligone/openqiara/internal/camera/fakehlcamd"
	"github.com/caligone/openqiara/internal/mediahub"
	"github.com/caligone/openqiara/internal/nal"
)

// newBenchAccept : le banc de newBench, avec un filtre d'acceptation.
func newBenchAccept(t *testing.T, codec nal.Codec, accept func(net.Addr) bool) *bench {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	state := nal.NewState(codec, logger)
	hub := mediahub.New("fake", fakehlcamd.Source(codec, fakehlcamd.Stream(codec), 120, logger), nil, logger)
	hub.SetCodecState(state)
	dir := t.TempDir()
	srv := New(Config{Listen: addr, Path: "openqiara", Accept: accept,
		ParamsFile: filepath.Join(dir, "h264"), ParamsFileH265: filepath.Join(dir, "h265")}, hub, logger)
	srv.SetCodecState(state)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if err := srv.Start(ctx); err != nil {
		t.Fatal(err)
	}
	return &bench{addr: addr, state: state, dir: dir, srv: srv}
}

// empreintes rend l'empreinte de chaque unité d'accès, à partir de la première
// image clé (un lecteur commence toujours par elle).
func empreintes(aus [][][]byte) []string {
	var out []string
	for _, au := range aus {
		h := sha256.New()
		for _, n := range au {
			h.Write([]byte{byte(len(n) >> 24), byte(len(n) >> 16), byte(len(n) >> 8), byte(len(n))})
			h.Write(n)
		}
		out = append(out, hex.EncodeToString(h.Sum(nil))[:16])
	}
	return out
}

func TestLeFiltreNeTouchePasAuFluxH265(t *testing.T) {
	sans := newBench(t, nal.H265, nal.H265)
	f0, aus0, closed0 := sans.play(t, 35, 15*time.Second)

	var vus atomic.Int32
	avec := newBenchAccept(t, nal.H265, func(a net.Addr) bool {
		vus.Add(1)
		ta, ok := a.(*net.TCPAddr)
		return ok && ta.IP.IsLoopback()
	})
	f1, aus1, closed1 := avec.play(t, 35, 15*time.Second)

	if vus.Load() == 0 {
		t.Fatal("le filtre n'a pas été consulté à l'acceptation")
	}
	if _, ok := f1.(*format.H265); !ok || closed0 || closed1 || len(aus0) < 35 || len(aus1) < 35 {
		t.Fatalf("flux : format %T, %d et %d unités d'accès, fermé %v %v", f1, len(aus0), len(aus1), closed0, closed1)
	}
	h0, h1 := f0.(*format.H265), f1.(*format.H265)
	if h0.PayloadTyp != h1.PayloadTyp {
		t.Fatalf("description différente avec le filtre : %v / %v", h0.FMTP(), h1.FMTP())
	}
	if vps, sps, pps, key := kinds(nal.H265, aus1[0]); vps != 1 || sps != 1 || pps != 1 || key != 1 {
		t.Fatalf("avec le filtre, première unité d'accès : vps %d sps %d pps %d image clé %d", vps, sps, pps, key)
	}
	// Le flux d'essai est périodique : les mêmes unités d'accès, dans le même
	// ordre, se retrouvent dans les deux lectures.
	e0, e1 := empreintes(aus0), empreintes(aus1)
	connues := map[string]bool{}
	for _, e := range e0 {
		connues[e] = true
	}
	for i, e := range e1 {
		if !connues[e] {
			t.Fatalf("unité d'accès %d servie avec le filtre inconnue du flux sans filtre : le filtre a touché au flux", i)
		}
	}
	if lines(t, filepath.Join(avec.dir, "h265")) != 3 {
		t.Fatal("avec le filtre : paramètres H.265 non enregistrés")
	}
}

// Une adresse refusée est coupée dès l'acceptation, sans un octet ; le serveur
// continue de servir les autres.
func TestAdresseRefuseeCoupeeALAcceptation(t *testing.T) {
	var refuse atomic.Bool
	refuse.Store(true)
	b := newBenchAccept(t, nal.H265, func(net.Addr) bool { return !refuse.Load() })
	for i := 0; i < 3; i++ {
		c, err := net.DialTimeout("tcp", b.addr, 2*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = c.Write([]byte("OPTIONS rtsp://" + b.addr + "/openqiara RTSP/1.0\r\nCSeq: 1\r\n\r\n"))
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		line, err := bufio.NewReader(c).ReadString('\n')
		_ = c.Close()
		if err == nil || strings.TrimSpace(line) != "" {
			t.Fatalf("adresse refusée : réponse %q, erreur %v ; coupure attendue", line, err)
		}
	}
	refuse.Store(false) // la même adresse, acceptée : le serveur sert toujours
	f, aus, _ := b.play(t, 5, 10*time.Second)
	if _, ok := f.(*format.H265); !ok || len(aus) < 5 {
		t.Fatalf("après trois refus, le serveur ne sert plus : %T, %d unités d'accès", f, len(aus))
	}
}
