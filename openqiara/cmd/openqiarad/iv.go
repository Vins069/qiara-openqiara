package main

import (
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/caligone/openqiara/internal/config"
)

// hlcamdOptionsPath is an optional file of extra hlcamd options, kept for
// cameras whose own post_boot.sh relaunches hlcamd with it.
var hlcamdOptionsPath = "/data/hlcamd_options"

// hlcamdOptions are the video options camera_boot.sh passes to hlcamd, from
// the same configuration (see its "video settings" block): kept in step by
// TestHlcamdOptionsMatchBootSh. Elles ne servent qu'à la relance de repli du
// gardien (aucun hlcamd vu en marche depuis le démarrage de la caméra).
//
// iv est la valeur de --iv-detection, que camera_boot.sh écrit en tête de
// ligne ; video est la fin de la ligne, dans l'ordre du script (débit, image
// clé), suivie des options du fichier optionnel. camera.BootLine en fait la
// ligne de commande, mot pour mot celle du script.
func hlcamdOptions(v config.VideoConfig, optionsPath string) (iv string, video []string) {
	iv = "0"
	if ivDetectionWanted(v, optionsPath) {
		iv = "1"
	}
	var o []string
	if v.Bitrate >= config.MinBitrate && v.Bitrate <= config.MaxBitrate {
		o = append(o, "--1080p-bitrate", strconv.Itoa(v.Bitrate))
	}
	if v.GopDenum >= 1 && v.GopDenum <= 30 {
		o = append(o, "--gop-denum", strconv.Itoa(v.GopDenum))
	}
	// Caméra dont le post_boot.sh relance hlcamd avec son fichier d'options :
	// elles suivent, à la fin, comme dans sa ligne de commande (la dernière
	// valeur d'une option compte). Sans ce fichier, rien ne change.
	codec, _ := v.VideoCodec()
	return iv, append(o, fileHlcamdOptions(optionsPath, codec.Option())...)
}

// hlcamdOption et hlcamdValue : ce qu'un fichier d'options peut contenir.
var (
	hlcamdOption = regexp.MustCompile(`^--?[A-Za-z0-9][A-Za-z0-9-]*$`)
	hlcamdValue  = regexp.MustCompile(`^[A-Za-z0-9._:/+,=][A-Za-z0-9._:/+,=-]*$`)
)

// fileHlcamdOptions rend les options du fichier optionnel, ou rien dès qu'il y
// a un doute : fichier absent, vide ou trop gros, autre chose qu'une suite
// d'options suivies chacune d'au plus une valeur, un autre codec que celui
// servi (codec : « h264 » ou « h265 »), ou l'identité de la caméra (--eupid,
// --mac), que le gardien lit lui-même. La relance se fait alors avec les
// options de boot.sh.
func fileHlcamdOptions(path, codec string) []string {
	b, err := os.ReadFile(path)
	if err != nil || len(b) > 4096 {
		return nil
	}
	f := strings.Fields(string(b))
	if len(f) == 0 || len(f) > 64 {
		return nil
	}
	value := true // le mot précédent est une valeur (ou il n'y en a pas) : une option doit suivre
	for _, w := range f {
		switch {
		case hlcamdOption.MatchString(w):
			if w == "--eupid" || w == "--mac" || (strings.HasPrefix(w, "--use-h26") && w != "--use-"+codec) {
				return nil
			}
			value = false
		case !value && hlcamdValue.MatchString(w):
			value = true
		default:
			return nil
		}
	}
	return f
}

// ivDetectionWanted tells whether the camera's own person and pet detection
// (IntelliVision, in hlcamd) is meant to run: video.iv_detection in the
// configuration (on unless false), and not turned off by an --iv-detection 0
// in the optional options file (the last one counting, as for hlcamd). The
// intent is read rather than the running hlcamd: at each boot hlcamd may
// first run with the vendor's settings, and the entities would come and go.
func ivDetectionWanted(v config.VideoConfig, path string) bool {
	if !v.IVWanted() {
		return false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return true
	}
	wanted := true
	f := strings.Fields(string(b))
	for i := 0; i+1 < len(f); i++ {
		if f[i] == "--iv-detection" {
			wanted = f[i+1] != "0"
		}
	}
	return wanted
}
