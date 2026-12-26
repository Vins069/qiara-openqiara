// fakeapp : fausse application OpenQiara du banc ARM (suites distribution, essai, setup de QIARA Plus).
// Elle ouvre le port de -web, ecrit la sante lue par qp-guard, et se comporte selon main.mode :
// sain, crash (sort aussitot), fige (n'ecrit jamais sa sante).
package main

import (
	"flag"
	"fmt"
	"net"
	"os"
	"strings"
	"time"
)

var (
	mode    = "sain"
	version = "v1"
)

func sante(run string) {
	b, _ := os.ReadFile("/proc/uptime")
	up := strings.SplitN(string(b), ".", 2)[0]
	s := fmt.Sprintf("ts=%d\nup=%s\nmqtt=1\nmqtt_broker=1\napp_ok=1\n", time.Now().Unix(), up)
	if os.WriteFile(run+"/health.tmp", []byte(s), 0o644) == nil {
		_ = os.Rename(run+"/health.tmp", run+"/health")
	}
}

func main() {
	v := flag.Bool("version", false, "")
	web := flag.String("web", ":80", "")
	for _, n := range []string{"log", "log-level", "config", "log-max-mb", "log-max-backups"} {
		flag.String(n, "", "")
	}
	flag.Parse()
	if *v {
		fmt.Println("fakeapp " + version)
		return
	}
	if mode == "crash" {
		os.Exit(3)
	}
	run := os.Getenv("QP_RUN")
	if run == "" {
		run = "/tmp/qp"
	}
	_ = os.MkdirAll(run, 0o755)
	if l, err := net.Listen("tcp", *web); err == nil {
		defer l.Close()
	}
	if mode != "fige" {
		sante(run)
	}
	for {
		time.Sleep(time.Second)
		if mode != "fige" {
			sante(run)
		}
	}
}
