package main

// V20, constat X-05 : la clé privée est chiffrée par une phrase secrète, tapée au clavier. Une clé
// d'avant (en clair) sert encore, avec un avertissement, et « protect » en fait une copie protégée.
// Toutes les clés de ces essais sont jetables.

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const phraseEssai = "cinq mots tires au hasard"

func init() { // tous les essais du paquet : phrase tapée d'avance, calcul court
	scryptLogN = 10
	askPhrase = func(string) (string, error) { return phraseEssai, nil }
}

// clavier fait taper ces réponses, dans l'ordre, et rend le nombre de questions posées.
func clavier(t *testing.T, reponses ...string) *int {
	t.Helper()
	avant, n := askPhrase, 0
	t.Cleanup(func() { askPhrase = avant })
	askPhrase = func(string) (string, error) {
		if n >= len(reponses) {
			return "", errors.New("question de trop")
		}
		n++
		return reponses[n-1], nil
	}
	return &n
}

func TestLaPhraseEstExigeePourSigner(t *testing.T) {
	dir, key := setup(t)
	raw, _ := os.ReadFile(key)
	if !strings.HasPrefix(string(raw), sealedHeader+"\n") {
		t.Fatalf("clé créée sans protection : %q", strings.SplitN(string(raw), "\n", 2)[0])
	}
	bin, out := filepath.Join(dir, "b"), filepath.Join(dir, "r")
	if err := os.WriteFile(bin, armBinary(20, true), 0o755); err != nil {
		t.Fatal(err)
	}
	args := []string{"sign", "-key", key, "-in", bin, "-version", "v", "-seq", "20", "-outdir", out}
	for _, fausse := range []string{"", "une autre phrase secrete", phraseEssai + " "} {
		clavier(t, fausse)
		code, o, e := oq(t, args...)
		if _, err := os.Stat(filepath.Join(out, "update.json")); code == 0 || err == nil || !strings.Contains(e, "phrase secrète fausse") {
			t.Errorf("phrase %q : code %d, %s %s", fausse, code, o, e)
		}
	}
	n := clavier(t, phraseEssai)
	code, o, e := oq(t, args...)
	if code != 0 || *n != 1 || e != "" {
		t.Fatalf("bonne phrase : code %d, %d question(s), %q", code, *n, e)
	}
	if strings.Contains(o, phraseEssai) {
		t.Error("la phrase apparaît dans la sortie")
	}
}

func TestPhrasesRefuseesALaCreation(t *testing.T) {
	for nom, c := range map[string]struct {
		tape []string
		dit  string
	}{
		"vide":        {[]string{""}, "trop courte"},
		"courte":      {[]string{"onze lettre"}, "trop courte"},
		"accents":     {[]string{"une clé très protégée"}, "sans accent"},
		"différentes": {[]string{phraseEssai, phraseEssai + "s"}, "différentes"},
	} {
		key := filepath.Join(t.TempDir(), "k")
		clavier(t, c.tape...)
		if code, _, e := oq(t, "keygen", "-out", key); code == 0 || !strings.Contains(e, c.dit) {
			t.Errorf("%s : code %d, %q", nom, code, e)
		}
		if _, err := os.Lstat(key); err == nil {
			t.Errorf("%s : un fichier a été créé", nom)
		}
	}
}

// Les clés créées avant la V20 sont en clair : elles signent encore, oqsign le dit, et protect en fait
// une copie protégée de la même clé sans toucher à l'original.
func TestProtegerUneCleDAvant(t *testing.T) {
	dir := t.TempDir()
	vieille, neuve := filepath.Join(dir, "vieille"), filepath.Join(dir, "neuve")
	n := clavier(t)
	if code, _, e := oq(t, "keygen", "-out", vieille, "-no-passphrase"); code != 0 || *n != 0 {
		t.Fatalf("keygen : %d %s", code, e)
	}
	avant, _ := os.ReadFile(vieille)
	if !strings.HasPrefix(string(avant), keyHeader+"\n") {
		t.Fatalf("format d'avant changé : %q", avant[:20])
	}
	_, pub, e := oq(t, "pubkey", "-key", vieille)
	if !strings.Contains(e, "n'a pas de phrase secrète") || strings.Contains(pub, "Attention") {
		t.Errorf("avertissement : sortie %q, erreurs %q", pub, e)
	}
	clavier(t, phraseEssai, phraseEssai)
	code, out, e := oq(t, "protect", "-key", vieille, "-out", neuve)
	if code != 0 {
		t.Fatalf("protect : %s", e)
	}
	graine := strings.Fields(string(avant))[1]
	raw, _ := os.ReadFile(neuve)
	if strings.Contains(out, graine) || strings.Contains(string(raw), graine) {
		t.Error("la clé privée apparaît en clair")
	}
	if apres, _ := os.ReadFile(vieille); !bytes.Equal(avant, apres) {
		t.Error("l'original a changé")
	}
	if st, err := os.Stat(neuve); err != nil || st.Mode().Perm()&0o077 != 0 {
		t.Errorf("droits de la copie : %v %v", st, err)
	}
	clavier(t, phraseEssai)
	if _, pub2, e := oq(t, "pubkey", "-key", neuve); pub2 != pub || e != "" {
		t.Errorf("autre clé : %q, attendu %q (%s)", pub2, pub, e)
	}
	// changer de phrase : l'ancienne, puis deux fois la nouvelle ; jamais d'écrasement
	clavier(t, phraseEssai, "une phrase toute neuve", "une phrase toute neuve")
	if code, _, e := oq(t, "protect", "-key", neuve, "-out", neuve+"2"); code != 0 {
		t.Errorf("changement de phrase : %s", e)
	}
	clavier(t, phraseEssai, phraseEssai, phraseEssai)
	if code, _, e := oq(t, "protect", "-key", neuve, "-out", vieille); code == 0 || !strings.Contains(e, "jamais écrasé") {
		t.Errorf("écrasement : %d %s", code, e)
	}
}

// Un fichier abîmé est refusé, à n'importe quel endroit, sans bloquer l'ordinateur.
func TestCleProtegeeAbimee(t *testing.T) {
	_, key := setup(t)
	raw, _ := os.ReadFile(key)
	l := strings.Split(string(raw), "\n")
	for nom, lignes := range map[string][]string{
		"coût changé":  {l[0], "11", l[2], l[3]},
		"coût énorme":  {l[0], "60", l[2], l[3]},
		"coût négatif": {l[0], "-1", l[2], l[3]},
		"sel changé":   {l[0], l[1], "AAAA" + l[2][4:], l[3]},
		"boîte":        {l[0], l[1], l[2], "AAAA" + l[3][4:]},
		"boîte vide":   {l[0], l[1], l[2], "AAAA"},
		"ligne perdue": {l[0], l[1], l[2]},
	} {
		if err := os.WriteFile(key, []byte(strings.Join(lignes, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if priv, err := loadPrivate(key, io.Discard); err == nil || priv != nil {
			t.Errorf("%s : accepté", nom)
		}
	}
	if err := os.WriteFile(key, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadPrivate(key, io.Discard); err != nil {
		t.Error(err)
	}
}

// La phrase ne se passe pas par un tube ni par un fichier ; au clavier, une question ne mange pas la suivante.
func TestLectureDeLaPhrase(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := readHidden(f); err == nil || !strings.Contains(err.Error(), "à la main") {
		t.Errorf("entrée qui n'est pas un terminal : %v", err)
	}
	r := strings.NewReader("une phrase\r\nla suite\n")
	for _, veut := range []string{"une phrase", "la suite"} {
		if got, err := readLine(r); got != veut || err != nil {
			t.Errorf("%q %v", got, err)
		}
	}
	if _, err := readLine(r); err == nil {
		t.Error("fin d'entrée prise pour une phrase")
	}
}
