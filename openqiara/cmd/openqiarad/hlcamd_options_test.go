package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caligone/openqiara/internal/camera"
	"github.com/caligone/openqiara/internal/config"
	"github.com/caligone/openqiara/scripts"
)

// ligneDeBootSh rend la ligne de commande que camera_boot.sh lance pour cette
// configuration (contenu de openqiara.json) : son bloc « video settings » et sa
// fonction start_hlcamd, tels qu'ils sont dans le script embarqué, sont joués
// par bash ; seuls les chemins de la caméra sont remplacés, hlcamd par un
// script qui note ses arguments.
func ligneDeBootSh(t *testing.T, conf string) []string {
	t.Helper()
	s := string(scripts.CameraBoot)
	i := strings.Index(s, "# >>> video settings")
	j := strings.Index(s, "\nif ! start_hlcamd; then")
	if i < 0 || j < i || !strings.Contains(s[i:j], "start_hlcamd() {") {
		t.Fatal("bloc vidéo ou start_hlcamd introuvable dans camera_boot.sh")
	}
	block := s[i:j]
	dir := t.TempDir()
	out := filepath.Join(dir, "argv.txt")
	ecrire := func(nom, contenu string, mode os.FileMode) string {
		p := filepath.Join(dir, nom)
		if err := os.WriteFile(p, []byte(contenu), mode); err != nil {
			t.Fatal(err)
		}
		return p
	}
	faux := ecrire("hlcamd", "#!/bin/sh\n{ printf '%s\\n' \"$0\" \"$@\"; } > "+out+".tmp\nmv "+out+".tmp "+out+"\n", 0o755)
	for chemin, remplace := range map[string]string{
		"/usr/bin/hlcamd":             faux,
		"/tmp/key.eupid":              ecrire("eupid", "EUPIDX\n", 0o644),
		"/sys/class/net/ssv0/address": ecrire("mac", "02:00:00:00:00:01\n", 0o644),
		"/data/hlcamd.log":            filepath.Join(dir, "hlcamd.log"),
	} {
		if !strings.Contains(block, chemin) {
			t.Fatalf("camera_boot.sh ne cite plus %s dans son lancement de hlcamd : essai à revoir", chemin)
		}
		block = strings.ReplaceAll(block, chemin, remplace)
	}
	if strings.Contains(block, "/usr/bin/") || !strings.Contains(block, "${OQ_CONFIG:-") {
		t.Fatalf("un programme de la caméra reste dans le bloc joué, ou la configuration n'est plus lue dans OQ_CONFIG :\n%s", block)
	}
	cmd := exec.Command("bash", "-c", block+"\nstart_hlcamd || exit 9\nwait\n")
	cmd.Env = append(os.Environ(), "OQ_CONFIG="+ecrire("openqiara.json", conf, 0o600))
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("bloc vidéo de camera_boot.sh : %v : %s", err, o)
	}
	for k := 0; k < 400; k++ {
		if b, err := os.ReadFile(out); err == nil {
			argv := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
			argv[0] = "/usr/bin/hlcamd"
			return argv
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("camera_boot.sh n'a pas lancé hlcamd")
	return nil
}

// ligneDeRepli : la ligne de commande de la relance de repli du gardien, pour
// la même configuration et le fichier d'options donné.
func ligneDeRepli(t *testing.T, conf, optionsPath string) []string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "openqiara.json")
	if err := os.WriteFile(p, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	store := config.NewStore(p)
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	v := store.Get().Video
	codec, _ := v.VideoCodec()
	iv, video := hlcamdOptions(v, optionsPath)
	return camera.BootLine("/usr/bin/hlcamd", iv, "EUPIDX", "02:00:00:00:00:01", codec.Option(), video)
}

// The command line the daemon starts hlcamd with is the one of camera_boot.sh,
// for the same configuration: its "video settings" block and its start_hlcamd
// are run by bash. Mot pour mot et dans le même ORDRE (CF-03 du contrôle final
// de la V19) : les mots ne sont plus triés avant la comparaison.
func TestHlcamdOptionsMatchBootSh(t *testing.T) {
	no := false
	var confs []string
	for _, v := range []config.VideoConfig{
		{}, {Codec: "h265", Bitrate: 2500000, GopDenum: 1}, {Codec: "H.265", IVDetection: &no},
		{Bitrate: 499999, GopDenum: 31}, {Codec: "h264", Bitrate: 8000000, GopDenum: 30, IVDetection: &no}, {Codec: "hevc", Bitrate: 8000001},
		{Codec: "h265", Bitrate: 500000, GopDenum: 30},
	} {
		b, err := json.Marshal(map[string]any{"video": v})
		if err != nil {
			t.Fatal(err)
		}
		confs = append(confs, string(b))
	}
	// des fichiers tels qu'ils existent sur les caméras : écrits par l'installation, ou à la main
	confs = append(confs,
		`{"video":{"codec":"h265","bitrate":2500000,"gop_denum":1,"iv_detection":true,"lock":false}}`,
		`{"video": { "lock": false, "codec": "h265" }}`,
		`{"mqtt":{"broker":"tcp://192.0.2.1:1883"},"video":{"codec":"H.265","bitrate":8000000,"gop_denum":30}}`,
		"{\n  \"video\": {\n    \"codec\": \"h265\",\n    \"bitrate\": 3000000,\n    \"gop_denum\": 2,\n    \"iv_detection\": false\n  }\n}\n",
		`{}`,
	)
	for _, conf := range confs {
		got, want := ligneDeRepli(t, conf, "/nonexistent"), ligneDeBootSh(t, conf)
		if !slices.Equal(got, want) {
			t.Errorf("%s\n  démon   %q\n  boot.sh %q", conf, got, want)
		}
	}
}

// Avec un fichier /data/hlcamd_options : la ligne de camera_boot.sh, puis les
// options du fichier, à la fin, où la dernière valeur d'une option compte.
// Seule la valeur du premier --iv-detection suit le fichier (elle le faisait
// déjà) : elle vaut celle qui s'applique.
func TestLigneDeRepliAvecFichierDOptions(t *testing.T) {
	for _, c := range []struct{ conf, fichier string }{
		{`{"video":{"codec":"h265","bitrate":2500000,"gop_denum":1,"iv_detection":true,"lock":false}}`, "--gop-denum 2 --1080p-bitrate 3000000\n"},
		{`{"video":{"codec":"h265"}}`, "--1080p-bitrate 2500000 --gop-denum 1\n"},
		{`{"video":{"codec":"h264","bitrate":1000000,"iv_detection":false}}`, "--use-h264 --gop-denum 5\n"},
		{`{"video":{"codec":"h265","bitrate":2500000}}`, "--iv-detection 0 --gop-denum 1\n"},
	} {
		got := ligneDeRepli(t, c.conf, optionsFile(t, c.fichier))
		want := append(ligneDeBootSh(t, c.conf), strings.Fields(c.fichier)...)
		if strings.Contains(c.fichier, "--iv-detection 0") {
			if want[3] != "--iv-detection" || want[4] != "1" {
				t.Fatalf("ligne de boot.sh inattendue : %q", want)
			}
			want[4] = "0"
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s + %q\n  démon             %q\n  boot.sh + fichier %q", c.conf, c.fichier, got, want)
		}
	}
}

// Seul l'ordre a changé (CF-03) : pour chaque ligne de repli mesurée par le
// contrôle final avant cette correction, la ligne d'aujourd'hui a les mêmes
// mots, autant de fois, et chaque option garde la même valeur effective (la
// dernière écrite).
func TestLigneDeRepliMemesOptionsQuAvant(t *testing.T) {
	const debut = "/usr/bin/hlcamd -d 75 --flip-flop-detect 1 --eupid EUPIDX --mac 02:00:00:00:00:01 "
	fichier := optionsFile(t, "--iv-detection 0 --gop-denum 1\n")
	for _, c := range []struct{ conf, fichier, avant string }{
		{`{"video":{"codec":"h265","bitrate":2500000,"gop_denum":1,"iv_detection":true,"lock":false}}`, "/nonexistent",
			debut + "--use-h265 --no-720p --no-360p --iv-detection 1 --1080p-bitrate 2500000 --gop-denum 1"},
		{`{"video":{"codec":"h265","bitrate":2500000}}`, fichier,
			debut + "--use-h265 --no-720p --no-360p --iv-detection 0 --1080p-bitrate 2500000 --iv-detection 0 --gop-denum 1"},
		{`{"video":{"codec":"h265","bitrate":2500000,"gop_denum":1,"iv_detection":true,"lock":false}}`, fichier,
			debut + "--use-h265 --no-720p --no-360p --iv-detection 0 --1080p-bitrate 2500000 --gop-denum 1 --iv-detection 0 --gop-denum 1"},
		{`{"video":{"codec":"h265"}}`, fichier,
			debut + "--use-h265 --no-720p --no-360p --iv-detection 0 --iv-detection 0 --gop-denum 1"},
		{`{"video":{"codec":"h264","iv_detection":false}}`, "/nonexistent",
			debut + "--use-h264 --no-720p --no-360p --iv-detection 0"},
	} {
		avant, apres := strings.Fields(c.avant), ligneDeRepli(t, c.conf, c.fichier)
		if slices.Equal(avant, apres) {
			t.Errorf("%s : ligne inchangée, l'ordre de boot.sh n'est pas appliqué : %q", c.conf, apres)
		}
		a, b := slices.Sorted(slices.Values(avant)), slices.Sorted(slices.Values(apres))
		if !slices.Equal(a, b) {
			t.Errorf("%s : les mots ont changé\n  avant %q\n  après %q", c.conf, avant, apres)
		}
		ea, eb := effectif(avant[1:]), effectif(apres[1:])
		if len(ea) != len(eb) {
			t.Errorf("%s : options %v, avant %v", c.conf, eb, ea)
		}
		for k, v := range ea {
			if eb[k] != v {
				t.Errorf("%s : %s vaut %q, avant %q", c.conf, k, eb[k], v)
			}
		}
	}
}
