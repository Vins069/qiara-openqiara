package camera

// Revue V19 (lot A), E1-16 : ce qui manquait à la couverture du gardien de
// hlcamd et des ordres qu'il reçoit. Ces essais passaient déjà avant les
// corrections : ils fixent le comportement.

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Un hlcamd relancé qui donne une image n'est pas arrêté, et le gardien garde
// son budget pour la panne suivante.
func TestControleImagePresente(t *testing.T) {
	r := newRig(t, "h265")
	var vus atomic.Int32
	r.Check = func(context.Context) error { vus.Add(1); return nil }
	r.run(80 * time.Second)
	wait(t, "Check non appelé", func() bool { return vus.Load() == 1 })
	r.run(10 * time.Minute)
	if r.stopped.Load() != 0 || len(r.argv) != 1 {
		t.Fatalf("arrêté %d, relances %d", r.stopped.Load(), len(r.argv))
	}
}

// À l'arrêt du démon (contexte terminé pendant le contrôle d'image), hlcamd
// n'est pas arrêté.
func TestControleArretDuDemon(t *testing.T) {
	r := newRig(t, "h265")
	ctx, cancel := context.WithCancel(context.Background())
	entre := make(chan struct{})
	r.Check = func(c context.Context) error { close(entre); <-c.Done(); return c.Err() }
	for i := 0; i < 8; i++ {
		r.tick(ctx)
		r.clock, r.up = r.clock.Add(r.Every), r.up+r.Every
	}
	<-entre
	cancel()
	time.Sleep(100 * time.Millisecond)
	if r.stopped.Load() != 0 {
		t.Fatal("hlcamd arrêté parce que le démon s'arrêtait")
	}
}

// hlcamd relancé puis mort de lui-même pendant le contrôle : ni arrêt, ni
// drapeau aveugle ; la relance suivante a lieu dans le budget.
func TestControleMortPendantLeControle(t *testing.T) {
	r := newRig(t, "h264")
	var fait atomic.Bool
	r.Check = func(context.Context) error {
		if fait.Swap(true) {
			return nil
		}
		r.kill(501)
		return errors.New("no picture")
	}
	r.run(80 * time.Second)
	wait(t, "Check non appelé", fait.Load)
	time.Sleep(50 * time.Millisecond)
	if r.stopped.Load() != 0 {
		t.Fatal("arrêt demandé pour un hlcamd déjà parti")
	}
	r.run(2 * time.Minute)
	if len(r.argv) != 2 {
		t.Fatalf("relances = %d, attendu 2", len(r.argv))
	}
}

// Uptime illisible : jamais de relance.
func TestControleUptimeIllisible(t *testing.T) {
	r := newRig(t, "h264")
	r.uptime = r.readUptime // pas de fichier uptime dans le faux /proc
	r.run(30 * time.Minute)
	if len(r.argv) != 0 {
		t.Fatal("relance sans connaître l'uptime")
	}
}

// Un hlcamd mourant qui finit par partir : la minute d'absence repart de là.
func TestControleApresUnMourant(t *testing.T) {
	r := newRig(t, "h264")
	r.proc(9, "hlcamd", nil, nil)
	for _, id := range []string{"9", "10"} {
		r.write(filepath.Join(r.Proc, "9", "task", id, "comm"), "hlcamd\n")
	}
	r.run(5 * time.Minute)
	r.kill(9)
	r.run(50 * time.Second)
	if len(r.argv) != 0 {
		t.Fatal("relance moins d'une minute après la fin du mourant")
	}
	r.run(20 * time.Second)
	if len(r.argv) != 1 {
		t.Fatalf("relances = %d", len(r.argv))
	}
}

// Le vrai lancement : session propre, entrée sur /dev/null, répertoire « / »,
// aucun descripteur du démon transmis, environnement exactement celui demandé.
func TestControleLancementReel(t *testing.T) {
	if _, err := os.Stat("/proc/self/fd"); err != nil {
		t.Skip("pas de /proc")
	}
	d := t.TempDir()
	// des descripteurs ouverts dans le « démon », qui ne doivent pas passer
	for i := 0; i < 5; i++ {
		f, err := os.Create(filepath.Join(d, "ouvert"+strconv.Itoa(i)))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
	}
	t.Setenv("DU_DEMON", "oui")
	k := NewHlcamdKeeper("h264", nil, nil, slog.New(slog.DiscardHandler))
	k.LogFile = filepath.Join(d, "log")
	script := `echo "fds=$(ls /proc/$$/fd | tr '\n' ' ')"; echo "sid=$(cut -d' ' -f6 /proc/$$/stat) pid=$$"; echo "in=$(readlink /proc/$$/fd/0)"; echo "env=$(env | sort | tr '\n' ' ')"; echo "pwd=$(pwd)"; echo fin`
	pid, err := k.launch([]string{"/bin/sh", "-c", script}, []string{"A=vu", "PATH=/usr/bin:/bin"})
	if err != nil {
		t.Fatal(err)
	}
	var out string
	for i := 0; i < 300; i++ {
		b, _ := os.ReadFile(k.LogFile)
		if out = string(b); strings.Contains(out, "\nfin\n") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if want := "sid=" + strconv.Itoa(pid) + " pid=" + strconv.Itoa(pid); !strings.Contains(out, want) {
		t.Errorf("pas de session propre : %q (attendu %q)", out, want)
	}
	if !strings.Contains(out, "in=/dev/null") {
		t.Errorf("entrée standard : %q", out)
	}
	if !strings.Contains(out, "pwd=/\n") {
		t.Errorf("répertoire de travail : %q", out)
	}
	for _, l := range strings.Split(out, "\n") {
		// 0, 1, 2, plus celui que le shell ouvre pour lire /proc/$$/fd
		if strings.HasPrefix(l, "fds=") && len(strings.Fields(strings.TrimPrefix(l, "fds="))) > 4 {
			t.Errorf("descripteurs du démon transmis : %q", l)
		}
		if strings.HasPrefix(l, "env=") && (strings.Contains(l, "DU_DEMON=") || strings.Contains(l, "HOME=")) {
			t.Errorf("environnement du démon transmis : %q", l)
		}
	}
	if !strings.Contains(out, "A=vu") {
		t.Errorf("environnement : %q", out)
	}
}

// Un ordre à hlcamd a toujours une échéance (8 s au plus), même si l'appelant
// n'en donne pas : hlcamd qui meurt au milieu ne retient pas le pipeline.
func TestOrdreToujoursBorne(t *testing.T) {
	r := NewHlcamdResumer(func() time.Time { return time.Time{} }, time.Second, 0, slog.New(slog.DiscardHandler))
	var reste time.Duration
	r.run = func(ctx context.Context, _ string) ([]byte, error) {
		if dl, ok := ctx.Deadline(); ok {
			reste = time.Until(dl)
		}
		return nil, nil
	}
	if _, sent, err := r.order(context.Background(), "resume_streams", true); !sent || err != nil {
		t.Fatalf("ordre non envoyé : %v, %v", sent, err)
	}
	if reste <= 0 || reste > busTimeout {
		t.Fatalf("échéance de l'ordre : %s, attendu au plus %s", reste, busTimeout)
	}
}

// Une reprise demandée alors que le cache s'est fermé entre-temps n'est pas
// envoyée, et une pause demandée alors qu'il s'est rouvert non plus.
func TestOrdrePerimeNonEnvoye(t *testing.T) {
	r := NewHlcamdResumer(func() time.Time { return time.Time{} }, time.Second, 0, slog.New(slog.DiscardHandler))
	var envoyes []string
	r.run = func(_ context.Context, m string) ([]byte, error) { envoyes = append(envoyes, m); return nil, nil }
	r.Shutter(context.Background(), false) // cache fermé : pause envoyée
	if _, sent, _ := r.order(context.Background(), "resume_streams", true); sent {
		t.Fatal("reprise envoyée cache fermé")
	}
	if err := r.ForceResume(context.Background()); err == nil {
		t.Fatal("reprise forcée acceptée cache fermé")
	}
	r.Shutter(context.Background(), true) // rouvert : reprise envoyée
	if _, sent, _ := r.order(context.Background(), "pause_streams", false); sent {
		t.Fatal("pause envoyée cache ouvert")
	}
	if strings.Join(envoyes, " ") != "pause_streams resume_streams" {
		t.Fatalf("ordres envoyés : %q", envoyes)
	}
}
