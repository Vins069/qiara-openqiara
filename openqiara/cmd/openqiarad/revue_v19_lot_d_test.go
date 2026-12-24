package main

// Revue V19 (lot D), constat LC-1 : par le vrai chemin du gardien (Run, tick,
// remember, launch), le vrai câblage du démon (hlcamdFallbackOK) et les vrais
// lecteurs de /proc (durée de marche, âge du processus), sur une caméra à
// boot.sh personnel, la ligne d'un hlcamd tombé avant six minutes de vie n'est
// pas rejouée ; celle d'un hlcamd qui les a vécues l'est, mot pour mot.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caligone/openqiara/scripts"
)

// hlcamdEnMarche pose dans le faux /proc de la caméra d'essai un hlcamd parti
// quand la caméra marchait depuis depart secondes (elle marche depuis 1000 s),
// laisse le gardien le voir, puis le retire.
func (c *cameraDEssai) hlcamdEnMarche(t *testing.T, argv []string, depart int) (retire func()) {
	t.Helper()
	d := filepath.Join(c.dir, "proc", "300")
	for nom, contenu := range map[string]string{
		"comm":    "hlcamd\n",
		"cmdline": strings.Join(argv, "\x00") + "\x00",
		"environ": "PATH=/usr/sbin:/usr/bin:/sbin:/bin\x00HOME=/root\x00",
		"stat":    fmt.Sprintf("300 (hlcamd) S 1 300 300 0 -1 4194560 120 0 0 0 3 2 0 0 20 0 5 0 %d 12345678 512\n", depart*100),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, nom), []byte(contenu), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return func() {
		if err := os.RemoveAll(d); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCablageLigneRetenueSelonLAgeDuProcessus(t *testing.T) {
	personnel := []byte("#!/bin/bash\n# script de l'utilisateur\n/usr/bin/hlcamd --use-h265 &\nsleep 60; /data/relance.sh &\n")
	premier := strings.Fields("/usr/bin/hlcamd -d 75 --iv-detection 1 --flip-flop-detect 1 --eupid EUPIDX --mac 02:00:00:00:00:01 --use-h265 --no-720p --no-360p")
	avecDebit := append(append([]string{}, premier...), "--1080p-bitrate", "2500000", "--iv-detection", "0", "--gop-denum", "1")
	const conf = `{"video": { "lock": false, "codec": "h265" }}`
	for _, cas := range []struct {
		nom     string
		bootSh  []byte
		argv    []string
		depart  int // la caméra marche depuis 1000 s
		attendu []string
	}{
		{"personnel, hlcamd de 60 s", personnel, premier, 940, nil},
		{"personnel, hlcamd de 5 min 50 s", personnel, avecDebit, 650, nil},
		{"personnel, hlcamd de 6 min 10 s", personnel, avecDebit, 630, avecDebit},
		{"publié, hlcamd de 60 s", scripts.CameraBoot, premier, 940, premier},
	} {
		c := nouvelleCamera(t, conf, "--iv-detection 0 --gop-denum 1\n", cas.bootSh)
		retire := c.hlcamdEnMarche(t, cas.argv, cas.depart)
		vu := make(chan struct{})
		go func() { // le gardien regarde toutes les 20 ms : dix passages avec hlcamd, puis plus de hlcamd
			time.Sleep(200 * time.Millisecond)
			retire()
			close(vu)
		}()
		attente := 800 * time.Millisecond
		if cas.attendu != nil {
			attente = 10 * time.Second
		}
		argv := c.ligne(t, attente)
		<-vu
		if strings.Join(argv, "\x00") != strings.Join(cas.attendu, "\x00") {
			t.Errorf("%s : ligne rejouée %q, attendu %q\n%s", cas.nom, argv, cas.attendu, c.journal.String())
		}
		refus := strings.Count(c.journal.String(), "not a script published by this distribution")
		if (cas.attendu == nil) != (refus == 1) || refus > 1 {
			t.Errorf("%s : refus dit %d fois au journal :\n%s", cas.nom, refus, c.journal.String())
		}
	}
}
