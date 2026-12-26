package bootsh

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/caligone/openqiara/scripts"
)

func rig(t *testing.T, content string) (*Updater, *bool) {
	d := t.TempDir()
	ok := true
	u := &Updater{Path: filepath.Join(d, "boot.sh"), Backup: filepath.Join(d, "boot.sh.avant-v19"), New: scripts.CameraBoot,
		Shell: "/bin/bash", Validated: func() bool { return ok }, Log: slog.New(slog.DiscardHandler)}
	if err := os.WriteFile(u.Path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	return u, &ok
}

func once(t *testing.T, u *Updater, want Result, wantErr bool) {
	t.Helper()
	r, err := u.Once(context.Background())
	if r != want || (err != nil) != wantErr {
		t.Fatalf("result %v, error %v; want %v, error %v", r, err, want, wantErr)
	}
	left, _ := filepath.Glob(filepath.Dir(u.Path) + "/*.tmp")
	if len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}

func published(t *testing.T, content string) {
	Published[sum([]byte(content))] = "essai"
	t.Cleanup(func() { delete(Published, sum([]byte(content))) })
}

func same(t *testing.T, path, want string) {
	t.Helper()
	if b, _ := os.ReadFile(path); string(b) != want {
		t.Fatalf("%s changed", path)
	}
}

func TestReplacesAPublishedOne(t *testing.T) {
	published(t, "#!/bin/bash\n")
	u, ok := rig(t, "#!/bin/bash\n")
	*ok = false
	once(t, u, NotYet, false) // still on trial
	same(t, u.Path, "#!/bin/bash\n")
	*ok = true
	once(t, u, Replaced, false)
	same(t, u.Path, string(scripts.CameraBoot))
	same(t, u.Backup, "#!/bin/bash\n")
	if st, _ := os.Stat(u.Path); st.Mode().Perm() != 0o755 {
		t.Fatalf("mode %v", st.Mode())
	}
	once(t, u, Current, false)
}

func TestLeavesACustomOneAlone(t *testing.T) {
	u, _ := rig(t, "#!/bin/bash\n# mine\n")
	once(t, u, Custom, false)
	same(t, u.Path, "#!/bin/bash\n# mine\n")
	if _, err := os.Stat(u.Backup); err == nil {
		t.Fatal("backup made for nothing")
	}
}

func TestLeavesALinkAlone(t *testing.T) {
	u, _ := rig(t, "x")
	_ = os.Rename(u.Path, u.Path+".real")
	_ = os.Symlink(u.Path+".real", u.Path)
	once(t, u, Custom, false)
}

func TestRefusesABrokenScript(t *testing.T) {
	published(t, "a")
	u, _ := rig(t, "a")
	u.New = []byte("#!/bin/bash\nif true; then\n")
	once(t, u, NotYet, true)
	same(t, u.Path, "a")
}

func TestKeepsTheFirstBackup(t *testing.T) {
	published(t, "a")
	u, _ := rig(t, "a")
	_ = os.WriteFile(u.Backup, []byte("older"), 0o755)
	once(t, u, Replaced, false)
	same(t, u.Backup, "older")
}

// The embedded script must not be listed as an older one (the last published
// is fine: a version may keep its boot.sh, as V20 does), and must be whole.
func TestEmbedded(t *testing.T) {
	t.Logf("boot.sh of this version: %s", sum(scripts.CameraBoot))
	last := 0
	for _, v := range Published {
		last = max(last, number(v))
	}
	if v, ok := Published[sum(scripts.CameraBoot)]; ok && number(v) != last {
		t.Fatalf("the embedded boot.sh is %s's, the last published is V%d's", v, last)
	}
	if !bytes.HasPrefix(scripts.CameraBoot, []byte("#!/bin/bash\n")) || len(scripts.CameraBoot) < 10000 {
		t.Fatal("embedded boot.sh damaged")
	}
}
