package main

// Revue V19 (lot C), constat CF-01 du contrôle final : par le vrai chemin du
// gardien (Run, tick, command, launch) et le vrai câblage du démon
// (hlcamdFallbackOK), un faux hlcamd qui note ses arguments n'est lancé en
// repli que si le boot.sh en place est un script publié par la distribution.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/caligone/openqiara/internal/bootsh"
	"github.com/caligone/openqiara/internal/camera"
	"github.com/caligone/openqiara/internal/config"
	"github.com/caligone/openqiara/scripts"
)

// journalSur : un journal qu'un essai peut relire pendant que le gardien écrit.
type journalSur struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (j *journalSur) Write(p []byte) (int, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.b.Write(p)
}

func (j *journalSur) String() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.b.String()
}

// cameraDEssai : une fausse caméra dans un dossier. hlcamd y est un script qui
// note sa ligne de commande dans le fichier lance ; aucun hlcamd n'a tourné
// depuis le démarrage, il y a 1000 s.
type cameraDEssai struct {
	dir, lance string
	gardien    *camera.HlcamdKeeper
	journal    *journalSur
}

// nouvelleCamera : conf est le contenu de openqiara.json, options celui de
// /data/hlcamd_options (vide : pas de fichier), bootSh celui de /data/boot.sh
// (nil : pas de fichier).
func nouvelleCamera(t *testing.T, conf, options string, bootSh []byte) *cameraDEssai {
	t.Helper()
	dir := t.TempDir()
	c := &cameraDEssai{dir: dir, lance: filepath.Join(dir, "argv.txt"), journal: &journalSur{}}
	ecrire := func(nom, contenu string, mode os.FileMode) string {
		p := filepath.Join(dir, nom)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(contenu), mode); err != nil {
			t.Fatal(err)
		}
		return p
	}
	bin := ecrire("hlcamd", "#!/bin/sh\n{ printf '%s\\n' \"$0\" \"$@\"; } > "+c.lance+".tmp\nmv "+c.lance+".tmp "+c.lance+"\n", 0o755)
	ecrire("proc/uptime", "1000.00 900.00\n", 0o644)
	ecrire("proc/1/comm", "init\n", 0o644)
	ecrire("proc/1/cmdline", "init\x00", 0o644)
	ecrire("proc/sys/kernel/random/boot_id", "essai\n", 0o644)
	eupid := ecrire("eupid", "EUPIDX\n", 0o644)
	mac := ecrire("mac", "02:00:00:00:00:01\n", 0o644)
	store := config.NewStore(ecrire("openqiara.json", conf, 0o600))
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	op := filepath.Join(dir, "hlcamd_options")
	if options != "" {
		ecrire("hlcamd_options", options, 0o644)
	}
	// le boot.sh en place, lu par le vrai câblage du démon
	ancien := bootScriptPath
	bootScriptPath = filepath.Join(dir, "boot.sh")
	t.Cleanup(func() { bootScriptPath = ancien })
	if bootSh != nil {
		ecrire("boot.sh", string(bootSh), 0o755)
	}
	codec, _ := store.Get().Video.VideoCodec()
	k := camera.NewHlcamdKeeper(codec.Option(), func() (string, []string) { return hlcamdOptions(store.Get().Video, op) }, nil,
		slog.New(slog.NewTextHandler(c.journal, nil)))
	k.FallbackOK = hlcamdFallbackOK
	k.Bin, k.Proc, k.EUPIDFile, k.MACFile = bin, filepath.Join(dir, "proc"), eupid, mac
	k.LogFile, k.PauseFile, k.StateFile = filepath.Join(dir, "hlcamd.log"), filepath.Join(dir, "arret"), filepath.Join(dir, "gardien")
	k.Every, k.AbsentFor, k.Settle, k.MaxStarts = 20*time.Millisecond, 60*time.Millisecond, 10*time.Millisecond, 1
	c.gardien = k
	return c
}

// ligne fait tourner le gardien et rend la ligne de commande du hlcamd qu'il
// lance (le chemin du faux hlcamd remplacé par le vrai), ou nil s'il n'a rien
// lancé au bout de la durée donnée.
func (c *cameraDEssai) ligne(t *testing.T, attente time.Duration) []string {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	fini := make(chan struct{})
	go func() { c.gardien.Run(ctx); close(fini) }()
	defer func() { cancel(); <-fini }()
	for fin := time.Now().Add(attente); time.Now().Before(fin); time.Sleep(10 * time.Millisecond) {
		if b, err := os.ReadFile(c.lance); err == nil {
			argv := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
			argv[0] = "/usr/bin/hlcamd"
			return argv
		}
	}
	return nil
}

const confInstallation = `{"video":{"codec":"h265","bitrate":2500000,"gop_denum":1,"iv_detection":true,"lock":false}}`

// boot.sh personnel, absent, ou publié puis retouché : aucun hlcamd n'est
// lancé en repli, et le journal le dit une fois.
func TestCablagePasDeRepliSansBootShPublie(t *testing.T) {
	for nom, bootSh := range map[string][]byte{
		"personnel":       []byte("#!/bin/bash\n# script de l'utilisateur\n/usr/bin/hlcamd --use-h265 --1080p-bitrate $(cat /data/mon_debit) &\n"),
		"absent":          nil,
		"publié retouché": append(bytes.Clone(scripts.CameraBoot), "\n# une ligne à moi\n"...),
	} {
		// la configuration relevée : codec seul dans openqiara.json, débit ailleurs
		c := nouvelleCamera(t, `{"video": { "lock": false, "codec": "h265" }}`, "--iv-detection 0 --gop-denum 1\n", bootSh)
		if argv := c.ligne(t, 600*time.Millisecond); argv != nil { // trente passages du gardien
			t.Errorf("boot.sh %s : hlcamd lancé en repli : %q", nom, argv)
		}
		if n := strings.Count(c.journal.String(), "not a script published by this distribution"); n != 1 {
			t.Errorf("boot.sh %s : refus dit %d fois au journal, attendu 1 :\n%s", nom, n, c.journal.String())
		}
	}
}

// boot.sh de cette version, ou d'une version publiée avant elle : le repli se
// fait, comme avant.
func TestCablageRepliAvecBootShPublie(t *testing.T) {
	ancien := []byte("#!/bin/bash\n# un boot.sh publié par une version d'avant\n")
	h := sha256.Sum256(ancien)
	sha := hex.EncodeToString(h[:])
	bootsh.Published[sha] = "essai"
	t.Cleanup(func() { delete(bootsh.Published, sha) })
	for nom, bootSh := range map[string][]byte{"de cette version": scripts.CameraBoot, "d'une version d'avant": ancien} {
		c := nouvelleCamera(t, confInstallation, "", bootSh)
		argv := c.ligne(t, 10*time.Second)
		if argv == nil {
			t.Fatalf("boot.sh %s : pas de relance de repli :\n%s", nom, c.journal.String())
		}
		if strings.Contains(c.journal.String(), "not a script published") {
			t.Errorf("boot.sh %s : refus dit au journal", nom)
		}
	}
}

// CF-03 : par le vrai chemin du gardien, le hlcamd lancé en repli reçoit mot
// pour mot, dans le même ordre, la ligne que lance le boot.sh en place ; avec
// un fichier /data/hlcamd_options, cette ligne suivie des options du fichier.
func TestRepliParLeVraiCheminEstLaLigneDeBootSh(t *testing.T) {
	for _, conf := range []string{
		confInstallation,
		`{"video":{"codec":"h264","bitrate":2500000,"gop_denum":2,"iv_detection":false}}`,
		`{"video": { "lock": false, "codec": "h265" }}`,
	} {
		got := nouvelleCamera(t, conf, "", scripts.CameraBoot).ligne(t, 10*time.Second)
		want := ligneDeBootSh(t, conf)
		t.Logf("%s\n  boot.sh : %s\n  repli   : %s", conf, strings.Join(want, " "), strings.Join(got, " "))
		if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
			t.Errorf("%s : la ligne de repli n'est pas celle de boot.sh\n  repli   %q\n  boot.sh %q", conf, got, want)
		}
	}
	// avec un fichier d'options (caméra dont le post_boot.sh relance hlcamd, boot.sh d'origine)
	conf, fichier := `{"video":{"codec":"h265","bitrate":2500000}}`, "--gop-denum 1 --1080p-bitrate 3000000\n"
	got := nouvelleCamera(t, conf, fichier, scripts.CameraBoot).ligne(t, 10*time.Second)
	want := append(ligneDeBootSh(t, conf), strings.Fields(fichier)...)
	t.Logf("%s + %q\n  repli   : %s", conf, strings.TrimSpace(fichier), strings.Join(got, " "))
	if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
		t.Errorf("avec fichier d'options : la ligne de repli n'est pas « boot.sh puis le fichier »\n  repli             %q\n  boot.sh + fichier %q", got, want)
	}
}
