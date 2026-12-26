package camera

// V20, lot 3 : ce que le gardien dit de lui-même à Home Assistant (D-002, E1-14).

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestGardienDitVideoSansImageAvantDArreter(t *testing.T) {
	r := newRig(t, "h265")
	dit := make(chan KeeperReport, 16)
	r.OnReport = func() { dit <- r.Report() }
	arret := r.signal
	avant := make(chan bool, 1)
	r.signal = func(pid int, s2 syscall.Signal) error { avant <- r.Report().NoPicture; return arret(pid, s2) }
	r.Check = func(context.Context) error { return errors.New("aucune image H.265 en 2m0s") }
	r.run(80 * time.Second)
	if !<-avant {
		t.Error("hlcamd arrêté avant que Home Assistant ait pu l'apprendre")
	}
	rep := <-dit
	if rep.Restarts != 1 || rep.NoPicture || !strings.Contains(rep.Reason, "relancée") {
		t.Errorf("première relance : %+v", rep)
	}
	if rep = <-dit; !rep.NoPicture || !strings.Contains(rep.Reason, "aucune image H.265") {
		t.Errorf("sans image : %+v", rep)
	}
	wait(t, "hlcamd non arrêté", func() bool { return r.stopped.Load() == 501 })
	r.run(5 * time.Minute)
	if rep = r.Report(); !rep.NoPicture || !strings.Contains(rep.Reason, "sans image") {
		t.Errorf("en attendant le redémarrage : %+v", rep)
	}
	// Un démon relancé entre-temps le dit encore.
	k2 := newRig(t, "h265")
	k2.StateFile, k2.Proc, k2.clock, k2.up = r.StateFile, r.Proc, r.clock, r.up
	k2.run(k2.Every)
	if rep = k2.Report(); !rep.NoPicture || rep.Restarts != 1 {
		t.Errorf("après une relance du programme : %+v", rep)
	}
	// Un autre hlcamd, lancé à la main : la panne est finie.
	k2.proc(900, "hlcamd", []string{"/usr/bin/hlcamd", "--use-h265"}, nil)
	k2.run(k2.Every)
	if k2.Report().NoPicture {
		t.Error("un autre hlcamd tourne, « sans image » reste allumé")
	}
}

// Le fichier d'état écrit par la V19 est relu par la V20, et la V19 relit celui de la V20 (elle ignore les ajouts).
func TestFichierDEtatV19EtV20(t *testing.T) {
	r := newRig(t, "h265")
	r.write(r.StateFile, `{"boot":"","up":500,"codec":"h265","argv":["/usr/bin/hlcamd","--use-h265","--1080p-bitrate","2500000"],"env":["PATH=/bin"],"starts":[450]}`)
	r.run(r.Every)
	if len(r.HlcamdKeeper.argv) != 4 || len(r.starts) != 1 || r.Report() != (KeeperReport{}) {
		t.Fatalf("fichier de la V19 : %q, %d relances, %+v", r.HlcamdKeeper.argv, len(r.starts), r.Report())
	}
	r.run(90 * time.Second)
	b, err := os.ReadFile(r.StateFile)
	if err != nil {
		t.Fatal(err)
	}
	var v19 struct { // les champs de la V19, tels quels
		Boot   string    `json:"boot"`
		Up     float64   `json:"up"`
		Codec  string    `json:"codec"`
		Argv   []string  `json:"argv,omitempty"`
		Env    []string  `json:"env,omitempty"`
		Starts []float64 `json:"starts,omitempty"`
	}
	if err := json.Unmarshal(b, &v19); err != nil || v19.Codec != "h265" || len(v19.Argv) != 4 || len(v19.Starts) != 2 {
		t.Errorf("fichier de la V20 relu par la V19 : %+v (%v)\n%s", v19, err, b)
	}
}

// G-14 : ce qui n'appartient qu'à une session SSH ou à un terminal n'est ni gardé, ni écrit, ni rejoué ; le reste l'est,
// une bibliothèque préchargée comprise. Le fichier laissé par la V19 est filtré aussi.
func TestEnvironnementDeSessionPasGarde(t *testing.T) {
	bon := []string{"PATH=/bin", "HOME=/root", "LD_PRELOAD=/data/shim.so", "TZ=Europe/Paris", "PWDX=1"}
	session := []string{"SSH_CONNECTION=192.0.2.10 5000 192.0.2.20 22", "SSH_PUBKEYINFO=nom@poste", "SSH_CLIENT=x", "PWD=/tmp", "OLDPWD=/", "SHLVL=1", "_=/usr/bin/setsid", "TERM=xterm", "MAIL=/var/mail/root", "TMUX=/tmp/t", "TMUX_PANE=%0", "STY=1.x", "DISPLAY=:0"}
	argv := []string{"/usr/bin/hlcamd", "--use-h265"}
	verifie := func(quoi string, env []string) {
		t.Helper()
		if !slices.Equal(env, bon) {
			t.Errorf("%s : %q", quoi, env)
		}
	}
	r := newRig(t, "h265")
	r.proc(77, "hlcamd", argv, append(slices.Clone(session), bon...))
	r.run(time.Minute)
	b, _ := os.ReadFile(r.StateFile)
	if len(b) == 0 || strings.Contains(string(b), "SSH_") {
		t.Errorf("fichier d'état : %s", b)
	}
	r.kill(77)
	r.run(80 * time.Second)
	if len(r.envs) != 1 {
		t.Fatalf("%d relances", len(r.envs))
	}
	verifie("relancé", r.envs[0])

	r = newRig(t, "h265")
	st, _ := json.Marshal(keeperState{Up: 500, Codec: "h265", Argv: argv, Env: append(slices.Clone(session), bon...)})
	r.write(r.StateFile, string(st))
	r.run(80 * time.Second)
	if len(r.envs) != 1 {
		t.Fatalf("fichier de la V19 : %d relances", len(r.envs))
	}
	verifie("relancé d'après le fichier de la V19", r.envs[0])
}

// RC-04 : boot.sh illisible le temps d'une copie : rien n'est écrit au journal, et le repli se fait au regard suivant.
func TestBootShEnCoursDeCopie(t *testing.T) {
	r, journal := journalRig(t, "h265")
	lectures := 0
	r.FallbackOK = func() bool { lectures++; return lectures > 1 }
	r.run(80 * time.Second)
	if len(r.argv) != 1 || strings.Contains(journal.String(), "not started again") {
		t.Errorf("%d relances, journal : %s", len(r.argv), journal)
	}
	r, journal = journalRig(t, "h265")
	r.FallbackOK = func() bool { return false }
	r.run(5 * time.Minute)
	if n := strings.Count(journal.String(), "not started again: no command line"); len(r.argv) != 0 || n != 1 {
		t.Errorf("boot.sh personnel : %d relances, dit %d fois", len(r.argv), n)
	}
}

// E1-14 : une relance par le gardien se lit aussi dans le journal de hlcamd, comme celle de boot.sh.
func TestRelanceEcriteDansLeJournalDeHlcamd(t *testing.T) {
	r := newRig(t, "h265")
	r.run(80 * time.Second)
	if len(r.argv) != 1 {
		t.Fatalf("%d relances", len(r.argv))
	}
	b, _ := os.ReadFile(r.LogFile)
	if !strings.HasPrefix(string(b), "[openqiarad] hlcamd: ") || !strings.Contains(string(b), "--use-h265") || strings.Contains(string(b), "02:00") || strings.Contains(string(b), "EU") {
		t.Errorf("journal : %q", b)
	}
}
