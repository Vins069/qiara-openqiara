package config

// Revue V19 (lot B), constat E2-03 : le réglage « boot_script » (remplacement
// automatique de /data/boot.sh après une mise à jour signée validée).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Décision V19 : coupé par défaut. Le script de démarrage de la V19 n'a encore
// démarré aucune vraie caméra, et rien ne le remet en arrière seul. Pour
// l'activer par défaut dans une version suivante : inverser la constante
// DefaultBootScriptUpdate et cet essai, et rien d'autre.
func TestV19ScriptDeDemarrageCoupeParDefaut(t *testing.T) {
	if DefaultBootScriptUpdate {
		t.Fatal("DefaultBootScriptUpdate vaut true : en V19 le remplacement automatique de boot.sh est coupé par défaut (décision du 24/12/2026)")
	}
}

// Un réglage absent suit la constante ; un réglage écrit l'emporte toujours,
// dans les deux sens et pour les deux valeurs possibles de la constante.
func TestBootScriptChoix(t *testing.T) {
	oui, non := true, false
	for _, def := range []bool{false, true} {
		if got := bootScriptChoice(nil, def); got != def {
			t.Errorf("défaut %v, réglage absent : %v", def, got)
		}
		if !bootScriptChoice(&oui, def) {
			t.Errorf("défaut %v : réglage activé ignoré", def)
		}
		if bootScriptChoice(&non, def) {
			t.Errorf("défaut %v : réglage coupé ignoré", def)
		}
	}
	if got := (SignedUpdateConfig{}).BootScriptEnabled(); got != DefaultBootScriptUpdate {
		t.Errorf("réglage absent : %v, la constante vaut %v", got, DefaultBootScriptUpdate)
	}
	if !(SignedUpdateConfig{BootScript: &oui}).BootScriptEnabled() || (SignedUpdateConfig{BootScript: &non}).BootScriptEnabled() {
		t.Error("réglage écrit non suivi")
	}
}

// Le fichier de configuration : rien n'y est écrit tant que le réglage n'est
// pas touché (un fichier V17 ou V18 garde sa forme) ; un choix écrit, activé
// ou coupé, survit à la relecture ; un fichier d'avant se lit comme avant.
func TestBootScriptFichier(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.json")
	s := NewStore(path)
	if err := s.Update(func(c *Config) { c.ShutterClosed = true }); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); strings.Contains(string(b), "boot_script") || strings.Contains(string(b), "signed_update") {
		t.Fatalf("réglage écrit sans avoir été touché : %s", b)
	}
	for _, v := range []bool{true, false} {
		if err := s.Update(func(c *Config) { c.SignedUpdate.BootScript = &v }); err != nil {
			t.Fatal(err)
		}
		got := reload(t, path)
		if got.BootScript == nil || *got.BootScript != v || got.BootScriptEnabled() != v {
			t.Fatalf("choix %v perdu à la relecture : %+v", v, got.BootScript)
		}
		if !got.IsEnabled() {
			t.Fatal("le réglage du script de démarrage a coupé la mise à jour signée")
		}
	}
	for texte, veut := range map[string]bool{
		`{"signed_update":{"enabled":false}}`:                    DefaultBootScriptUpdate,
		`{"signed_update":{"repo":"x/y","boot_script":true}}`:    true,
		`{"signed_update":{"enabled":true,"boot_script":false}}`: false,
		`{}`: DefaultBootScriptUpdate,
	} {
		if err := os.WriteFile(path, []byte(texte), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := reload(t, path).BootScriptEnabled(); got != veut {
			t.Errorf("%s : %v, %v attendu", texte, got, veut)
		}
	}
}
