package ota

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Les autorités embarquées (constat X-15). Si GitHub en change et que la caméra ne connaît pas la
// nouvelle, toutes les caméras restent sur « Dépôt injoignable » : le fichier doit rester récent.

const ageMax = 9 // mois

// Émettrices habituelles des certificats de github.com et de ses fichiers : jamais une seule, pour
// que GitHub puisse passer de l'une à l'autre.
var autoritesAttendues = []string{
	"USERTrust RSA Certification Authority", "USERTrust ECC Certification Authority",
	"Sectigo Public Server Authentication Root R46", "Sectigo Public Server Authentication Root E46",
	"ISRG Root X1", "ISRG Root X2",
	"DigiCert Global Root G2", "DigiCert Global Root G3",
}

var dateRe = regexp.MustCompile(`(?m)^## Certificate data from Mozilla as of: (.+)$`)

// controlerAutorites dit tout ce qui ne va pas dans un fichier d'autorités, à une date donnée.
func controlerAutorites(b []byte, now time.Time) (nombre int, ecarts []string) {
	mal := func(f string, a ...any) { ecarts = append(ecarts, fmt.Sprintf(f, a...)) }
	if m := dateRe.FindSubmatch(b); m == nil {
		mal("date du fichier introuvable")
	} else if d, err := time.Parse("Mon Jan _2 15:04:05 2006 MST", strings.TrimSpace(string(m[1]))); err != nil {
		mal("date du fichier illisible : %v", err)
	} else if now.After(d.AddDate(0, ageMax, 0)) {
		mal("fichier du %s : plus de %d mois", d.Format("02/01/2006"), ageMax)
	}
	noms := map[string]bool{}
	for rest := b; ; {
		var p *pem.Block
		if p, rest = pem.Decode(rest); p == nil {
			break
		}
		nombre++
		c, err := x509.ParseCertificate(p.Bytes)
		if err != nil { // AppendCertsFromPEM l'écarterait sans rien dire
			mal("autorité n° %d illisible : %v", nombre, err)
			continue
		}
		noms[c.Subject.CommonName] = true
		if now.After(c.NotAfter) {
			mal("%s : périmée depuis le %s", c.Subject.CommonName, c.NotAfter.Format("02/01/2006"))
		}
	}
	if n := bytes.Count(b, []byte("BEGIN CERTIFICATE")); n != nombre || n < 50 {
		mal("%d autorités lues sur %d", nombre, n)
	}
	for _, a := range autoritesAttendues {
		if !noms[a] {
			mal("autorité absente : %s", a)
		}
	}
	return nombre, ecarts
}

func TestAutoritesEmbarquees(t *testing.T) {
	n, ecarts := controlerAutorites(caBundle, time.Now())
	for _, e := range ecarts {
		t.Error(e)
	}
	if len(ecarts) > 0 {
		t.Log("à refaire : https://curl.se/ca/cacert.pem, empreinte dans cacert.pem.sha256, puis lire ce qui part et ce qui arrive")
	}
	t.Logf("%d autorités", n)
}

// Le contrôle lui-même : vieux fichier, autorité perdue, fichier coupé.
func TestControleDesAutorites(t *testing.T) {
	jour := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	pem1 := bytes.Index(caBundle, []byte("-----BEGIN"))
	sans := func(nom string) []byte { // le fichier sans l'autorité qui porte ce titre
		i := bytes.Index(caBundle, []byte("\n"+nom+"\n"))
		if i < 0 {
			t.Fatalf("titre absent : %s", nom)
		}
		j := i + bytes.Index(caBundle[i:], []byte("-----END CERTIFICATE-----\n")) + len("-----END CERTIFICATE-----\n")
		return append(append([]byte{}, caBundle[:i+1]...), caBundle[j:]...)
	}
	for _, c := range []struct {
		nom, attendu string
		b            []byte
		quand        time.Time
	}{
		{"dix mois plus tard", "plus de 9 mois", caBundle, jour.AddDate(0, 10, 0)},
		{"sans date", "date du fichier introuvable", caBundle[pem1:], jour},
		{"autorité perdue", "autorité absente : ISRG Root X1", sans("ISRG Root X1"), jour},
		{"coupé", "autorités lues sur", caBundle[:len(caBundle)-200], jour},
	} {
		if _, e := controlerAutorites(c.b, c.quand); !strings.Contains(strings.Join(e, "\n"), c.attendu) {
			t.Errorf("%s : %q attendu, reçu %q", c.nom, c.attendu, e)
		}
	}
}

// Le client de la mise à jour ne croit que ce fichier, jamais les autorités de la machine.
func TestClientAutoritesEmbarqueesSeules(t *testing.T) {
	tr := NewHTTPClient(time.Second).Transport.(*http.Transport)
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caBundle) || !tr.TLSClientConfig.RootCAs.Equal(pool) {
		t.Fatal("le client n'utilise pas exactement les autorités embarquées")
	}
	if tr.TLSClientConfig.InsecureSkipVerify || (tr.TLSClientConfig.MinVersion != 0 && tr.TLSClientConfig.MinVersion < tls.VersionTLS12) {
		t.Fatal("contrôle du certificat affaibli")
	}
}
