package sigupdate

// Revue V19 (lot A), constat E3-06 de l'audit de sécurité : les clés du
// manifeste sont gelées. Les V17 et V18 déjà installées lisent update.json
// avec ce même code (strictKeys, DisallowUnknownFields) et refusent tout champ
// hors de ces huit noms : en ajouter un à Manifest, c'est priver toutes ces
// caméras de mise à jour. Ce test doit alors échouer, et il ne faut pas le
// « corriger » : il faut renoncer au champ.

import (
	"encoding/json"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
)

var clesGelees = []string{"asset", "channel", "issued_at", "min_seq", "seq", "sha256", "size", "version"}

func TestClesDuManifesteGelees(t *testing.T) {
	// les clés que l'analyse stricte accepte
	var acceptees []string
	for k := range manifestKeys {
		acceptees = append(acceptees, k)
	}
	sort.Strings(acceptees)
	if !slices.Equal(acceptees, clesGelees) {
		t.Fatalf("manifestKeys = %q, attendu %q : les V17 et V18 refusent tout autre champ", acceptees, clesGelees)
	}
	// les étiquettes JSON de la structure, une par champ, sans champ de plus
	var etiquettes []string
	typ := reflect.TypeOf(Manifest{})
	for i := 0; i < typ.NumField(); i++ {
		name, opts, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
		if name == "" || name == "-" {
			t.Fatalf("champ %s sans étiquette JSON", typ.Field(i).Name)
		}
		if (opts == "omitempty") != (name == "min_seq") {
			t.Errorf("champ %s : seul min_seq peut être omis", name)
		}
		etiquettes = append(etiquettes, name)
	}
	sort.Strings(etiquettes)
	if !slices.Equal(etiquettes, clesGelees) {
		t.Fatalf("champs de Manifest = %q, attendu %q : les V17 et V18 refusent tout autre champ", etiquettes, clesGelees)
	}
}

// Un manifeste écrit depuis la structure sans min_seq a exactement 7 champs,
// dans l'ordre publié depuis la V17, et se relit ; un champ de plus est refusé.
func TestManifesteSeptChampsEtRienDAutre(t *testing.T) {
	m := Manifest{Channel: "stable", Seq: 19, Version: "v19", IssuedAt: "2026-12-24T10:00:00Z", Asset: "openqiarad-claude-v19",
		SHA256: strings.Repeat("ab", 32), Size: 15_000_000}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"channel":"stable","seq":19,"version":"v19","issued_at":"2026-12-24T10:00:00Z","asset":"openqiarad-claude-v19","sha256":"` +
		"abababababababababababababababababababababababababababababababab" + `","size":15000000}`
	if string(b) != want {
		t.Fatalf("manifeste\n   reçu %s\nattendu %s", b, want)
	}
	if _, err := ParseManifest(b); err != nil {
		t.Fatalf("manifeste à 7 champs refusé : %v", err)
	}
	for _, plus := range []string{`"boot_sha256":"x"`, `"expires":"2027-01-01T00:00:00Z"`, `"notes":""`, `"SEQ":19`} {
		avec := strings.TrimSuffix(string(b), "}") + "," + plus + "}"
		if _, err := ParseManifest([]byte(avec)); err == nil {
			t.Errorf("champ de plus accepté : %s", plus)
		}
	}
}
