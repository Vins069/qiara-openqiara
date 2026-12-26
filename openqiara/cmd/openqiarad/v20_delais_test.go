package main

// V20, lot 3, G-17 : une commande du constructeur qui ne rend pas la main ne retient plus rien. Si « fbxupstartctl »
// restait bloqué, le chien de garde n'était jamais nourri et la caméra redémarrait en boucle.

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCommandeExterneBloquee(t *testing.T) {
	d := t.TempDir()
	// un enfant garde la sortie ouverte : tuer la commande ne suffit pas
	if err := os.WriteFile(filepath.Join(d, "fbxupstartctl"), []byte("#!/bin/sh\nsleep 60 &\nsleep 60\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", d+":"+os.Getenv("PATH"))
	old, oldWait := commandTimeout, commandWait
	commandTimeout, commandWait = 300*time.Millisecond, 200*time.Millisecond
	defer func() { commandTimeout, commandWait = old, oldWait }()
	debut := time.Now()
	if err := upstart("stop", "watchdog"); err == nil {
		t.Error("commande bloquée rendue comme réussie")
	}
	if d := time.Since(debut); d > 2*time.Second {
		t.Errorf("retenu %v", d)
	}
	if old != 10*time.Second || oldWait != 2*time.Second {
		t.Errorf("délais %v et %v", old, oldWait)
	}
}
