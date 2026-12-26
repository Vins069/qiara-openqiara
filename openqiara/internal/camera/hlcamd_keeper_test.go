package camera

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

type keeperRig struct {
	*HlcamdKeeper
	t       *testing.T
	clock   time.Time
	up      time.Duration
	argv    [][]string
	envs    [][]string
	resume  atomic.Int32
	stopped atomic.Int32
	die     bool // hlcamd ends at once
	next    int
}

func newRig(t *testing.T, codec string) *keeperRig {
	d := t.TempDir()
	r := &keeperRig{t: t, clock: time.Unix(1000, 0), up: 10 * time.Minute, next: 500}
	r.HlcamdKeeper = NewHlcamdKeeper(codec, func() (string, []string) { return "0", []string{"--1080p-bitrate", "2500000"} },
		func(context.Context) { r.resume.Add(1) }, slog.New(slog.DiscardHandler))
	r.Proc, r.EUPIDFile, r.MACFile = filepath.Join(d, "proc"), filepath.Join(d, "eupid"), filepath.Join(d, "mac")
	r.PauseFile = filepath.Join(d, "arret")
	r.StateFile = filepath.Join(d, "gardien")
	r.LogFile = filepath.Join(d, "hlcamd.log")
	r.Settle = 0
	r.Grace = 15 * time.Millisecond
	r.signal = func(pid int, _ syscall.Signal) error { r.stopped.Store(int32(pid)); r.kill(pid); return nil }
	r.now = func() time.Time { return r.clock }
	r.uptime = func() time.Duration { return r.up }
	r.start = func(argv, env []string) (int, error) {
		r.argv, r.envs = append(r.argv, argv), append(r.envs, env)
		r.next++
		if !r.die {
			r.proc(r.next, "hlcamd", argv, env)
		}
		return r.next, nil
	}
	r.proc(1, "init", []string{"init"}, nil)
	r.write(r.EUPIDFile, "EU\n")
	r.write(r.MACFile, "02:00:00:00:00:01\n")
	return r
}

func (r *keeperRig) write(p, s string) {
	r.t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		r.t.Fatal(err)
	}
}
func (r *keeperRig) proc(pid int, comm string, argv, env []string) {
	d := filepath.Join(r.Proc, strconv.Itoa(pid))
	nul := func(l []string) string {
		if len(l) == 0 {
			return ""
		}
		return strings.Join(l, "\x00") + "\x00"
	}
	r.write(filepath.Join(d, "comm"), comm+"\n")
	r.write(filepath.Join(d, "cmdline"), nul(argv))
	r.write(filepath.Join(d, "environ"), nul(env))
}
func (r *keeperRig) kill(pid int) { _ = os.RemoveAll(filepath.Join(r.Proc, strconv.Itoa(pid))) }
func (r *keeperRig) run(d time.Duration) {
	for e := time.Duration(0); e < d; e += r.Every {
		r.tick(context.Background())
		r.clock, r.up = r.clock.Add(r.Every), r.up+r.Every
	}
}

func TestKeeperNeverStartedByBootSh(t *testing.T) { // the V17 fault: no hlcamd at all since the boot
	r := newRig(t, "h265")
	r.up = 40 * time.Second
	r.run(320 * time.Second)
	if len(r.argv) != 0 {
		t.Fatalf("started %d times before MinUptime", len(r.argv))
	}
	r.run(time.Minute)
	if len(r.argv) != 1 {
		t.Fatalf("starts = %d, want 1", len(r.argv))
	}
	got := strings.Join(r.argv[0], " ")
	// l'ordre de camera_boot.sh : --iv-detection juste après -d 75 (CF-03)
	want := "/usr/bin/hlcamd -d 75 --iv-detection 0 --flip-flop-detect 1 --eupid EU --mac 02:00:00:00:00:01 --use-h265 --no-720p --no-360p --1080p-bitrate 2500000"
	if got != want {
		t.Fatalf("command\n got %s\nwant %s", got, want)
	}
	time.Sleep(50 * time.Millisecond)
	if r.resume.Load() != 1 {
		t.Fatalf("OnStart called %d times, want 1", r.resume.Load())
	}
}

func TestKeeperBringsBackTheSameCommand(t *testing.T) {
	r := newRig(t, "h265")
	argv := []string{"/usr/bin/hlcamd", "-d", "75", "--use-h265", "--gop-denum", "1"}
	env := []string{"LD_PRELOAD=/data/qshim/x.so", "PATH=/bin"}
	r.proc(77, "hlcamd", argv, env)
	r.run(time.Minute)
	if r.resume.Load() != 0 {
		t.Fatal("OnStart called for the hlcamd found at start")
	}
	r.kill(77)
	r.run(50 * time.Second)
	if len(r.argv) != 0 {
		t.Fatal("started again too soon: the video input would stay stuck")
	}
	r.run(30 * time.Second)
	if len(r.argv) != 1 || !slices.Equal(r.argv[0], argv) || !slices.Equal(r.envs[0], env) {
		t.Fatalf("got %q %q", r.argv, r.envs)
	}
}

func TestKeeperNeverChangesTheCodec(t *testing.T) {
	r := newRig(t, "h265")
	r.proc(77, "hlcamd", []string{"/usr/bin/hlcamd", "--use-h264"}, nil) // someone else's
	r.run(time.Minute)
	r.kill(77)
	r.run(90 * time.Second)
	if len(r.argv) != 1 || lastCodec(r.argv[0]) != "h265" {
		t.Fatalf("got %q", r.argv)
	}
}

func TestKeeperGivesUpThenTriesAgain(t *testing.T) {
	r := newRig(t, "h264")
	r.die = true
	r.run(30 * time.Minute)
	if len(r.argv) != 3 {
		t.Fatalf("starts = %d, want 3", len(r.argv))
	}
	r.run(40 * time.Minute)
	if len(r.argv) <= 3 || len(r.argv) > 6 {
		t.Fatalf("starts = %d after the window", len(r.argv))
	}
}

func TestKeeperWaitsForTheMAC(t *testing.T) {
	r := newRig(t, "h264")
	_ = os.Remove(r.MACFile)
	r.run(10 * time.Minute)
	if len(r.argv) != 0 || len(r.starts) != 0 {
		t.Fatal("started, or budget spent, without a MAC")
	}
	r.write(r.MACFile, "02:00:00:00:00:01")
	r.run(10 * time.Second)
	if len(r.argv) != 1 {
		t.Fatalf("starts = %d", len(r.argv))
	}
}

func TestKeeperProcUnreadableOrZombie(t *testing.T) {
	r := newRig(t, "h264")
	r.Proc = filepath.Join(t.TempDir(), "none")
	r.run(10 * time.Minute)
	if len(r.argv) != 0 {
		t.Fatal("started without reading /proc")
	}
	r = newRig(t, "h264")
	r.proc(9, "hlcamd", nil, nil) // zombie: no command line
	r.run(90 * time.Second)
	if len(r.argv) != 1 {
		t.Fatal("a zombie counted as hlcamd")
	}
}

func TestKeeperStartedByBootShLater(t *testing.T) { // V18's boot.sh waits up to 120 s
	r := newRig(t, "h264")
	r.up = 50 * time.Second
	r.run(time.Minute)
	r.proc(88, "hlcamd", []string{"/usr/bin/hlcamd", "--use-h264"}, nil)
	r.run(10 * time.Minute)
	time.Sleep(50 * time.Millisecond)
	if len(r.argv) != 0 || r.resume.Load() != 1 {
		t.Fatalf("starts %d, OnStart %d, want 0 and 1", len(r.argv), r.resume.Load())
	}
}

// The real launch: own session, output appended to the log, no zombie left.
func TestKeeperLaunch(t *testing.T) {
	d := t.TempDir()
	k := NewHlcamdKeeper("h264", nil, nil, slog.New(slog.DiscardHandler))
	k.LogFile = filepath.Join(d, "log")
	pid, err := k.launch([]string{"/bin/sh", "-c", "echo $A; ps -o sid= -p $$ 2>/dev/null; exit 0"}, []string{"A=vu", "PATH=/usr/bin:/bin"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		if _, err := os.Stat("/proc/" + strconv.Itoa(pid)); err != nil {
			b, _ := os.ReadFile(k.LogFile)
			if !strings.HasPrefix(string(b), "vu\n") {
				t.Fatalf("log %q", b)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("zombie left")
}

func wait(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(what)
}

func TestKeeperStopsABlindOne(t *testing.T) {
	r := newRig(t, "h265")
	r.Check = func(context.Context) error { return errors.New("no picture") }
	r.run(80 * time.Second)
	if len(r.argv) != 1 {
		t.Fatalf("starts = %d", len(r.argv))
	}
	wait(t, "a blind hlcamd was left running: the guard would never act", func() bool { return r.stopped.Load() == 501 })
	r.run(30 * time.Minute) // left to the guard's restart of the camera
	if len(r.argv) != 1 {
		t.Fatalf("started again %d times after a blind one", len(r.argv)-1)
	}
}

func TestKeeperChecksOnlyItsOwn(t *testing.T) {
	r := newRig(t, "h264")
	r.Check = func(context.Context) error { return errors.New("no picture") }
	r.run(20 * time.Second)
	r.proc(88, "hlcamd", []string{"/usr/bin/hlcamd", "--use-h264"}, nil) // started by a script
	r.run(time.Minute)
	time.Sleep(100 * time.Millisecond)
	if r.stopped.Load() != 0 {
		t.Fatal("stopped an hlcamd it had not started")
	}
}

func TestKeeperNotBesideADyingOne(t *testing.T) {
	r := newRig(t, "h264")
	r.proc(9, "hlcamd", nil, nil)
	for _, id := range []string{"9", "10"} { // the main thread is a zombie, another one lives
		r.write(filepath.Join(r.Proc, "9", "task", id, "comm"), "hlcamd\n")
	}
	r.run(10 * time.Minute)
	if len(r.argv) != 0 {
		t.Fatal("a second hlcamd started beside a dying one")
	}
}

func TestKeeperPaused(t *testing.T) {
	r := newRig(t, "h264")
	r.write(r.PauseFile, "")
	r.run(10 * time.Minute)
	if len(r.argv) != 0 {
		t.Fatal("started while paused")
	}
	_ = os.Remove(r.PauseFile)
	r.run(10 * time.Second)
	if len(r.argv) != 1 {
		t.Fatal("not started once the pause is over")
	}
}

// The last order hlcamd gets is the one of the shutter's last move, even
// when an earlier one is still on its way.
func TestShutterLastOrderWins(t *testing.T) {
	r := NewHlcamdResumer(func() time.Time { return time.Time{} }, time.Second, 0, slog.New(slog.DiscardHandler))
	var mu sync.Mutex
	var got []string
	entered := make(chan struct{}, 4)
	r.run = func(_ context.Context, m string) ([]byte, error) {
		entered <- struct{}{}
		time.Sleep(50 * time.Millisecond)
		mu.Lock()
		got = append(got, m)
		mu.Unlock()
		return nil, nil
	}
	done := make(chan struct{})
	go func() { r.Shutter(context.Background(), true); close(done) }()
	<-entered
	r.Shutter(context.Background(), false)
	<-done
	if r.ResumeIfStale(context.Background()) {
		t.Fatal("resumed behind a closed shutter")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 || got[1] != "pause_streams" {
		t.Fatalf("orders %q", got)
	}
}
