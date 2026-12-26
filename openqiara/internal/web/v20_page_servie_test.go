//go:build essaipage

package web

// Le vrai serveur de la page, avec une fausse caméra, pour essai-page.py : il
// attend que son entrée standard se ferme. Hors de « go test » ordinaire
// (étiquette essaipage), donc absent des nombres de la suite.
//
//	go test -tags essaipage -c -o /tmp/page-servie ./internal/web
//	(cd internal/web && /tmp/page-servie -test.run TestPageServie)

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"testing"

	"github.com/caligone/openqiara/internal/camera"
	"github.com/caligone/openqiara/internal/config"
)

func TestPageServie(t *testing.T) {
	s, _ := newTestServerAndMux(t, []camera.Sensor{{ID: 1, Type: "DWS"}})
	s.staticFS = os.DirFS("../../web")
	if err := s.store.Update(func(c *config.Config) { c.Web.AllowFraming = os.Getenv("OQ_CADRE") == "1" }); err != nil {
		t.Fatal(err)
	}
	s.mqttCB.OnAlarmCommand = func(_ context.Context, cmd string) { fmt.Println("ORDRE", cmd) }
	mux, err := s.routes()
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := s.httpServer("", s.handler(mux))
	go func() { _ = srv.Serve(s.listen(ln, maxConns)) }()
	fmt.Println("PAGE", ln.Addr())
	_, _ = io.Copy(io.Discard, os.Stdin)
	_ = srv.Close()
}
