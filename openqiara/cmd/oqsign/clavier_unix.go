//go:build !windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
)

// readHidden lit une ligne au clavier sans l'afficher. Refuse une entrée qui n'est pas un terminal :
// une phrase passée par un tube reste dans l'historique ou dans un script.
func readHidden(in *os.File) (string, error) {
	stty := func(args ...string) (string, error) {
		c := exec.Command("stty", args...)
		c.Stdin = in
		b, err := c.Output()
		return strings.TrimSpace(string(b)), err
	}
	before, err := stty("-g")
	if err != nil {
		return "", errors.New("la phrase secrète se tape dans un terminal : lancer oqsign à la main")
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stop)
	if _, err := stty("-echo"); err != nil {
		return "", errors.New("impossible de masquer la phrase secrète dans ce terminal")
	}
	defer stty(before)
	done := make(chan struct{})
	defer close(done)
	go func() { // Ctrl-C : le terminal retrouve son affichage
		select {
		case <-stop:
			_, _ = stty(before)
			os.Exit(130)
		case <-done:
		}
	}()
	return readLine(in)
}
