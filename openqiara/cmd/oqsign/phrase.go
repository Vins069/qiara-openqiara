package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"golang.org/x/crypto/scrypt"
)

// Fichier de clé protégé par une phrase secrète (V20, X-05), en quatre lignes : l'en-tête, le coût de
// scrypt (puissance de 2), le sel, puis la graine chiffrée (AES-256-GCM). Les trois premières sont
// contrôlées avec la graine. Un oqsign d'avant la V20 refuse ce fichier (« format inattendu »).
const (
	sealedHeader = "openqiara-claude-update-key-v2"
	minPhrase    = 12
)

// scryptLogN : 2^17, soit 128 Mio et une demi-seconde par phrase essayée. Écrit dans le fichier.
var scryptLogN = 17

// askPhrase demande une phrase au clavier, sans l'afficher. Remplacée par les essais.
var askPhrase = func(prompt string) (string, error) {
	fmt.Fprint(os.Stderr, prompt)
	s, err := readHidden(os.Stdin)
	fmt.Fprintln(os.Stderr)
	return s, err
}

// readLine lit une ligne octet par octet : rien n'est pris de la question suivante.
func readLine(r io.Reader) (string, error) {
	var b []byte
	c := make([]byte, 1)
	for len(b) < 1024 {
		n, err := r.Read(c)
		if n == 1 {
			if c[0] == '\n' {
				return strings.TrimSuffix(string(b), "\r"), nil
			}
			b = append(b, c[0])
		}
		if err != nil {
			return "", fmt.Errorf("phrase secrète non lue : %w", err)
		}
	}
	return "", errors.New("phrase secrète trop longue")
}

// newPhrase demande deux fois une phrase nouvelle.
func newPhrase() (string, error) {
	p, err := askPhrase(fmt.Sprintf("Phrase secrète (%d caractères au moins, par exemple cinq mots tirés au hasard) : ", minPhrase))
	if err != nil {
		return "", err
	}
	if len(p) < minPhrase {
		return "", fmt.Errorf("phrase secrète trop courte : %d caractères au moins", minPhrase)
	}
	for _, c := range p {
		if c < ' ' || c > '~' { // un « é » ne s'écrit pas en mêmes octets partout : la clé deviendrait illisible ailleurs
			return "", errors.New("phrase secrète : seulement des lettres sans accent, des chiffres, des espaces et des signes courants, pour pouvoir la retaper sur un autre ordinateur")
		}
	}
	again, err := askPhrase("La même, une seconde fois : ")
	if err != nil {
		return "", err
	}
	if again != p {
		return "", errors.New("les deux phrases secrètes sont différentes")
	}
	return p, nil
}

func sealer(phrase string, logN int, salt []byte) (cipher.AEAD, error) {
	k, err := scrypt.Key([]byte(phrase), salt, 1<<logN, 8, 1, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// sealKey rend le contenu du fichier d'une clé protégée par phrase.
func sealKey(priv ed25519.PrivateKey, phrase string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	aead, err := sealer(phrase, scryptLogN, salt)
	if err != nil {
		return "", err
	}
	head := sealedHeader + "\n" + strconv.Itoa(scryptLogN) + "\n" + base64.StdEncoding.EncodeToString(salt) + "\n"
	return head + base64.StdEncoding.EncodeToString(aead.Seal(nil, nil, priv.Seed(), []byte(head))) + "\n", nil
}

// openKey ouvre une clé protégée. lines : les quatre lignes du fichier.
func openKey(lines []string, phrase string) (ed25519.PrivateKey, error) {
	bad := errors.New("fichier de clé privée illisible (format inattendu)")
	if len(lines) != 4 || lines[0] != sealedHeader {
		return nil, bad
	}
	logN, err := strconv.Atoi(lines[1])
	if err != nil || logN < 10 || logN > 20 { // 20 : 1 Gio, au-delà un fichier abîmé bloquerait l'ordinateur
		return nil, bad
	}
	salt, err1 := base64.StdEncoding.DecodeString(lines[2])
	box, err2 := base64.StdEncoding.DecodeString(lines[3])
	if err1 != nil || err2 != nil {
		return nil, bad
	}
	aead, err := sealer(phrase, logN, salt)
	if err != nil {
		return nil, err
	}
	seed, err := aead.Open(nil, nil, box, []byte(strings.Join(lines[:3], "\n")+"\n"))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("phrase secrète fausse, ou fichier de clé abîmé")
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

// writeKey crée le fichier d'une clé, protégée par phrase (vide : en clair), sans jamais écraser.
func writeKey(path string, priv ed25519.PrivateKey, phrase string) error {
	body := keyHeader + "\n" + base64.StdEncoding.EncodeToString(priv.Seed()) + "\n"
	if phrase != "" {
		var err error
		if body, err = sealKey(priv, phrase); err != nil {
			return err
		}
	}
	// O_EXCL : jamais d'écrasement d'une clé existante ; 0600 dès la création (pas de fenêtre lisible).
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("%w (un fichier de clé existant n'est jamais écrasé)", err)
	}
	_, werr := f.WriteString(body)
	if err := errors.Join(werr, f.Sync(), f.Close()); err != nil {
		os.Remove(path)
		return fmt.Errorf("écriture impossible : %w", err)
	}
	return nil
}

func cmdProtect(args []string, out io.Writer) error {
	fs := newFlags("protect")
	path := fs.String("key", "", "fichier de clé privée actuel")
	dest := fs.String("out", "", "fichier à créer, protégé par une phrase secrète")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *path == "" || *dest == "" {
		return errors.New("protect : -key FICHIER et -out NOUVEAU_FICHIER obligatoires")
	}
	priv, err := loadPrivate(*path, io.Discard)
	if err != nil {
		return err
	}
	phrase, err := newPhrase()
	if err != nil {
		return err
	}
	if err := writeKey(*dest, priv, phrase); err != nil {
		return fmt.Errorf("protect : %w", err)
	}
	// Relu avant de dire que l'ancien fichier peut partir.
	b, err := os.ReadFile(*dest)
	if err != nil {
		return err
	}
	if got, err := openKey(strings.Fields(string(b)), phrase); err != nil || !got.Equal(priv) {
		return fmt.Errorf("protect : %s ne se relit pas ; garder l'ancien fichier (%v)", *dest, err)
	}
	pub := priv.Public().(ed25519.PublicKey)
	fmt.Fprintf(out, "Même clé, protégée par la phrase secrète : %s (relu, empreinte %s).\n", *dest, fingerprint(pub))
	fmt.Fprintf(out, "Sans la phrase, ce fichier ne sert à rien : la noter hors ligne, ailleurs que le fichier.\n")
	fmt.Fprintf(out, "%s n'a pas été touché. Une fois « oqsign pubkey -key %s » réussi, le supprimer, avec toutes ses copies sans phrase.\n", *path, *dest)
	return nil
}
