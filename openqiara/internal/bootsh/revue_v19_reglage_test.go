package bootsh

// Revue V19 (lot B), constat E2-03 : le remplacement automatique de boot.sh
// est un réglage. Coupé : rien n'est écrit, pas même une copie ; une ligne au
// journal dit comment installer le script. Activé : exactement comme avant.

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"
)

// empreinte du dossier : nom, type, taille, numéro d'inode, dates de
// modification et de changement de chaque entrée, et celles du dossier
// lui-même. Toute création, écriture, suppression ou renommage la change.
func empreinteDossier(t *testing.T, dir string) string {
	t.Helper()
	var l []string
	une := func(p string) {
		var st syscall.Stat_t
		if err := syscall.Lstat(p, &st); err != nil {
			t.Fatal(err)
		}
		b := ""
		if st.Mode&syscall.S_IFMT == syscall.S_IFREG {
			c, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			b = sum(c)
		}
		l = append(l, fmt.Sprintf("%s mode=%o taille=%d inode=%d mtime=%d.%d ctime=%d.%d %s",
			filepath.Base(p), st.Mode, st.Size, st.Ino, st.Mtim.Sec, st.Mtim.Nsec, st.Ctim.Sec, st.Ctim.Nsec, b))
	}
	une(dir)
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		une(filepath.Join(dir, e.Name()))
	}
	sort.Strings(l[1:])
	return strings.Join(l, "\n")
}

// Réglage coupé : un boot.sh publié reconnu, version validée, de la place :
// tout ce qu'il faut pour remplacer. Rien n'est écrit, ni au premier regard ni
// aux suivants, et le journal dit une fois quoi faire.
func TestReglageCoupeAucuneEcriture(t *testing.T) {
	const v18 = "#!/bin/bash\n# v18\n"
	published(t, v18)
	u, _ := rig(t, v18)
	dir := filepath.Dir(u.Path)
	u.Done = filepath.Join(dir, "boot.sh.pose-v19")
	u.Enabled = func() bool { return false }
	var journal bytes.Buffer
	u.Log = slog.New(slog.NewTextHandler(&journal, nil))
	time.Sleep(20 * time.Millisecond) // une écriture ultérieure aurait une autre date
	avant := empreinteDossier(t, dir)
	for range 3 {
		once(t, u, Held, false)
	}
	if apres := empreinteDossier(t, dir); apres != avant {
		t.Fatalf("réglage coupé, le dossier a changé :\navant\n%s\naprès\n%s", avant, apres)
	}
	same(t, u.Path, v18)
	for _, p := range []string{u.Backup, u.Done, u.Path + ".v19.tmp", u.Backup + ".tmp"} {
		if _, err := os.Lstat(p); err == nil {
			t.Errorf("%s créé alors que le réglage est coupé", p)
		}
	}
	j := journal.String()
	if n := strings.Count(j, "level="); n != 1 {
		t.Errorf("%d lignes au journal pour trois regards, 1 attendue :\n%s", n, j)
	}
	for _, mot := range []string{"plus récent", "Script de démarrage", "5b", "en_place=essai"} {
		if !strings.Contains(j, mot) {
			t.Errorf("journal sans %q : %s", mot, j)
		}
	}
	if u.State() != "disponible" {
		t.Errorf("état %q", u.State())
	}
}

// Réglage coupé, la tâche de fond continue de regarder (le réglage peut être
// activé par la page) sans jamais rien écrire ; activé, elle remplace au regard
// suivant, comme avant.
func TestReglageActiveEnCoursDeRoute(t *testing.T) {
	const v18 = "#!/bin/bash\n# v18\n"
	published(t, v18)
	u, _ := rig(t, v18)
	dir := filepath.Dir(u.Path)
	on := make(chan struct{})
	regards := 0
	u.Enabled = func() bool {
		regards++
		select {
		case <-on:
			return true
		default:
			return false
		}
	}
	avant := empreinteDossier(t, dir)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	fini := make(chan struct{})
	go func() { u.Run(ctx, time.Millisecond, 2*time.Millisecond); close(fini) }()
	time.Sleep(150 * time.Millisecond)
	select {
	case <-fini:
		t.Fatal("réglage coupé : la tâche s'est arrêtée, le réglage ne pourrait plus être activé sans relance")
	default:
	}
	if apres := empreinteDossier(t, dir); apres != avant {
		t.Fatalf("réglage coupé, le dossier a changé pendant l'attente :\n%s\n%s", avant, apres)
	}
	close(on)
	select {
	case <-fini:
	case <-ctx.Done():
		t.Fatal("réglage activé : boot.sh non remplacé")
	}
	if regards < 10 {
		t.Errorf("%d regards seulement en 150 ms : la tâche n'a pas gardé sa cadence", regards)
	}
	same(t, u.Path, string(u.New))
	same(t, u.Backup, v18)
	if u.State() != "remplace" {
		t.Errorf("état %q", u.State())
	}
}

// Les cas où rien n'est à faire ne dépendent pas du réglage : script
// personnel, lien, script déjà à jour, script remis à la main, version pas
// encore validée. Même résultat et aucune écriture, réglage coupé ou activé.
func TestReglageSansEffetHorsRemplacement(t *testing.T) {
	const v18 = "#!/bin/bash\n# v18\n"
	published(t, v18)
	cas := []struct {
		nom     string
		prepare func(u *Updater, valide *bool)
		veut    Result
		etat    string
	}{
		{"script personnel", func(u *Updater, _ *bool) { _ = os.WriteFile(u.Path, []byte("#!/bin/bash\n# le mien\n"), 0o755) }, Custom, "personnel"},
		{"lien", func(u *Updater, _ *bool) {
			_ = os.Rename(u.Path, u.Path+".vrai")
			_ = os.Symlink(u.Path+".vrai", u.Path)
		}, Custom, "personnel"},
		{"déjà à jour", func(u *Updater, _ *bool) { _ = os.WriteFile(u.Path, u.New, 0o755) }, Current, "a-jour"},
		{"remis à la main", func(u *Updater, _ *bool) { _ = os.WriteFile(u.Done, []byte("x\n"), 0o644) }, Custom, "personnel"},
		{"pas encore validée", func(_ *Updater, valide *bool) { *valide = false }, NotYet, "attente"},
		{"absent", func(u *Updater, _ *bool) { _ = os.Remove(u.Path) }, Custom, "personnel"},
	}
	for _, c := range cas {
		for _, regle := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/reglage=%v", c.nom, regle), func(t *testing.T) {
				u, valide := rig(t, v18)
				dir := filepath.Dir(u.Path)
				u.Done = filepath.Join(dir, "boot.sh.pose-v19")
				u.Enabled = func() bool { return regle }
				c.prepare(u, valide)
				time.Sleep(10 * time.Millisecond)
				avant := empreinteDossier(t, dir)
				once(t, u, c.veut, false)
				if apres := empreinteDossier(t, dir); apres != avant {
					t.Fatalf("le dossier a changé :\n%s\n%s", avant, apres)
				}
				if u.State() != c.etat {
					t.Errorf("état %q, %q attendu", u.State(), c.etat)
				}
			})
		}
	}
}

// Réglage activé (dit, et non plus sous-entendu) : le remplacement est celui
// d'avant, point par point : copie gardée, témoin, droits, aucun reste, et le
// retour à la main est respecté.
func TestReglageActiveCommeAvant(t *testing.T) {
	const v18 = "#!/bin/bash\n# v18\n"
	published(t, v18)
	for _, dit := range []bool{false, true} { // false : champ Enabled laissé vide, comme avant le réglage
		t.Run(fmt.Sprintf("dit=%v", dit), func(t *testing.T) {
			u, valide := rig(t, v18)
			dir := filepath.Dir(u.Path)
			u.Done = filepath.Join(dir, "boot.sh.pose-v19")
			if dit {
				u.Enabled = func() bool { return true }
			}
			*valide = false
			once(t, u, NotYet, false)
			same(t, u.Path, v18)
			*valide = true
			once(t, u, Replaced, false)
			same(t, u.Path, string(u.New))
			same(t, u.Backup, v18)
			same(t, u.Done, sum(u.New)+"\n")
			if st, _ := os.Stat(u.Path); st.Mode().Perm() != 0o755 {
				t.Fatalf("droits %v", st.Mode())
			}
			es, _ := os.ReadDir(dir)
			if len(es) != 3 {
				t.Fatalf("%d fichiers dans le dossier, 3 attendus (boot.sh, copie gardée, témoin)", len(es))
			}
			once(t, u, Current, false)
			// retour à la main à l'ancien script : respecté
			if err := os.WriteFile(u.Path, []byte(v18), 0o755); err != nil {
				t.Fatal(err)
			}
			once(t, u, Custom, false)
			same(t, u.Path, v18)
		})
	}
}

// Une erreur se voit dans l'état, et la tâche abandonnée ne le fait pas mentir.
func TestEtatApresUneErreur(t *testing.T) {
	published(t, "a")
	u, _ := rig(t, "a")
	if u.State() != "inconnu" {
		t.Errorf("état avant tout regard : %q", u.State())
	}
	u.New = []byte("#!/bin/bash\nif true; then\n")
	once(t, u, NotYet, true)
	if u.State() != "erreur" {
		t.Errorf("état %q", u.State())
	}
}
