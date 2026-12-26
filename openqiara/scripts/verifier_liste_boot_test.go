package scripts

// R7-03 (V20) : outils/verifier-paquet.sh compare le boot.sh du paquet à la
// liste bootsh.Published. Il est admis absent de la liste, ou sous la version
// la plus récente ; sous une plus ancienne, c'est un vieux script revenu par
// erreur. Une étiquette que le vérificateur ne sait pas lire est un écart : il
// ne doit jamais répondre « pas listé » ou « la plus récente » sans l'avoir lue.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerificateurListeDesBootSh(t *testing.T) {
	outil, err := filepath.Abs("../../outils/verifier-paquet.sh")
	if err != nil {
		t.Fatal(err)
	}
	paquet, err := filepath.Abs("../../paquet/" + nomPaquet + ".zip")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{outil, paquet} {
		if _, err := os.Stat(f); err != nil {
			t.Skip("hors du dépôt complet : ", err)
		}
	}
	if _, err := exec.LookPath("unzip"); err != nil {
		t.Skip("commande unzip absente")
	}
	boot, err := os.ReadFile("camera_boot.sh") // celui du paquet : TestPaquetAJour le contrôle
	if err != nil {
		t.Fatal(err)
	}
	s := sha256.Sum256(boot)
	ici, autre := hex.EncodeToString(s[:]), strings.Repeat("a", 64)
	type ligne struct{ empreinte, version string }
	for _, c := range []struct {
		nom     string
		liste   []ligne
		accepte bool
		dit     string
	}{
		{"absent de la liste", []ligne{{autre, "V18"}}, true, "n'est pas liste"},
		{"sous la plus récente", []ligne{{autre, "V18"}, {ici, "V19"}}, true, "la plus recente"},
		{"sous une plus ancienne", []ligne{{ici, "V18"}, {autre, "V19"}}, false, "plus recent (V19)"},
		{"étiquette « V19 bis »", []ligne{{autre, "V18"}, {ici, "V19 bis"}}, false, "illisible"},
		{"étiquette « v19 »", []ligne{{autre, "V18"}, {ici, "v19"}}, false, "illisible"},
		{"étiquette illisible d'un autre script", []ligne{{ici, "V18"}, {autre, "v19"}}, false, "illisible"},
		{"liste vide", nil, false, "illisible"},
	} {
		t.Run(c.nom, func(t *testing.T) {
			d := t.TempDir() // un dépôt réduit à cette liste : les autres contrôles du vérificateur ne comptent pas ici
			f := filepath.Join(d, "openqiara/internal/bootsh/bootsh.go")
			if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
				t.Fatal(err)
			}
			src := "var Published = map[string]string{\n"
			for _, l := range c.liste {
				src += fmt.Sprintf("\t%q: %q,\n", l.empreinte, l.version)
			}
			if err := os.WriteFile(f, []byte(src+"}\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			out, _ := exec.Command("sh", outil, d, paquet).CombinedOutput()
			var lues []string
			for _, l := range strings.Split(string(out), "\n") {
				if strings.Contains(l, "bootsh.Published") {
					lues = append(lues, strings.TrimSpace(l))
				}
			}
			if len(lues) != 1 || strings.HasPrefix(lues[0], "ok ") != c.accepte || !strings.Contains(lues[0], c.dit) {
				t.Errorf("accepté attendu : %v, avec « %s » ; lu : %q", c.accepte, c.dit, lues)
			}
		})
	}
}
