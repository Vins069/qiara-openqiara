package camera

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/caligone/openqiara/internal/config"
)

// The privacy shutter. The MCU moves it, whatever hlcamd does; everyone is
// told at once (OnShutter), and what hlcamd has to know, its day/night mode
// and whether to pause its streams, follows in a task of its own: hlcamd
// absent or stuck, each of its orders takes seconds, and the caller may be the
// thread that receives the alarm's orders (V20, G-05).

// shutterTask is what hlcamd has left to be told. Only the last position
// counts: a move made while the task runs replaces those not told yet.
type shutterTask struct {
	mu          sync.Mutex
	open        bool // the position, set as soon as the shutter has moved
	night       bool // the night mode is to be written
	follow      bool // the streams are to follow
	nightFailed bool // the last night mode was refused: hlcamd absent
	busy        chan struct{}
}

// SetShutter moves the privacy shutter through the MCU, says so (OnShutter),
// and has hlcamd follow: its IR-cut mode, like fbxhome did for it (PR #41),
// is the day position (night vision off) while closed, or the IR-cut relay
// clicks all night behind the shutter, and the person's night-vision wish
// (Video.NightVision, auto by default) while open. An error means that the
// shutter did not move; hlcamd's failures go to the log.
func (c *RadioClient) SetShutter(ctx context.Context, open bool) error {
	c.moveMu.Lock() // one move at a time: the last one told is the last one made
	defer c.moveMu.Unlock()
	if err := c.mcu.SendShutter(open); err != nil {
		return fmt.Errorf("radio: shutter: %w", err)
	}
	c.shutter.mu.Lock()
	c.shutter.open = open
	c.shutter.mu.Unlock()
	if c.OnShutter != nil {
		c.OnShutter(ctx, open)
	}
	c.tellHlcamd(true)
	return nil
}

// ShutterOpen tells where the shutter was last moved to; at start, where the
// config says it was.
func (c *RadioClient) ShutterOpen() bool {
	c.shutter.mu.Lock()
	defer c.shutter.mu.Unlock()
	return c.shutter.open
}

// ApplyNightVision re-applies the stored night-vision wish if the shutter is
// open: called when the person changes it from Home Assistant. While it is
// closed the mode stays off, and the next opening applies the wish.
func (c *RadioClient) ApplyNightVision(context.Context) error {
	if c.ShutterOpen() {
		c.tellHlcamd(false)
	}
	return nil
}

// HlcamdBack says that hlcamd runs again: the night mode it missed while it
// was gone, if any, is written again.
func (c *RadioClient) HlcamdBack() {
	c.shutter.mu.Lock()
	missed := c.shutter.nightFailed
	c.shutter.mu.Unlock()
	if missed {
		c.tellHlcamd(false)
	}
}

// tellHlcamd asks for the night mode, and for the streams to follow the
// shutter if it moved. Never waits.
func (c *RadioClient) tellHlcamd(moved bool) {
	t := &c.shutter
	t.mu.Lock()
	defer t.mu.Unlock()
	t.night, t.follow = true, t.follow || moved
	if t.busy == nil {
		t.busy = make(chan struct{})
		go c.runShutter(t.busy)
	}
}

func (c *RadioClient) runShutter(done chan struct{}) {
	defer close(done)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-c.done:
			cancel()
		case <-ctx.Done():
		}
	}()
	t := &c.shutter
	for {
		t.mu.Lock()
		if !t.night && !t.follow || ctx.Err() != nil {
			t.busy = nil
			t.mu.Unlock()
			return
		}
		open, night, follow := t.open, t.night, t.follow
		t.night, t.follow = false, false
		t.mu.Unlock()
		if night {
			err := c.writeNightMode(ctx, open)
			if err != nil {
				c.log.Warn("night vision not applied", "shutter_open", open, "error", err)
			}
			t.mu.Lock()
			t.nightFailed = err != nil
			t.mu.Unlock()
		}
		t.mu.Lock()
		follow = follow || t.follow // it follows the position of the moment: once is enough
		t.follow = false
		t.mu.Unlock()
		if follow && c.FollowShutter != nil {
			c.FollowShutter(ctx)
		}
	}
}

// waitShutter waits until hlcamd has been told everything (tests).
func (c *RadioClient) waitShutter() {
	c.shutter.mu.Lock()
	busy := c.shutter.busy
	c.shutter.mu.Unlock()
	if busy != nil {
		<-busy
	}
}

// nightModeTimeout bounds one fbxbusctl of the night mode (videoparams gives
// the same command 8 s).
const nightModeTimeout = 8 * time.Second

// nightModeExec runs fbxbusctl (tests replace it).
var nightModeExec = func(ctx context.Context, settings string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "fbxbusctl", "set", "hlcamd", "video_settings", settings)
	cmd.WaitDelay = 2 * time.Second // a child holding the output open (see HlcamdResumer.order)
	return cmd.CombinedOutput()
}

// writeNightMode writes hlcamd's night_day_mode: the day position (off) while
// the shutter is closed, else the stored wish. Called by runShutter only.
func (c *RadioClient) writeNightMode(ctx context.Context, open bool) error {
	mode := config.NightModeOff
	if open {
		mode = c.store.Get().Video.NightMode()
	}
	settings := fmt.Sprintf(`{"parameters":{"config.sensor.night_day_mode":{"val":%d}}}`, mode)
	ctx, cancel := context.WithTimeout(ctx, nightModeTimeout)
	defer cancel()
	if out, err := nightModeExec(ctx, settings); err != nil {
		return fmt.Errorf("radio: hlcamd night mode: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
