package camera

import (
	"context"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// HlcamdResumer wakes hlcamd up via fbxbus when its stream stalls.
//
// hlcamd freeze silencieux après quelques heures : plus d'image mais le
// process reste up. `fbxbusctl call hlcamd resume_streams` débloque sans
// kill/restart. Plutôt qu'un watchdog polling, on déclenche le check de
// manière lazy quand quelqu'un regarde (mediahub). En idle, aucun travail.
type HlcamdResumer struct {
	// lastFrame tells when the stream last moved: the media hub's last
	// sample. Zero: never.
	lastFrame func() time.Time
	maxAge    time.Duration
	log       *slog.Logger

	// Anti-thundering-herd : si plusieurs requêtes parallèles détectent
	// le stale (cas burst HLS), on ne déclenche qu'un seul resume_streams.
	// Reset à 0 dès que le call est terminé — cooldown porte le minimum
	// d'intervalle entre 2 resume.
	inflight atomic.Bool
	lastCall atomic.Int64 // unix nanos
	cooldown time.Duration

	// closed is the privacy shutter: closed, the streams stay paused.
	closed atomic.Bool

	// bus: one order at a time, and the shutter read under the same lock, so
	// that the last order hlcamd gets is always the one of the last move.
	bus sync.Mutex
	run func(ctx context.Context, method string) ([]byte, error) // tests
}

// busTimeout bounds one fbxbusctl call: hlcamd dying in the middle of one
// must not hold the pipeline.
const busTimeout = 8 * time.Second

// order sends method to hlcamd, unless the shutter is no longer in the
// position (open) the order is for. sent is then false.
func (r *HlcamdResumer) order(ctx context.Context, method string, open bool) (out []byte, sent bool, err error) {
	r.bus.Lock()
	defer r.bus.Unlock()
	if r.closed.Load() == open {
		return nil, false, nil
	}
	cctx, cancel := context.WithTimeout(ctx, busTimeout)
	defer cancel()
	if r.run != nil {
		out, err = r.run(cctx, method)
	} else {
		cmd := exec.CommandContext(cctx, "fbxbusctl", "call", "hlcamd", method)
		// Un enfant de fbxbusctl qui garderait sa sortie ouverte retiendrait
		// CombinedOutput, et le verrou des ordres, bien après busTimeout.
		cmd.WaitDelay = 2 * time.Second
		out, err = cmd.CombinedOutput()
	}
	return out, true, err
}

// NewHlcamdResumer returns a resumer judging the stream by lastFrame.
// maxAge is the staleness threshold (e.g. 10*time.Second). cooldown
// bounds the minimum interval between two resume calls (e.g. 5s) to
// avoid flooding fbxbusctl in case the pipeline is in a degraded state.
func NewHlcamdResumer(lastFrame func() time.Time, maxAge, cooldown time.Duration, logger *slog.Logger) *HlcamdResumer {
	if logger == nil {
		logger = slog.Default()
	}
	return &HlcamdResumer{
		lastFrame: lastFrame,
		maxAge:    maxAge,
		cooldown:  cooldown,
		log:       logger,
	}
}

// ResumeIfStale triggers resume_streams if the stream hasn't moved within
// maxAge. Returns true if a resume was issued.
//
// Best-effort : les erreurs fbxbusctl sont loggées mais ne sont jamais
// remontées. Si hlcamd ne revient pas, le client vidéo verra un timeout
// par le chemin normal.
func (r *HlcamdResumer) ResumeIfStale(ctx context.Context) bool {
	if r.closed.Load() {
		return false // paused on purpose: shutter closed
	}
	last := r.lastFrame()
	if last.IsZero() {
		return r.callResume(ctx, "no frame yet")
	}
	age := time.Since(last)
	if age < r.maxAge {
		return false
	}
	return r.callResume(ctx, fmt.Sprintf("stream stale (%.1fs > %.1fs)", age.Seconds(), r.maxAge.Seconds()))
}

// ForceResume issues a resume regardless of staleness. Used by the
// explicit /api/stream/start path where the user signals video intent.
func (r *HlcamdResumer) ForceResume(ctx context.Context) error {
	if r.closed.Load() {
		return fmt.Errorf("resume_streams skipped: shutter closed")
	}
	if !r.callResume(ctx, "forced") {
		return fmt.Errorf("resume_streams skipped (cooldown or inflight)")
	}
	return nil
}

// callResume runs the fbxbusctl call. Returns false if skipped (cooldown
// or another goroutine in flight), true if executed (success or failure
// — both are logged).
func (r *HlcamdResumer) callResume(ctx context.Context, reason string) bool {
	now := time.Now().UnixNano()
	last := r.lastCall.Load()
	if last > 0 && time.Duration(now-last) < r.cooldown {
		return false
	}
	if !r.inflight.CompareAndSwap(false, true) {
		return false
	}
	defer r.inflight.Store(false)
	r.lastCall.Store(now)

	// Le dernier lecteur qui part annule ctx : l'ordre commencé va quand même à
	// son terme (busTimeout au plus), au lieu de tuer fbxbusctl au milieu
	// (« signal: killed », 24/12/2026).
	_, sent, err := r.order(context.WithoutCancel(ctx), "resume_streams", true)
	if !sent {
		return false // the shutter closed meanwhile
	}
	if err != nil {
		r.log.Warn("hlcamd resume_streams failed", "reason", reason, "error", err)
		return true
	}
	r.log.Info("hlcamd resume_streams issued", "reason", reason)
	return true
}

// SetOpen says where the privacy shutter is. Closed, nothing resumes the
// streams from this moment on, whether hlcamd has been told or not.
func (r *HlcamdResumer) SetOpen(open bool) { r.closed.Store(!open) }

// Shutter is SetOpen then Follow.
func (r *HlcamdResumer) Shutter(ctx context.Context, open bool) {
	r.SetOpen(open)
	r.Follow(ctx)
}

// followRetry spaces the tries of Follow.
const followRetry = 5 * time.Second

// Follow has hlcamd follow the privacy shutter: closed, its streams are
// paused, its vision analysis with them (about 85 % of a core down to 5 %,
// measured 2026-10-10, #50), and nothing resumes them until it opens. hlcamd
// stays alive for watchdog_mcu. Also called at start: hlcamd starts paused,
// and may not be on fbxbus yet, hence the retries. It gives up as soon as the
// shutter moves again: whoever moved it calls Follow too.
func (r *HlcamdResumer) Follow(ctx context.Context) {
	open := !r.closed.Load()
	method := "resume_streams"
	if !open {
		method = "pause_streams"
	}
	for try := 1; ; try++ {
		out, sent, err := r.order(ctx, method, open)
		if !sent {
			return // the shutter moved again since: that call decides
		}
		if err == nil {
			r.log.Info("hlcamd "+method+" issued", "reason", "shutter")
			return
		}
		if try == 6 || ctx.Err() != nil {
			r.log.Warn("hlcamd "+method+" failed", "error", err, "output", strings.TrimSpace(string(out)))
			return
		}
		for end := time.Now().Add(followRetry); time.Now().Before(end); {
			select {
			case <-time.After(followRetry / 25):
			case <-ctx.Done():
				return
			}
			if r.closed.Load() == open {
				return
			}
		}
	}
}
