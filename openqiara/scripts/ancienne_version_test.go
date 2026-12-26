package scripts

// S-20 (V20) : au passage d'une version à la suivante, aucune mention de
// l'ancienne ne doit rester par oubli. Chaque ligne qui la cite encore est
// justifiée ici. À la version suivante : changer ancienne et numeroVersion,
// puis refaire la liste.
//
// Hors du contrôle : qiara-plus/ et openqiara/scripts/camera_boot.sh, gelés ;
// les essais (essais/ et *_test.go), qui parlent de l'histoire des défauts, et
// dont les bancs échouent d'eux-mêmes s'ils cherchent un fichier de l'ancienne
// version.

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const ancienne = "19"

// Lignes admises : le fichier, un morceau de la ligne, et la raison.
var mentionsAdmises = []struct{ fichier, motif, raison string }{
	{"installation/commun.sh", `eb80d3057c2f782267763a8b53dc4c9dde9e6b41847e653030dc6a92679e1697:V19`, "liste des scripts de démarrage publiés : celui-ci est paru avec la V19"},
	{"installation/mettre-a-niveau.sh", `(le meme que celui de la V19)`, "vrai : le script de démarrage n'a pas changé"},
	{"outils/verifier-paquet.sh", `(Audit de la V19, constats`, "d'où vient ce contrôle"},
	{"openqiara/cmd/openqiarad/diag.go", `openqiara_claude_v19_alertes.yaml`, "nom d'un fichier que l'utilisateur a déjà copié : il ne change pas"},
	{"openqiara/internal/bootsh/bootsh.go", `(OpenQIARA Claude V19)`, "version où ce code est arrivé"},
	{"openqiara/internal/camera/hlcamd_keeper.go", `(OpenQIARA Claude V19)`, "version où ce code est arrivé"},
	{"openqiara/internal/mqtt/diag.go", `// OpenQIARA Claude V19 : aucun mot de passe`, "version où cette entité est arrivée"},
	{"openqiara/internal/mqtt/diag.go", `// OpenQIARA Claude V19 : où en est /data/boot.sh`, "version où cette entité est arrivée"},
	{"README.md", `openqiara_claude_v19_alertes.yaml`, "nom d'un fichier livré, que l'utilisateur a déjà copié : il ne change pas"},
	{"LISEZ-MOI.md", `openqiara_claude_v19_alertes.yaml`, "nom d'un fichier livré, que l'utilisateur a déjà copié : il ne change pas"},
	{"openqiara/docs/mise-a-jour-signee.md", `openqiara_claude_v19_alertes.yaml`, "nom d'un fichier livré, que l'utilisateur a déjà copié : il ne change pas"},
	{"home-assistant/packages/openqiara_claude_v19_alertes.yaml", `# OpenQIARA Claude V19 : alertes de sécurité`, "titre de ce fichier, qui garde son nom"},
	{"openqiara/docs/api.md", `Depuis OpenQIARA Claude V19, elle`, "version où cette protection est arrivée"},
}

// Ce qui est livré ou qui construit : toute mention compte. Ailleurs, seulement
// un nom de version (« OpenQIARA Claude V19 », « openqiarad-claude-v19 »…).
var livre = regexp.MustCompile(`^(camera/|installation/|outils/|construire-paquet\.sh$)`)

func TestAncienneVersion(t *testing.T) {
	const racine = "../.."
	if _, err := os.Stat(filepath.Join(racine, "construire-paquet.sh")); err != nil {
		t.Skip("hors du dépôt complet : ", err)
	}
	toute := regexp.MustCompile(`(?i)v` + ancienne)
	nom := regexp.MustCompile(`(?i)claude[-_ ]v` + ancienne)
	servies := make([]bool, len(mentionsAdmises))
	lus := 0
	err := filepath.WalkDir(racine, func(f string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(racine, f)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			switch rel {
			case ".git", "build", "paquet", "essais", "qiara-plus":
				return filepath.SkipDir
			}
			return nil
		}
		if rel == "openqiara/scripts/camera_boot.sh" || strings.HasSuffix(rel, "_test.go") || !d.Type().IsRegular() {
			return nil
		}
		brut, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		lus++
		motif := nom
		if livre.MatchString(rel) {
			motif = toute
		}
	lignes:
		for i, l := range strings.Split(string(brut), "\n") {
			if !motif.MatchString(l) {
				continue
			}
			for j, m := range mentionsAdmises {
				if m.fichier == rel && strings.Contains(l, m.motif) {
					servies[j] = true
					continue lignes
				}
			}
			t.Errorf("%s:%d parle encore de la V%s : %.120s", rel, i+1, ancienne, strings.TrimSpace(l))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if lus < 100 {
		t.Errorf("%d fichiers lus seulement : le parcours du dépôt a changé", lus)
	}
	for j, m := range mentionsAdmises {
		if !servies[j] {
			t.Errorf("mention admise devenue inutile, à retirer de la liste : %s, « %s » (%s)", m.fichier, m.motif, m.raison)
		}
	}
}
