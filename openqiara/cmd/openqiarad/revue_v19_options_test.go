package main

// Revue V19 (lot A), constat E1-07 : sur une caméra dont le post_boot.sh
// relance hlcamd avec /data/hlcamd_options, les options de repli du gardien
// (aucun hlcamd vu en marche depuis le démarrage de la caméra) doivent donner
// le même réglage vidéo que ce fichier, pas celui par défaut de hlcamd.

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/caligone/openqiara/internal/config"
)

// effectif rend la dernière valeur de chaque option, celle qui compte pour hlcamd.
func effectif(opts []string) map[string]string {
	m := map[string]string{}
	for i := 0; i < len(opts); i++ {
		if !strings.HasPrefix(opts[i], "--") {
			continue
		}
		v := ""
		if i+1 < len(opts) && !strings.HasPrefix(opts[i+1], "--") {
			v = opts[i+1]
		}
		m[opts[i]] = v
	}
	return m
}

// optionsDeRepli : toutes les options vidéo de la relance de repli, pour en
// lire les valeurs : --iv-detection (écrit en tête de ligne), puis la fin de
// la ligne.
func optionsDeRepli(v config.VideoConfig, path string) []string {
	iv, video := hlcamdOptions(v, path)
	return append([]string{"--iv-detection", iv}, video...)
}

func optionsFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "hlcamd_options")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOptionsDeRepliAvecFichierDOptions(t *testing.T) {
	// débit et image clé dans le fichier d'options seulement, pas dans openqiara.json
	p := optionsFile(t, "--1080p-bitrate 2500000 --iv-detection 0 --gop-denum 1\n")
	got := effectif(optionsDeRepli(config.VideoConfig{Codec: "h265"}, p))
	want := map[string]string{"--iv-detection": "0", "--1080p-bitrate": "2500000", "--gop-denum": "1"}
	if len(got) != len(want) {
		t.Fatalf("options %v, attendu %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, attendu %q (réglage vidéo de la caméra perdu à la relance)", k, got[k], v)
		}
	}
	// le fichier l'emporte sur la configuration, comme dans la ligne de commande de post_boot.sh
	got = effectif(optionsDeRepli(config.VideoConfig{Codec: "h265", Bitrate: 1000000, GopDenum: 2}, p))
	if got["--1080p-bitrate"] != "2500000" || got["--gop-denum"] != "1" {
		t.Errorf("le fichier d'options ne l'emporte pas : %v", got)
	}
}

func TestOptionsDeRepliFichierDansLeMemeCodec(t *testing.T) {
	p := optionsFile(t, "--use-h265 --1080p-bitrate 2500000\n")
	got := optionsDeRepli(config.VideoConfig{Codec: "h265"}, p)
	if effectif(got)["--1080p-bitrate"] != "2500000" {
		t.Fatalf("fichier dans le codec servi ignoré : %q", got)
	}
}

// Jamais un autre codec que celui servi, ni rien d'un fichier douteux : les
// options sont alors celles de boot.sh, comme sans fichier.
func TestOptionsDeRepliFichierEcarte(t *testing.T) {
	v := config.VideoConfig{Codec: "h265", Bitrate: 2500000}
	sans := optionsDeRepli(v, "/nonexistent")
	for nom, contenu := range map[string]string{
		"autre codec":            "--use-h264 --1080p-bitrate 600000\n",
		"vide":                   "  \n",
		"trop gros":              strings.Repeat("--gop-denum 1 ", 400),
		"caractère de contrôle":  "--gop-denum 1\x00--x\n",
		"identité de la caméra":  "--eupid AUTRE --gop-denum 2\n",
		"adresse de la caméra":   "--mac 00:11:22:33:44:55\n",
		"pas une option":         "rm -rf /\n",
		"valeur sans son option": "2500000 --gop-denum 2\n",
	} {
		got := optionsDeRepli(v, optionsFile(t, contenu))
		want := sans
		if !slices.Equal(got, want) {
			t.Errorf("%s : options %q, attendu celles de boot.sh %q", nom, got, want)
		}
	}
}

// Sans fichier d'options, rien ne change : TestHlcamdOptionsMatchBootSh le
// prouve contre boot.sh ; ici, la forme exacte.
func TestOptionsDeRepliSansFichier(t *testing.T) {
	got := optionsDeRepli(config.VideoConfig{Codec: "h265", Bitrate: 2500000, GopDenum: 1}, "/nonexistent")
	want := []string{"--iv-detection", "1", "--1080p-bitrate", "2500000", "--gop-denum", "1"}
	if !slices.Equal(got, want) {
		t.Fatalf("options %q, attendu %q", got, want)
	}
}
