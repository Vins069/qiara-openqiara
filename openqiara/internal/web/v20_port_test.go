package web

// V20, lot 2, constat G-15 : port de la page occupé au démarrage. La page
// vient dès qu'il se libère, sans attendre une relance de la caméra.

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestPortDeLaPageOccupe(t *testing.T) {
	autre, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := autre.Addr().String()
	s, _ := maison(t, "", "192.168.1.20/24")
	if err := s.Start(addr); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	_ = autre.Close()
	d := time.Now()
	var code int
	for code != http.StatusOK && time.Since(d) < 8*time.Second {
		if code, _, err = page(addr, ""); err != nil {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if code != http.StatusOK {
		t.Fatalf("port libéré depuis %v, toujours pas de page : %v", time.Since(d).Round(time.Second), err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}

// Arrêté pendant qu'il attend le port, le serveur ne le prend plus ensuite.
func TestArretPendantLAttenteDuPort(t *testing.T) {
	autre, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s, _ := maison(t, "", "192.168.1.20/24")
	if err := s.Start(autre.Addr().String()); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if err := s.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	_ = autre.Close()
	time.Sleep(portRetry + 500*time.Millisecond)
	if ln, err := net.Listen("tcp", autre.Addr().String()); err != nil {
		t.Errorf("port repris après l'arrêt : %v", err)
	} else {
		_ = ln.Close()
	}
}
