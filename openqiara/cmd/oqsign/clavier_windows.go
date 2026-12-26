package main

import (
	"errors"
	"os"
	"os/signal"
	"syscall"
)

const enableEchoInput = 0x4

// readHidden lit une ligne au clavier sans l'afficher (voir clavier_unix.go).
func readHidden(in *os.File) (string, error) {
	h := syscall.Handle(in.Fd())
	var before uint32
	if err := syscall.GetConsoleMode(h, &before); err != nil {
		return "", errors.New("la phrase secrète se tape dans une console : lancer oqsign à la main, dans PowerShell ou l'invite de commandes")
	}
	setMode := syscall.NewLazyDLL("kernel32.dll").NewProc("SetConsoleMode")
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	defer signal.Stop(stop)
	if ok, _, _ := setMode.Call(uintptr(h), uintptr(before&^enableEchoInput)); ok == 0 {
		return "", errors.New("impossible de masquer la phrase secrète dans cette console")
	}
	restore := func() { _, _, _ = setMode.Call(uintptr(h), uintptr(before)) }
	defer restore()
	done := make(chan struct{})
	defer close(done)
	go func() { // Ctrl-C : la console retrouve son affichage
		select {
		case <-stop:
			restore()
			os.Exit(130)
		case <-done:
		}
	}()
	return readLine(in)
}
