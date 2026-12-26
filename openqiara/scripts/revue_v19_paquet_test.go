package scripts

// Revue V19 (lot B), constats E1-01, E2-01 et E3-01 : le paquet versionné
// (paquet/OpenQIARA-Claude-V20.zip) doit contenir le code du dépôt. Un zip
// construit avant les dernières corrections était resté dans la branche : son
// binaire portait déjà le numéro 19 et son boot.sh n'était celui d'aucune
// version. Cet essai interdit de valider un paquet en retard sur les sources.
// Il est sauté tant que le zip n'est pas construit (il l'est en dernier, par
// construire-paquet.sh, qui fait les mêmes contrôles et d'autres).
//
// V20 : le binaire porte le numéro de la version, ou le numéro 0. Un numéro 0
// est une construction d'essai (un numéro ne désigne qu'un seul programme : le
// vrai n'est donné qu'à la fin) ; tout le reste est contrôlé de la même façon,
// et l'essai l'écrit dans son journal.

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// La version du paquet : la même que dans construire-paquet.sh et outils/verifier-paquet.sh.
const (
	numeroVersion = "20"
	nomPaquet     = "OpenQIARA-Claude-V" + numeroVersion
	nomProgramme  = "openqiarad-claude-v" + numeroVersion
)

// numeroSigne rend le numéro de mise à jour signée gravé dans un programme
// (« 20 », « 0 » pour un essai), ou "" s'il n'y en a pas un, et un seul.
func numeroSigne(bin []byte) string {
	n := ""
	for _, m := range regexp.MustCompile(`OQSEQ=([0-9]+);`).FindAllSubmatch(bin, -1) {
		if n != "" && n != string(m[1]) {
			return ""
		}
		n = string(m[1])
	}
	return n
}

func TestPaquetAJour(t *testing.T) {
	const racine, prefixe = "../..", nomPaquet + "/"
	chemin := filepath.Join(racine, "paquet", nomPaquet+".zip")
	brut, err := os.ReadFile(chemin)
	if os.IsNotExist(err) {
		t.Skip("paquet pas encore construit (sh construire-paquet.sh)")
	}
	if err != nil {
		t.Fatal(err)
	}
	// l'empreinte publiée à côté du zip
	if emp, err := os.ReadFile(chemin + ".sha256"); err != nil {
		t.Errorf("empreinte du zip absente : %v", err)
	} else if h := sha256.Sum256(brut); !strings.HasPrefix(string(emp), hex.EncodeToString(h[:])+" ") {
		t.Errorf("le fichier .sha256 ne correspond pas au zip")
	}
	z, err := zip.NewReader(bytes.NewReader(brut), int64(len(brut)))
	if err != nil {
		t.Fatal(err)
	}
	lire := func(nom string) []byte {
		t.Helper()
		f, err := z.Open(prefixe + nom)
		if err != nil {
			t.Fatalf("%s absent du zip : %v", nom, err)
		}
		defer f.Close()
		b, err := io.ReadAll(f)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	court := func(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:6]) }
	// le script de démarrage : celui que ce code embarque, sans fin de ligne Windows
	boot := lire("camera/boot.sh")
	if !bytes.Equal(boot, CameraBoot) {
		t.Errorf("boot.sh du paquet %s ≠ boot.sh embarqué %s : paquet construit avant la dernière modification", court(boot), court(CameraBoot))
	}
	if bytes.Contains(CameraBoot, []byte("\r")) {
		t.Error("le script de démarrage contient un retour chariot : la caméra ne démarrerait plus")
	}
	// les deux binaires : numéro de mise à jour signée, et le binaire complet embarque ce boot.sh
	bin := lire("camera/" + nomProgramme)
	switch n := numeroSigne(bin); n {
	case numeroVersion:
	case "0":
		t.Logf("PAQUET D'ESSAI (numéro 0) : à refaire au numéro %s avant de publier", numeroVersion)
	default:
		t.Errorf("binaire du paquet au numéro %q, attendu %s (ou 0 pour un essai)", n, numeroVersion)
	}
	if !bytes.Contains(bin, CameraBoot) {
		t.Error("le binaire du paquet n'embarque pas le boot.sh des sources")
	}
	// ce que contiennent la V19 relue et les suivantes (constat E1-01), et le réglage du lot B
	for _, mot := range []string{"/tmp/hlcamd.arret", "/data/boot.sh.pose-v19", "boot_script"} {
		if !bytes.Contains(bin, []byte(mot)) {
			t.Errorf("binaire du paquet sans %q : il date d'avant les corrections", mot)
		}
	}
	// les scripts et documents copiés tels quels
	copies := map[string]string{
		"camera/installer.sh":      "camera/oqc/installer.sh",
		"camera/reglage.sh":        "camera/oqc/reglage.sh",
		"camera/services-cloud.sh": "camera/oqc/services-cloud.sh",
		"camera/qp-setup.sh":       "qiara-plus/dist/qp-setup.sh",
		"commun.sh":                "installation/commun.sh",
		"wifi.sh":                  "installation/wifi.sh",
		"preparer-carte-sd.sh":     "installation/preparer-carte-sd.sh",
		"mettre-a-niveau.sh":       "installation/mettre-a-niveau.sh",
		"configuration.txt":        "installation/configuration.txt",
		"LISEZ-MOI.md":             "LISEZ-MOI.md",
	}
	ha := 0
	if err := filepath.WalkDir(filepath.Join(racine, "home-assistant"), func(f string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(racine, f)
		copies[filepath.ToSlash(rel)] = rel
		ha++
		return err
	}); err != nil || ha == 0 {
		t.Errorf("home-assistant/ illisible ou vide : %v", err)
	}
	for dans, source := range copies {
		src, err := os.ReadFile(filepath.Join(racine, source))
		if err != nil {
			t.Errorf("%s : %v", source, err)
			continue
		}
		if got := lire(dans); !bytes.Equal(got, src) {
			t.Errorf("%s du paquet (%s) ≠ %s (%s)", dans, court(got), source, court(src))
		}
	}
}
