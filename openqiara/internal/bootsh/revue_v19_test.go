package bootsh

// Revue V19 (lot A) : essais de Run et du retour à la main à l'ancien boot.sh
// (constats E1-02 et E1-03 de l'audit du code), et contrôles de ce qui a été
// vérifié sans rien trouver.

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// E1-02 : une erreur qui ne peut pas disparaître (ici, un script embarqué que
// bash -n refuse) ne fait plus tourner Run sans fin : maxFails essais, de plus
// en plus espacés, puis abandon jusqu'au prochain démarrage du démon.
func TestRunAbandonneApresDesErreursQuiDurent(t *testing.T) {
	published(t, "a")
	u, _ := rig(t, "a")
	u.New = []byte("#!/bin/bash\nif true; then\n") // ne passera jamais bash -n
	var essais atomic.Int32
	u.Validated = func() bool { essais.Add(1); return true } // appelé une fois par essai
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	debut := time.Now()
	u.Run(ctx, time.Millisecond, 5*time.Millisecond)
	if ctx.Err() != nil {
		t.Fatalf("Run a tourné jusqu'à la fin du contexte (%d essais) : aucun plafond", essais.Load())
	}
	if n := essais.Load(); n != maxFails {
		t.Fatalf("%d essais, %d attendus", n, maxFails)
	}
	// espacement : 5, 10, 20, 40 et 40 ms entre les six essais, soit 115 ms au moins
	if d := time.Since(debut); d < 115*time.Millisecond {
		t.Fatalf("six essais en %s : l'espacement ne croît pas", d)
	}
	same(t, u.Path, "a")
}

// E1-02 : /data/boot.sh absent (banc, PC, installation hors norme) : rien à
// mettre à jour, Run rend la main au premier essai.
func TestRunRendLaMainSansBootSh(t *testing.T) {
	u, _ := rig(t, "a")
	_ = os.Remove(u.Path)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	u.Run(ctx, time.Millisecond, time.Millisecond)
	if ctx.Err() != nil {
		t.Fatal("Run a tourné jusqu'à la fin du contexte : boot.sh absent n'est jamais tenu pour réglé")
	}
	once(t, u, Custom, false)
}

// E1-02 : l'attente de la validation par QIARA Plus n'est pas une erreur : elle
// garde sa cadence et ne compte pas dans le plafond.
func TestRunAttendLaValidationSansPlafond(t *testing.T) {
	published(t, "a")
	u, ok := rig(t, "a")
	*ok = false
	var essais atomic.Int32
	u.Validated = func() bool { return essais.Add(1) > 3*maxFails }
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	u.Run(ctx, time.Millisecond, time.Millisecond)
	if ctx.Err() != nil {
		t.Fatalf("Run n'a pas attendu la validation (%d essais)", essais.Load())
	}
	same(t, u.Path, string(u.New))
}

// Contrôle : un fichier temporaire laissé par une coupure de courant n'empêche
// pas l'essai suivant, et rien ne reste après.
func TestRestesDUneCoupure(t *testing.T) {
	published(t, "a")
	u, _ := rig(t, "a")
	for _, p := range []string{u.Path + ".v19.tmp", u.Backup + ".tmp"} {
		if err := os.WriteFile(p, []byte("moitié de fich"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	once(t, u, Replaced, false)
	same(t, u.Backup, "a")
}

// Contrôle : boot.sh modifié pendant le contrôle de syntaxe : rien n'est
// remplacé.
func TestModifiePendantLeTravail(t *testing.T) {
	published(t, "a")
	u, _ := rig(t, "a")
	sh := t.TempDir() + "/sh"
	// faux shell : modifie boot.sh pendant « la vérification »
	if err := os.WriteFile(sh, []byte("#!/bin/sh\necho '# retouche' >> "+u.Path+"\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	u.Shell = sh
	once(t, u, NotYet, true)
	same(t, u.Path, "a# retouche\n")
}

// E1-03 : l'utilisateur remet l'ancien boot.sh depuis la copie gardée
// (cp /data/boot.sh.avant-v19 /data/boot.sh) : il n'est plus remplacé de
// nouveau, ni à l'essai suivant ni après une relance du démon. Le témoin
// retiré, le remplacement redevient possible.
func TestUnRetourALaCopieGardeeEstRespecte(t *testing.T) {
	const v18 = "#!/bin/bash\n# v18\n"
	published(t, v18)
	u, _ := rig(t, v18)
	u.Done = filepath.Join(filepath.Dir(u.Path), "boot.sh.pose-v19")
	once(t, u, Replaced, false)
	st, err := os.Stat(u.Done)
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm() != 0o644 {
		t.Fatalf("témoin du remplacement : %v, %v", st, err)
	}
	old, err := os.ReadFile(u.Backup)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(u.Path, old, 0o755); err != nil { // cp boot.sh.avant-v19 boot.sh
		t.Fatal(err)
	}
	once(t, u, Custom, false)
	same(t, u.Path, v18)
	// un démon relancé (autre Updater, mêmes chemins) le respecte aussi
	u2 := *u
	once(t, &u2, Custom, false)
	same(t, u.Path, v18)
	// témoin retiré à la main : la mise à jour de boot.sh est de nouveau permise
	if err := os.Remove(u.Done); err != nil {
		t.Fatal(err)
	}
	once(t, u, Replaced, false)
	same(t, u.Path, string(u.New))
}

// E1-03 : sans témoin (Done vide), le comportement d'avant est gardé.
func TestSansTemoinRienNeChange(t *testing.T) {
	published(t, "a")
	u, _ := rig(t, "a")
	once(t, u, Replaced, false)
	if left, _ := filepath.Glob(filepath.Dir(u.Path) + "/*pose*"); len(left) != 0 {
		t.Fatalf("témoin écrit sans être demandé : %v", left)
	}
}

// E1-03 : la copie de l'ancien script ne peut pas être regardée (erreur autre
// que « absente ») : rien n'est remplacé sans savoir que l'ancien est gardé.
func TestPasDeRemplacementSansSavoirSiLAncienEstGarde(t *testing.T) {
	published(t, "a")
	u, _ := rig(t, "a")
	long := make([]byte, 300) // ENAMETOOLONG : Lstat échoue, et pas par « absent »
	for i := range long {
		long[i] = 'x'
	}
	u.Backup = filepath.Join(filepath.Dir(u.Path), string(long))
	once(t, u, NotYet, true)
	same(t, u.Path, "a")
}

// E1-14 : une panique pendant la mise à jour de boot.sh n'arrête pas le démon
// (passerelle de l'alarme) : Run rend la main, boot.sh reste tel quel.
func TestUnePaniqueNArretePasLeDemon(t *testing.T) {
	published(t, "a")
	u, _ := rig(t, "a")
	u.Validated = func() bool { panic("essai : panique") }
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	u.Run(ctx, time.Millisecond, time.Millisecond)
	if ctx.Err() != nil {
		t.Fatal("Run n'a pas rendu la main")
	}
	same(t, u.Path, "a")
}
