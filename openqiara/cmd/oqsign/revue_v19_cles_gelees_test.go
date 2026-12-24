package main

// Revue V19 (lot A), constat E3-06 de l'audit de sécurité : les clés du
// manifeste update.json sont gelées. Les caméras en V17 et en V18 refusent
// tout manifeste qui porte un champ qu'elles ne connaissent pas (« Version
// refusée ») : une clé de plus, et plus aucune d'elles ne se met à jour.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// clés lit les clés de premier niveau d'un manifeste, dans l'ordre du fichier.
func cles(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		t.Fatalf("pas un objet JSON : %v %v", tok, err)
	}
	var out []string
	for dec.More() {
		k, err := dec.Token()
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, k.(string))
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// Le manifeste que produit oqsign pour une version courante (sans -min-seq) a
// exactement les 7 champs que les V17 et V18 acceptent, ni plus ni moins.
func TestManifesteSeptChampsExactement(t *testing.T) {
	dir, key := setup(t)
	bin := filepath.Join(dir, "openqiarad-claude-v19")
	if err := os.WriteFile(bin, armBinary(19, true), 0o755); err != nil {
		t.Fatal(err)
	}
	outdir := filepath.Join(dir, "release")
	if code, _, e := oq(t, "sign", "-key", key, "-in", bin, "-version", "v0.1.0-rc.25-claude-v19", "-seq", "19", "-outdir", outdir, "-issued-at", "2026-12-24T10:00:00Z"); code != 0 {
		t.Fatalf("sign : %s", e)
	}
	got := cles(t, filepath.Join(outdir, "update.json"))
	want := []string{"channel", "seq", "version", "issued_at", "asset", "sha256", "size"}
	if !slices.Equal(got, want) {
		t.Fatalf("clés du manifeste produit par oqsign :\n   reçu %q\nattendu %q\nLes caméras V17 et V18 refusent tout autre champ : ne rien ajouter à update.json.", got, want)
	}
	// -min-seq 0, écrit explicitement, n'ajoute pas de champ non plus
	outdir2 := filepath.Join(dir, "release2")
	if code, _, e := oq(t, "sign", "-key", key, "-in", bin, "-version", "v", "-seq", "19", "-min-seq", "0", "-outdir", outdir2); code != 0 {
		t.Fatalf("sign : %s", e)
	}
	if got := cles(t, filepath.Join(outdir2, "update.json")); !slices.Equal(got, want) {
		t.Fatalf("avec -min-seq 0 : clés %q", got)
	}
	// le seul huitième champ connu des V17 et V18, min_seq, n'apparaît que s'il est demandé
	outdir3 := filepath.Join(dir, "release3")
	if code, _, e := oq(t, "sign", "-key", key, "-in", bin, "-version", "v", "-seq", "19", "-min-seq", "17", "-outdir", outdir3); code != 0 {
		t.Fatalf("sign : %s", e)
	}
	got = cles(t, filepath.Join(outdir3, "update.json"))
	sort.Strings(got)
	want8 := append(slices.Clone(want), "min_seq")
	sort.Strings(want8)
	if !slices.Equal(got, want8) {
		t.Fatalf("avec -min-seq 17 : clés %q", got)
	}
}
