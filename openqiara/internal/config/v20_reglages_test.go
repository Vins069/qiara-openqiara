package config

// V20, lot 2 : les réglages nouveaux sont fermés par défaut, se lisent dans un
// fichier existant sans rien casser, et ne s'écrivent pas tant qu'ils ne
// servent pas (un retour à la V19 relit le même fichier).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func charge(t *testing.T, contenu string) *Store {
	t.Helper()
	p := filepath.Join(t.TempDir(), "openqiara.json")
	if contenu != "" {
		if err := os.WriteFile(p, []byte(contenu), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := NewStore(p)
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestReglagesV20FermesParDefaut(t *testing.T) {
	const v19 = `{"mqtt":{"broker":"tcp://h:1883"},"homekit":{"enabled":false},"rtsp":{"enabled":true},"admin":{},"web":{"enabled":true},"alarm":{"siren_sounds":"all"},"update":{"auto":false}}`
	for nom, contenu := range map[string]string{"sans fichier": "", "fichier de la V19": v19} {
		s := charge(t, contenu)
		if c := s.Get(); c.RTSP.AllowRemote || c.Web.AllowFraming || c.Network.DisableIPv6 || !c.WebEnabled() {
			t.Errorf("%s : réglage ouvert par défaut : %+v %+v", nom, c.RTSP, c.Web)
		}
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(s.path)
		if strings.Contains(string(b), "allow_") || strings.Contains(string(b), "ipv6") {
			t.Errorf("%s : réglage écrit sans avoir été choisi : %s", nom, b)
		}
	}
	s := charge(t, `{"rtsp":{"enabled":true,"allow_remote":true},"web":{"allow_framing":true}}`)
	if c := s.Get(); !c.RTSP.AllowRemote || !c.RTSP.Enabled || !c.Web.AllowFraming || !c.WebEnabled() {
		t.Errorf("réglages choisis non lus : %+v %+v", c.RTSP, c.Web)
	}
}
