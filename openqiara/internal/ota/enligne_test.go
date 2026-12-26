//go:build enligne

package ota

import (
	"bytes"
	"io"
	"net/http"
	"testing"
	"time"
)

// Vraie connexion à GitHub avec les seules autorités embarquées. À la demande (avant une publication),
// depuis un poste sans mandataire :
//
//	go test -tags enligne -run TestVraieConnexionGitHub -v ./internal/ota
//
// Elle lit le manifeste public, en suivant la redirection vers le serveur de fichiers.
func TestVraieConnexionGitHub(t *testing.T) {
	c := NewHTTPClient(30 * time.Second)
	voir := func(r *http.Response) {
		for _, ch := range r.TLS.VerifiedChains {
			t.Logf("%s, autorité : %s", r.Request.URL.Host, ch[len(ch)-1].Subject.CommonName)
		}
	}
	c.CheckRedirect = func(r *http.Request, _ []*http.Request) error { voir(r.Response); return nil }
	resp, err := c.Get("https://github.com/Vins069/qiara-openqiara/releases/latest/download/update.json")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	voir(resp)
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || resp.StatusCode != http.StatusOK || !bytes.Contains(b, []byte(`"seq"`)) {
		t.Fatalf("réponse %d, %d octets, %v", resp.StatusCode, len(b), err)
	}
}
