package qplus

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidated(t *testing.T) {
	for _, c := range []struct {
		running, active string
		trial, guard    bool
		want            bool
	}{
		{"good", "good", false, true, true},
		{"good", "good", true, true, false}, // the next version is on trial
		{"new", "new", true, true, false},   // on trial
		{"new", "new", false, true, false},
		{"new", "good", false, true, true}, // promoted, not restarted yet
		{"prev", "prev", false, true, false},
		{"factory", "factory", false, true, false},
		{"", "", false, true, false},
		{"good", "good", false, false, false}, // Qiara Plus not installed
	} {
		d := t.TempDir()
		p := Paths{State: d, Guard: filepath.Join(d, "qp-guard")}
		put := func(n, s string) {
			if err := os.WriteFile(filepath.Join(d, n), []byte(s+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if c.guard {
			put("qp-guard", "")
		}
		if c.trial {
			put("trial", "")
		}
		if c.running != "" {
			put("running_slot", c.running)
			put("active", c.active)
		}
		if got := p.Validated(); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}
