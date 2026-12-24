// Faux openqiarad du banc d'essai des scripts (essais/scripts-camera). Il ne fait rien : il reste en marche, ou il
// s'arrête aussitôt quand il est construit avec -X main.mode=meurt (une version qui ne tient pas en marche).
package main

import (
	"fmt"
	"os"
	"time"
)

var (
	mode    = "tient"
	version = "ancien"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-version" {
		fmt.Println("openqiarad faux-" + version)
		return
	}
	if f, err := os.OpenFile("/tmp/banc/openqiarad.lances", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintf(f, "%s pid=%d version=%s\n", time.Now().Format("15:04:05"), os.Getpid(), version)
		f.Close()
	}
	if mode == "meurt" {
		time.Sleep(200 * time.Millisecond)
		os.Exit(3)
	}
	for {
		time.Sleep(time.Hour)
	}
}
