package bootsh

// V20, constats S-01 et G-08 : le témoin laissé par la V19 (boot.sh.pose-v19)
// ne doit pas faire refuser le boot.sh d'une version suivante, et la liste
// Published ne doit jamais oublier le script de la dernière version publiée.

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// versions : des scripts d'essai publiés sous un numéro de version, dans l'ordre.
func versions(t *testing.T, noms ...string) map[string]string {
	t.Helper()
	m := map[string]string{}
	for _, n := range noms {
		m[n] = "#!/bin/bash\n# essai " + n + "\n"
		s := sum([]byte(m[n]))
		Published[s] = n
		t.Cleanup(func() { delete(Published, s) })
	}
	return m
}

// avecTemoin : rig avec les noms de fichiers de la V19, gardés en V20.
func avecTemoin(t *testing.T, contenu string) *Updater {
	u, _ := rig(t, contenu)
	u.Done = filepath.Join(filepath.Dir(u.Path), "boot.sh.pose-v19")
	return u
}

// S-01 : la V19 a remplacé le script de la V17 et posé son témoin ; la version
// suivante, dont le script est différent, le remplace à son tour, et la suivante aussi.
func TestLeTemoinDUneVersionNeBloquePasLaSuivante(t *testing.T) {
	v := versions(t, "V17", "V19", "V21")
	u := avecTemoin(t, v["V17"])
	for _, n := range []string{"V19", "V21", "V22"} {
		neuf := v[n]
		if neuf == "" {
			neuf = "#!/bin/bash\n# essai " + n + "\n"
		}
		u.New = []byte(neuf)
		once(t, u, Replaced, false)
		same(t, u.Path, neuf)
		same(t, u.Done, sum([]byte(neuf))+"\n")
		once(t, u, Current, false)
	}
	same(t, u.Backup, v["V17"]) // la première copie, celle d'avant tout remplacement, reste
}

// La règle « remis à la main » tient toujours, avant comme après un second remplacement.
func TestUnScriptRemisALaMainRestePlusieursVersionsApres(t *testing.T) {
	v := versions(t, "V17", "V19")
	u := avecTemoin(t, v["V17"])
	u.New = []byte(v["V19"])
	once(t, u, Replaced, false)
	if err := os.WriteFile(u.Path, []byte(v["V17"]), 0o755); err != nil { // cp boot.sh.avant-v19 boot.sh
		t.Fatal(err)
	}
	u.New = []byte("#!/bin/bash\n# essai V21\n")
	once(t, u, Custom, false)
	same(t, u.Path, v["V17"])
}

// Le script en place est plus récent que celui du témoin : il a été posé par l'outil de mise à niveau
// par SSH, pas remis à la main. Il suit de nouveau les versions.
func TestUnScriptPlusRecentQueLeTemoinNEstPasUnRetour(t *testing.T) {
	v := versions(t, "V18", "V19", "V21")
	u := avecTemoin(t, v["V18"])
	u.New = []byte(v["V19"])
	once(t, u, Replaced, false)
	if err := os.WriteFile(u.Path, []byte(v["V21"]), 0o755); err != nil { // mise à niveau par SSH
		t.Fatal(err)
	}
	u.New = []byte("#!/bin/bash\n# essai V22\n")
	once(t, u, Replaced, false)
}

// Témoin vide, abîmé ou d'une empreinte inconnue : dans le doute, rien n'est remplacé.
func TestTemoinIllisibleRienNEstRemplace(t *testing.T) {
	v := versions(t, "V19")
	for _, c := range []string{"", "\n", "abc\n", sum([]byte("autre")) + "\n"} {
		u := avecTemoin(t, v["V19"])
		if err := os.WriteFile(u.Done, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
		once(t, u, Custom, false)
		same(t, u.Path, v["V19"])
	}
}

// G-08 : la V19 publiée est reconnue, par son empreinte relevée au commit fd067cf.
func TestLeScriptDeLaV19EstReconnu(t *testing.T) {
	const v19 = "eb80d3057c2f782267763a8b53dc4c9dde9e6b41847e653030dc6a92679e1697"
	if Published[v19] != "V19" {
		t.Errorf("le boot.sh de la V19 (%s…) n'est pas dans Published : pris pour un script personnel dès que le script changera", v19[:12])
	}
}

// La liste ne peut pas oublier une version publiée : le script de chaque paquet du dossier paquet/ (le
// dernier publié, tant que le suivant n'est pas construit) est celui de cette version ou l'un de Published.
func TestPublishedSuitLePaquetPublie(t *testing.T) {
	zips, _ := filepath.Glob("../../../paquet/OpenQIARA-Claude-V*.zip")
	if len(zips) == 0 {
		t.Skip("aucun paquet ici")
	}
	for _, p := range zips {
		z, err := zip.OpenReader(p)
		if err != nil {
			t.Fatal(err)
		}
		n := regexp.MustCompile(`V\d+`).FindString(filepath.Base(p))
		f, err := z.Open("OpenQIARA-Claude-" + n + "/camera/boot.sh")
		if err != nil {
			t.Fatalf("%s : %v", p, err)
		}
		b, err := io.ReadAll(f)
		z.Close()
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := Published[sum(b)]; !ok {
			t.Errorf("le boot.sh du paquet %s (%s) n'est pas dans Published : l'ajouter, et dans BOOT_PUBLIES (installation/commun.sh)", n, sum(b))
		}
	}
}

// Chaque version de Published a un numéro lisible : la comparaison avec le témoin en dépend.
func TestVersionsDePublishedLisibles(t *testing.T) {
	for s, v := range Published {
		n, err := strconv.Atoi(v[1:])
		if len(s) != 64 || err != nil || fmt.Sprintf("V%d", n) != v {
			t.Errorf("Published[%s] = %q", s, v)
		}
	}
}
