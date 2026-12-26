package bootsh

// Revue V19 (lot C), constat CF-01 : la reconnaissance d'un boot.sh publié par
// la distribution, dont se sert le gardien de hlcamd pour sa relance de repli.

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/caligone/openqiara/scripts"
)

func liste(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var l []string
	for _, e := range es {
		l = append(l, e.Name())
	}
	return l
}

// Publié : celui de cette version et ceux de Published, à l'octet près. Tout
// le reste ne l'est pas, absent et illisible compris. Le verdict est le même
// que celui du remplacement (Custom ou non), et rien n'est écrit.
func TestDistributionReconnaitLesScriptsPublies(t *testing.T) {
	ancien := "#!/bin/bash\n# un ancien script publié\n"
	published(t, ancien)
	for _, c := range []struct {
		nom     string
		contenu []byte
		publie  bool
	}{
		{"celui de cette version", scripts.CameraBoot, true},
		{"un ancien publié", []byte(ancien), true},
		{"celui de cette version, une ligne ajoutée", append(bytes.Clone(scripts.CameraBoot), "# à moi\n"...), false},
		{"un ancien publié, une espace ajoutée", []byte(ancien + " "), false},
		{"personnel", []byte("#!/bin/bash\n/usr/bin/hlcamd --use-h265 --1080p-bitrate 2500000 &\n"), false},
		{"vide", nil, false},
		{"trop gros", bytes.Repeat([]byte("#\n"), maxScript), false},
	} {
		u, ok := rig(t, string(c.contenu))
		*ok = false // version pas validée : le remplacement n'écrit rien non plus
		avant := liste(t, filepath.Dir(u.Path))
		if got := Distribution(u.Path, scripts.CameraBoot); got != c.publie {
			t.Errorf("%s : publié = %v, attendu %v", c.nom, got, c.publie)
		}
		r, err := u.Once(t.Context())
		if err != nil {
			t.Fatalf("%s : %v", c.nom, err)
		}
		if (r != Custom) != c.publie {
			t.Errorf("%s : le remplacement dit %v, la reconnaissance dit publié = %v", c.nom, r, c.publie)
		}
		if apres := liste(t, filepath.Dir(u.Path)); !slices.Equal(avant, apres) {
			t.Errorf("%s : dossier modifié : %v, puis %v", c.nom, avant, apres)
		}
	}
}

// Absent, dossier, lien (même vers un script publié), fichier illisible : pas
// un script publié. Dans le doute, pas de relance de repli.
func TestDistributionDansLeDoute(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "boot.sh")
	if Distribution(p, scripts.CameraBoot) {
		t.Error("fichier absent tenu pour publié")
	}
	if err := os.Mkdir(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if Distribution(p, scripts.CameraBoot) {
		t.Error("dossier tenu pour publié")
	}
	_ = os.Remove(p)
	vrai := filepath.Join(d, "vrai")
	if err := os.WriteFile(vrai, scripts.CameraBoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if !Distribution(vrai, scripts.CameraBoot) {
		t.Fatal("le script de cette version n'est pas reconnu")
	}
	if err := os.Symlink(vrai, p); err != nil {
		t.Fatal(err)
	}
	if Distribution(p, scripts.CameraBoot) {
		t.Error("lien tenu pour publié (le remplacement ne touche pas un lien non plus)")
	}
	// sans script embarqué (ne doit pas arriver) : un fichier vide ou égal à « rien » n'est pas publié
	// (V20 : le script embarqué est lui-même publié depuis la V19, il faut donc un autre contenu ici)
	autre := filepath.Join(d, "autre")
	if err := os.WriteFile(autre, []byte("#!/bin/bash\n# jamais publié\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if Distribution(autre, nil) {
		t.Error("script reconnu sans référence")
	}
	if os.Geteuid() != 0 { // root lit tout : cas rejoué seulement sans ses droits
		if err := os.Chmod(vrai, 0); err != nil {
			t.Fatal(err)
		}
		if Distribution(vrai, scripts.CameraBoot) {
			t.Error("fichier illisible tenu pour publié")
		}
	}
}

// Les scripts des V17 et V18 restent reconnus : ce sont eux que portent les
// caméras qui reçoivent la V19 par la mise à jour signée.
func TestDistributionGardeLesV17EtV18(t *testing.T) {
	for sha, v := range map[string]string{
		"c401f128159167844861915d08c9f4bc079333f1f9e3ae1482babeb523ca91e6": "V17",
		"fc8638117c0fb1972335af4182bbbd41a8ec4697f903720f5b8d90de931e582a": "V18",
	} {
		if Published[sha] != v {
			t.Errorf("le boot.sh de la %s (%s…) n'est plus dans Published", v, sha[:12])
		}
	}
}
