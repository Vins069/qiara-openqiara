package camera

// Revue V19 (lot A) : essais du gardien de hlcamd pour les constats E1-04 à
// E1-08 de l'audit du code, et contrôles de ce qui a été vérifié sans rien
// trouver (E1-16).

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// E1-04 : le drapeau « aveugle » ne sert qu'à la panne qui l'a levé. Si un
// autre hlcamd arrive avant la minute d'absence (script, main de
// l'utilisateur) et tourne bien, le drapeau tombe : des heures plus tard, une
// autre panne est réparée par une relance, sans heure d'interdiction.
func TestDrapeauAveuglePerime(t *testing.T) {
	r := newRig(t, "h265")
	r.Check = func(context.Context) error { return errors.New("no picture") }
	r.run(80 * time.Second) // absent : relancé (501), sans image : arrêté
	wait(t, "le hlcamd aveugle n'a pas été arrêté", func() bool { return r.stopped.Load() == 501 })
	r.run(20 * time.Second) // moins que AbsentFor : drapeau pas encore consommé
	// quelqu'un d'autre le relance, et il marche
	r.proc(900, "hlcamd", []string{"/usr/bin/hlcamd", "--use-h265"}, nil)
	r.run(5 * time.Hour)
	if len(r.argv) != 1 {
		t.Fatalf("relances = %d pendant que hlcamd tournait", len(r.argv))
	}
	r.kill(900) // cinq heures plus tard, une autre panne
	r.run(3 * time.Minute)
	if len(r.argv) != 2 {
		t.Fatalf("relances = %d : la panne de 5 h plus tard n'est pas réparée (drapeau aveugle périmé, une heure d'interdiction)", len(r.argv))
	}
}

// E1-05 : un hlcamd aveugle qui ne meurt pas au SIGTERM n'est plus laissé en
// place (le surveillant, qui ne voit que la présence du processus, ne
// redémarrerait jamais la caméra) : passé le délai, il est tué, une seule
// fois, et rien n'est relancé derrière.
func TestAveugleSourdAuSIGTERM(t *testing.T) {
	r := newRig(t, "h265")
	var term, kill atomic.Int32
	r.signal = func(pid int, sig syscall.Signal) error {
		switch sig {
		case syscall.SIGKILL:
			kill.Add(1)
			r.kill(pid)
		case syscall.SIGTERM:
			term.Add(1) // envoyé, mais le processus reste
		default:
			t.Errorf("signal inattendu %v", sig)
		}
		if pid != 501 {
			t.Errorf("signal envoyé à %d, pas au hlcamd relancé ici", pid)
		}
		return nil
	}
	r.Check = func(context.Context) error { return errors.New("no picture") }
	r.run(80 * time.Second)
	wait(t, "pas d'arrêt demandé", func() bool { return term.Load() == 1 })
	wait(t, "hlcamd aveugle et sourd au SIGTERM laissé en place", func() bool { return kill.Load() == 1 })
	r.run(30 * time.Minute)
	if len(r.argv) != 1 || term.Load() != 1 || kill.Load() != 1 {
		t.Fatalf("relances = %d, SIGTERM = %d, SIGKILL = %d après un aveugle", len(r.argv), term.Load(), kill.Load())
	}
}

// E1-05 : un hlcamd aveugle qui obéit au SIGTERM n'est pas tué.
func TestAveugleQuiObeitNEstPasTue(t *testing.T) {
	r := newRig(t, "h265")
	var kill atomic.Int32
	r.signal = func(pid int, sig syscall.Signal) error {
		if sig == syscall.SIGKILL {
			kill.Add(1)
		}
		r.stopped.Store(int32(pid))
		r.kill(pid)
		return nil
	}
	r.Check = func(context.Context) error { return errors.New("no picture") }
	r.run(80 * time.Second)
	wait(t, "pas d'arrêt demandé", func() bool { return r.stopped.Load() == 501 })
	time.Sleep(10 * r.Grace)
	if kill.Load() != 0 {
		t.Fatal("SIGKILL envoyé à un hlcamd déjà parti")
	}
}

// E1-05 : à l'arrêt du démon pendant le délai de grâce, personne n'est tué.
func TestPasDeSIGKILLALArretDuDemon(t *testing.T) {
	r := newRig(t, "h265")
	r.Grace = time.Hour
	var term, kill atomic.Int32
	r.signal = func(_ int, sig syscall.Signal) error {
		if sig == syscall.SIGKILL {
			kill.Add(1)
		} else {
			term.Add(1)
		}
		return nil
	}
	r.Check = func(context.Context) error { return errors.New("no picture") }
	ctx, cancel := context.WithCancel(context.Background())
	for i := 0; i < 8; i++ {
		r.tick(ctx)
		r.clock, r.up = r.clock.Add(r.Every), r.up+r.Every
	}
	wait(t, "pas d'arrêt demandé", func() bool { return term.Load() == 1 })
	cancel()
	time.Sleep(100 * time.Millisecond)
	if kill.Load() != 0 {
		t.Fatal("SIGKILL envoyé alors que le démon s'arrêtait")
	}
}

// E1-08 : la pause à la main (/tmp/hlcamd.arret) laisse une trace au journal,
// une seule par pause, et sa fin aussi.
func TestLaPauseLaisseUneTrace(t *testing.T) {
	r := newRig(t, "h264")
	var journal bytes.Buffer
	r.Log = slog.New(slog.NewTextHandler(&journal, nil))
	lignes := func() int { return strings.Count(journal.String(), "paused by hand") }
	r.write(r.PauseFile, "")
	r.run(10 * time.Minute)
	if len(r.argv) != 0 {
		t.Fatal("relancé pendant la pause")
	}
	if lignes() != 1 || !strings.Contains(journal.String(), r.PauseFile) {
		t.Fatalf("%d ligne(s) de pause au journal, 1 attendue avec le nom du fichier :\n%s", lignes(), journal.String())
	}
	_ = os.Remove(r.PauseFile)
	r.run(10 * time.Second)
	if len(r.argv) != 1 || !strings.Contains(journal.String(), "pause is over") {
		t.Fatalf("fin de pause : relances = %d\n%s", len(r.argv), journal.String())
	}
	// une seconde pause, plus tard : une nouvelle ligne
	r.write(r.PauseFile, "")
	r.kill(501)
	r.run(5 * time.Minute)
	if len(r.argv) != 1 || lignes() != 2 {
		t.Fatalf("seconde pause : relances = %d, lignes = %d", len(r.argv), lignes())
	}
	// pause gardée, hlcamd relancé à la main puis de nouveau parti : redit
	r.proc(900, "hlcamd", []string{"/usr/bin/hlcamd", "--use-h264"}, nil)
	r.run(time.Minute)
	r.kill(900)
	r.run(5 * time.Minute)
	if len(r.argv) != 1 || lignes() != 3 {
		t.Fatalf("absence suivante sous la même pause : relances = %d, lignes = %d", len(r.argv), lignes())
	}
}

// E1-06 : sans ligne de commande retenue, hlcamd reçoit l'environnement relevé
// sur une caméra en service (hlcamd lancé à la main par setsid, en H.265) : ni
// fuseau ni chemin de bibliothèques, et rien de l'environnement du démon
// (réglages Go et QIARA Plus du lanceur).
func TestEnvironnementDeRepli(t *testing.T) {
	r := newRig(t, "h265")
	t.Setenv("GOGC", "50")
	t.Setenv("QP_RUN", "/tmp/qp")
	t.Setenv("LD_PRELOAD", "/data/x.so")
	r.run(80 * time.Second) // jamais vu tourner : relance de repli
	if len(r.envs) != 1 {
		t.Fatalf("relances = %d", len(r.envs))
	}
	want := []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "HOME=/root", "USER=root", "LOGNAME=root", "SHELL=/bin/bash"}
	if !slices.Equal(r.envs[0], want) {
		t.Fatalf("environnement de repli\n   reçu %q\nattendu %q", r.envs[0], want)
	}
}

// relanceDuDemon rend un gardien neuf sur la même caméra : même /proc, mêmes
// fichiers, horloge qui continue. C'est ce que voit le démon relancé (mise à
// jour signée, relance par le surveillant).
func (r *keeperRig) relanceDuDemon() *keeperRig {
	n := newRig(r.t, r.Codec)
	n.Proc, n.EUPIDFile, n.MACFile, n.PauseFile, n.StateFile = r.Proc, r.EUPIDFile, r.MACFile, r.PauseFile, r.StateFile
	n.clock, n.up, n.next = r.clock.Add(time.Second), r.up+time.Second, r.next
	return n
}

// E1-07 (réglages) : hlcamd tombe, puis le démon est relancé avant la minute
// d'absence. Le nouveau démon relance hlcamd avec la ligne de commande et
// l'environnement que le précédent avait retenus (options et bibliothèque d'un
// post_boot.sh), pas avec les options de repli.
func TestLeGardienSeSouvientApresUneRelanceDuDemon(t *testing.T) {
	r := newRig(t, "h265")
	argv := []string{"/usr/bin/hlcamd", "-d", "75", "--use-h265", "--1080p-bitrate", "2500000", "--gop-denum", "1"}
	env := []string{"LD_PRELOAD=/data/qshim/x.so", "PATH=/bin"}
	r.proc(77, "hlcamd", argv, env)
	r.run(time.Minute)
	r.kill(77)
	r.run(20 * time.Second) // parti depuis moins d'une minute : pas encore relancé
	if len(r.argv) != 0 {
		t.Fatal("relancé trop tôt")
	}
	n := r.relanceDuDemon()
	n.run(50 * time.Second)
	if len(n.argv) != 0 {
		t.Fatal("le démon relancé a relancé hlcamd avant une minute d'absence constatée par lui")
	}
	n.run(30 * time.Second)
	if len(n.argv) != 1 || !slices.Equal(n.argv[0], argv) || !slices.Equal(n.envs[0], env) {
		t.Fatalf("relance après celle du démon\n   reçu %q %q\nattendu %q %q", n.argv, n.envs, argv, env)
	}
	if st, err := os.Lstat(r.StateFile); err != nil || !st.Mode().IsRegular() || st.Mode().Perm() != 0o600 {
		t.Fatalf("fichier d'état : %v, %v", st, err)
	}
	if left, _ := filepath.Glob(r.StateFile + ".*"); len(left) != 0 {
		t.Fatalf("restes : %v", left)
	}
}

// E1-07 (budget) : les relances comptent d'un démarrage du démon à l'autre :
// trois par heure en tout, pas trois par démarrage du démon.
func TestLeBudgetSurvitALaRelanceDuDemon(t *testing.T) {
	r := newRig(t, "h264")
	r.die = true
	r.run(30 * time.Minute)
	if len(r.argv) != 3 {
		t.Fatalf("relances = %d, 3 attendues", len(r.argv))
	}
	n := r.relanceDuDemon()
	n.die = true
	n.run(25 * time.Minute)
	if len(n.argv) != 0 {
		t.Fatalf("%d relance(s) de plus après celle du démon : le budget est reparti de zéro", len(n.argv))
	}
	n.run(40 * time.Minute) // la fenêtre d'une heure passée : de nouveau permis
	if len(n.argv) == 0 || len(n.argv) > 3 {
		t.Fatalf("relances = %d une fois la fenêtre passée", len(n.argv))
	}
}

// E1-07 (budget) : après un hlcamd aveugle, l'heure sans relance tient aussi
// d'un démarrage du démon à l'autre.
func TestLAveugleSurvitALaRelanceDuDemon(t *testing.T) {
	r := newRig(t, "h265")
	r.Check = func(context.Context) error { return errors.New("no picture") }
	r.run(80 * time.Second)
	wait(t, "le hlcamd aveugle n'a pas été arrêté", func() bool { return r.stopped.Load() == 501 })
	r.run(90 * time.Second) // l'absence est constatée : drapeau consommé, noté
	n := r.relanceDuDemon()
	n.run(50 * time.Minute)
	if len(n.argv) != 0 {
		t.Fatalf("%d relance(s) après un aveugle et une relance du démon", len(n.argv))
	}
}

// E1-07 : un fichier d'état qui n'est pas celui de ce démarrage de la caméra,
// pas celui de ce codec, pas un fichier ordinaire à nous, ou abîmé, est
// ignoré : la relance de repli sert, comme sans fichier.
func TestFichierDEtatDouteuxIgnore(t *testing.T) {
	const bon = `{"boot":"B1","up":500,"codec":"h265","argv":["/usr/bin/hlcamd","--use-h265","--gop-denum","7"],"starts":[590,595,598]}`
	for _, tc := range []struct {
		nom     string
		prepare func(r *keeperRig)
	}{
		{"autre démarrage de la caméra", func(r *keeperRig) {
			r.write(filepath.Join(r.Proc, "sys/kernel/random/boot_id"), "B2\n")
			r.write(r.StateFile, bon)
		}},
		{"enregistré plus tard que l'uptime", func(r *keeperRig) {
			r.write(r.StateFile, strings.Replace(bon, `"up":500`, `"up":999999`, 1))
		}},
		{"autre codec", func(r *keeperRig) { r.write(r.StateFile, strings.Replace(bon, `"codec":"h265"`, `"codec":"h264"`, 1)) }},
		{"abîmé", func(r *keeperRig) { r.write(r.StateFile, bon[:40]) }},
		{"trop gros", func(r *keeperRig) { r.write(r.StateFile, bon+strings.Repeat(" ", 70000)) }},
		{"lien", func(r *keeperRig) {
			r.write(r.StateFile+".vrai", bon)
			if err := os.Symlink(r.StateFile+".vrai", r.StateFile); err != nil {
				t.Fatal(err)
			}
		}},
		{"modifiable par d'autres", func(r *keeperRig) {
			r.write(r.StateFile, bon)
			if err := os.Chmod(r.StateFile, 0o666); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.nom, func(t *testing.T) {
			r := newRig(t, "h265")
			r.write(filepath.Join(r.Proc, "sys/kernel/random/boot_id"), "B1\n")
			tc.prepare(r)
			r.run(80 * time.Second)
			if len(r.argv) != 1 || slices.Contains(r.argv[0], "--gop-denum") || !slices.Contains(r.argv[0], "--iv-detection") {
				t.Fatalf("relances %q : le fichier douteux a servi", r.argv)
			}
		})
	}
	// le même fichier, sain : il sert (ligne de commande reprise, budget déjà dépensé)
	r := newRig(t, "h265")
	r.write(filepath.Join(r.Proc, "sys/kernel/random/boot_id"), "B1\n")
	r.write(r.StateFile, bon)
	if err := os.Chmod(r.StateFile, 0o600); err != nil {
		t.Fatal(err)
	}
	r.run(10 * time.Minute)
	if len(r.argv) != 0 {
		t.Fatalf("relances %q malgré trois relances notées dans l'heure", r.argv)
	}
	r.run(55 * time.Minute)
	if len(r.argv) == 0 || !slices.Contains(r.argv[0], "--gop-denum") {
		t.Fatalf("relances %q : la ligne de commande notée n'a pas servi", r.argv)
	}
}

// E1-07 : une ligne de commande notée dans un autre codec que celui servi ne
// sert jamais (même règle que pour un hlcamd vu en marche).
func TestFichierDEtatJamaisUnAutreCodec(t *testing.T) {
	r := newRig(t, "h265")
	r.write(r.StateFile, `{"boot":"","up":1,"codec":"h265","argv":["/usr/bin/hlcamd","--use-h264"]}`)
	_ = os.Chmod(r.StateFile, 0o600)
	r.run(80 * time.Second)
	if len(r.argv) != 1 || lastCodec(r.argv[0]) != "h265" {
		t.Fatalf("relances %q", r.argv)
	}
}

// E1-14 : une panique dans une tâche du gardien (ici, le contrôle d'image) ne
// fait pas tomber le démon, qui est aussi la passerelle de l'alarme : elle est
// dite au journal et la tâche est abandonnée.
func TestUnePaniqueDuControleNArretePasLeDemon(t *testing.T) {
	r := newRig(t, "h265")
	var journal lockedBuffer
	r.Log = slog.New(slog.NewTextHandler(&journal, nil))
	r.Check = func(context.Context) error { panic("essai : panique dans le contrôle d'image") }
	r.run(80 * time.Second)
	wait(t, "panique non dite au journal", func() bool { return strings.Contains(journal.String(), "abandoned after a panic") })
	r.run(time.Minute) // le gardien continue
}

// E1-14 : une panique dans la boucle du gardien l'arrête, lui seul.
func TestUnePaniqueDuGardienNArretePasLeDemon(t *testing.T) {
	r := newRig(t, "h265")
	var journal lockedBuffer
	r.Log = slog.New(slog.NewTextHandler(&journal, nil))
	r.Bin = "/bin/sh" // Run ne fait rien sans le binaire
	r.Every = time.Millisecond
	r.uptime = func() time.Duration { panic("essai : panique dans la boucle") }
	fini := make(chan struct{})
	go func() { r.Run(context.Background()); close(fini) }()
	select {
	case <-fini:
	case <-time.After(5 * time.Second):
		t.Fatal("Run n'a pas rendu la main après une panique")
	}
	if !strings.Contains(journal.String(), "abandoned after a panic") {
		t.Fatalf("panique non dite au journal : %s", journal.String())
	}
}

// lockedBuffer : un journal écrit par plusieurs tâches.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// E1-14 : un fbxbusctl qui rend la main en laissant un enfant tenir sa sortie
// ne retient plus l'ordre (et le verrou des ordres) au-delà de 2 s.
func TestOrdreNonRetenuParUnEnfantDeFbxbusctl(t *testing.T) {
	d := t.TempDir()
	faux := "#!/bin/sh\n(sleep 20) &\nexit 0\n" // l'enfant hérite de la sortie et la garde ouverte
	if err := os.WriteFile(filepath.Join(d, "fbxbusctl"), []byte(faux), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", d+":"+os.Getenv("PATH"))
	r := NewHlcamdResumer(func() time.Time { return time.Time{} }, time.Second, 0, slog.New(slog.DiscardHandler))
	debut := time.Now()
	_, sent, _ := r.order(context.Background(), "resume_streams", true)
	if d := time.Since(debut); !sent || d > 6*time.Second {
		t.Fatalf("ordre envoyé=%v, rendu après %s : retenu par l'enfant de fbxbusctl", sent, d)
	}
}
