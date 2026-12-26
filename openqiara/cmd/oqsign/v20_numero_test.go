package main

// V20, constat X-17 : oqsign refuse un numéro bien plus grand que celui de la dernière version publiée.

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestSautDeNumeroDemandeUneOption(t *testing.T) {
	dir, key := setup(t)
	for _, c := range []struct {
		seq    int64
		option bool
		passe  bool
	}{
		{lastPublishedSeq + 1, false, true},
		{lastPublishedSeq + maxJump, false, true},
		{lastPublishedSeq + maxJump + 1, false, false},
		{200, false, false},
		{200, true, true},
	} {
		n := strconv.FormatInt(c.seq, 10)
		bin, out := filepath.Join(dir, "b"), filepath.Join(t.TempDir(), "r")
		if err := os.WriteFile(bin, armBinary(c.seq, true), 0o755); err != nil {
			t.Fatal(err)
		}
		args := []string{"sign", "-key", key, "-in", bin, "-version", "v", "-seq", n, "-outdir", out}
		if c.option {
			args = append(args, "-allow-jump")
		}
		code, _, e := oq(t, args...)
		_, err := os.Stat(filepath.Join(out, "update.json"))
		if (code == 0) != c.passe || (err == nil) != c.passe || !c.passe && !strings.Contains(e, "-allow-jump") {
			t.Errorf("seq %s, option %v : code %d, manifeste écrit : %v, erreur %q", n, c.option, code, err == nil, e)
		}
	}
}

// lastPublishedSeq suit les versions publiées : au plus une de retard sur le paquet du dépôt (celui de la
// version en préparation y entre avant sa publication).
func TestDernierNumeroPublieSuitLePaquet(t *testing.T) {
	zips, _ := filepath.Glob("../../../paquet/OpenQIARA-Claude-V*.zip")
	if len(zips) == 0 {
		t.Skip("aucun paquet ici")
	}
	for _, p := range zips {
		n, err := strconv.Atoi(regexp.MustCompile(`\d+`).FindString(filepath.Base(p)))
		if err != nil || lastPublishedSeq < n-1 {
			t.Errorf("lastPublishedSeq = %d, paquet %s : le relever dans cmd/oqsign/main.go", lastPublishedSeq, filepath.Base(p))
		}
	}
}
