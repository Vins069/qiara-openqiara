package scripts

// S-22 (V20) : le zip du paquet se refait à l'identique. Deux copies du même
// contenu, faites à des heures, avec des droits, un ordre d'écriture, un fuseau
// et une langue différents, doivent donner la même empreinte. Deux points ne se
// voient pas en comparant deux copies faites sur la même machine (un disque ext4
// rend ses fichiers dans le même ordre, l'utilisateur est le même) : le tri des
// noms et l'absence de champs « extra » sont donc lus dans le zip (R7-01).

import (
	"archive/zip"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestZipIdentique(t *testing.T) {
	outil, err := filepath.Abs("../../outils/zip-identique.sh")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(outil); err != nil {
		t.Skip("hors du dépôt complet : ", err)
	}
	if _, err := exec.LookPath("zip"); err != nil {
		t.Skip("commande zip absente")
	}
	const nom = "OpenQIARA-Claude-Vxx"
	contenu := map[string]string{
		"LISEZ-MOI.md": "é", "a.txt": "1", "B.txt": "2", "mettre-a-niveau.sh": "#!/bin/bash\n",
		"camera/boot.sh": "#!/bin/bash\n", "camera/openqiarad-claude-vxx": "\x7fELF", "camera/SHA256SUMS": "x",
		"home-assistant/packages/p.yaml": "k: v\n",
	}
	faire := func(mode os.FileMode, heure time.Time, envers bool, env ...string) []byte {
		t.Helper()
		d := t.TempDir()
		noms := make([]string, 0, len(contenu))
		for n := range contenu {
			noms = append(noms, n)
		}
		sort.Strings(noms)
		if envers {
			sort.Sort(sort.Reverse(sort.StringSlice(noms)))
		}
		for _, n := range noms {
			f := filepath.Join(d, nom, n)
			if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(f, []byte(contenu[n]), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(f, mode); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(f, heure, heure); err != nil {
				t.Fatal(err)
			}
		}
		sortie := filepath.Join(d, "s.zip")
		c := exec.Command("sh", outil, filepath.Join(d, nom), "2026-12-25", sortie)
		c.Env = append(os.Environ(), env...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v : %s", err, out)
		}
		b, err := os.ReadFile(sortie)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	// une langue qui trie autrement que C : « a » avant « B »
	const langue = "fr_FR.UTF-8"
	tri := exec.Command("sort")
	tri.Env = append(os.Environ(), "LC_ALL="+langue)
	tri.Stdin = strings.NewReader("B\na\n")
	if out, err := tri.Output(); err != nil || string(out) != "a\nB\n" {
		t.Logf("langue %s absente de cette machine : l'essai ne prouve rien sur la langue du tri", langue)
	}
	a := faire(0o644, time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC), false, "TZ=UTC", "LC_ALL=C")
	for nomEssai, b := range map[string][]byte{
		"une autre heure":           faire(0o644, time.Date(2027, 1, 5, 23, 59, 0, 0, time.UTC), false, "TZ=UTC", "LC_ALL=C"),
		"d'autres droits":           faire(0o777, time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC), false, "TZ=UTC", "LC_ALL=C"),
		"un autre ordre d'écriture": faire(0o644, time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC), true, "TZ=UTC", "LC_ALL=C"),
		"fuseau, langue, ZIPOPT":    faire(0o644, time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC), false, "TZ=Asia/Tokyo", "LC_ALL="+langue, "ZIPOPT=-1"),
	} {
		if !bytes.Equal(a, b) {
			t.Errorf("zip différent avec %s", nomEssai)
		}
	}
	z, err := zip.NewReader(bytes.NewReader(a), int64(len(a)))
	if err != nil {
		t.Fatal(err)
	}
	droits := map[string]os.FileMode{}
	var ordre []string
	for _, f := range z.File {
		ordre = append(ordre, strings.TrimSuffix(f.Name, "/"))
		if len(f.Extra) != 0 { // zip sans -X : numéros de l'utilisateur et du groupe
			t.Errorf("%s : %d octets de champs « extra » dans le zip", f.Name, len(f.Extra))
		}
		droits[f.Name] = f.Mode().Perm()
		if d := f.Modified.UTC().Format("2006-01-02 15:04"); d != "2026-12-25 00:00" {
			t.Errorf("%s daté %s dans le zip", f.Name, d)
		}
	}
	if !sort.StringsAreSorted(ordre) {
		t.Errorf("fichiers non triés dans le zip : %q", ordre)
	}
	for n, m := range map[string]os.FileMode{"/": 0o755, "/a.txt": 0o644, "/mettre-a-niveau.sh": 0o755, "/camera/openqiarad-claude-vxx": 0o755, "/camera/SHA256SUMS": 0o644} {
		if droits[nom+n] != m {
			t.Errorf("%s : droits %o, attendu %o", n, droits[nom+n], m)
		}
	}
	if len(droits) != len(contenu)+4 { // les fichiers, et quatre dossiers
		t.Errorf("%d entrées dans le zip, attendu %d", len(droits), len(contenu)+4)
	}
}
