package main

// V20, lot 3, D-014 : l'IPv6 du Wi-Fi n'est coupé que si le fichier de réglages le demande, et jamais avec HomeKit.

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caligone/openqiara/internal/config"
)

func TestReglageIPv6(t *testing.T) {
	for _, c := range []struct {
		nom, reglages, reste, journal string
	}{
		{"par défaut", `{}`, "0\n", ""},
		{"demandé", `{"network":{"disable_ipv6":true}}`, "1\n", "IPv6 turned off"},
		{"demandé, HomeKit activé", `{"network":{"disable_ipv6":true},"homekit":{"enabled":true}}`, "0\n", "ignored"},
	} {
		d := t.TempDir()
		conf, proc := filepath.Join(d, "openqiara.json"), filepath.Join(d, "disable_ipv6")
		for p, s := range map[string]string{conf: c.reglages, proc: "0\n"} {
			if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		store := config.NewStore(conf)
		if err := store.Load(); err != nil {
			t.Fatal(err)
		}
		var journal bytes.Buffer
		applyIPv6(t.Context(), store.Get(), proc, time.Millisecond, slog.New(slog.NewTextHandler(&journal, nil)))
		if b, _ := os.ReadFile(proc); string(b) != c.reste {
			t.Errorf("%s : %q", c.nom, b)
		}
		if !strings.Contains(journal.String(), c.journal) || (c.journal == "") != (journal.Len() == 0) {
			t.Errorf("%s, journal : %s", c.nom, &journal)
		}
	}
}

// Pas de Wi-Fi, ou un noyau sans IPv6 : abandon, dit une fois, et aucun fichier créé.
func TestReglageIPv6SansInterface(t *testing.T) {
	var journal bytes.Buffer
	p := filepath.Join(t.TempDir(), "disable_ipv6")
	cfg := config.Config{Network: config.NetworkConfig{DisableIPv6: true}}
	applyIPv6(t.Context(), cfg, p, time.Millisecond, slog.New(slog.NewTextHandler(&journal, nil)))
	if _, err := os.Stat(p); err == nil {
		t.Error("fichier créé")
	}
	if strings.Count(journal.String(), "not turned off") != 1 {
		t.Errorf("journal : %s", &journal)
	}
}
