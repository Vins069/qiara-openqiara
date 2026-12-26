// Package bootsh brings /data/boot.sh up to date (OpenQIARA Claude V19).
//
// The signed update replaces OpenQiara's binary and nothing else, so a
// correction of camera_boot.sh never reached the cameras that update by
// themselves. The daemon now carries its boot.sh and puts it in place, under
// conditions that leave no room for a camera that no longer boots:
//
//   - only over a boot.sh published by this distribution, recognized by its
//     SHA-256: a script edited by the user is never touched;
//   - only once this version is validated by Qiara Plus, so that a version
//     that fails its trial leaves nothing behind. Going back later by hand
//     keeps the newer boot.sh: it must always run the older versions too;
//   - the new file is written beside, synced, read back and checked by the
//     shell, then renamed over the old one: at any instant, a power cut
//     leaves one of the two complete scripts. The old one is kept;
//   - une fois le remplacement fait, un témoin est posé, avec l'empreinte du
//     script mis en place : un ancien script remis ensuite à la main depuis la
//     copie gardée n'est plus remplacé.
//   - le remplacement est un réglage (Enabled). Coupé, rien n'est écrit sur
//     /data, pas même la copie de l'ancien : le journal dit qu'un script plus
//     récent existe et comment l'installer, et State le dit à la page.
//
// It takes effect at the next boot; nothing is restarted for it.
package bootsh

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// Published are the boot.sh of the versions that can update themselves
// (V17 is the first), by SHA-256. A new boot.sh is added here when its version
// is packaged (TestPublishedSuitLePaquetPublie fails otherwise), and to
// BOOT_PUBLIES in installation/commun.sh, which a shell test compares to this.
var Published = map[string]string{
	"c401f128159167844861915d08c9f4bc079333f1f9e3ae1482babeb523ca91e6": "V17",
	"fc8638117c0fb1972335af4182bbbd41a8ec4697f903720f5b8d90de931e582a": "V18",
	"eb80d3057c2f782267763a8b53dc4c9dde9e6b41847e653030dc6a92679e1697": "V19",
}

// maxScript : taille au-delà de laquelle un fichier n'est pas lu comme un
// boot.sh (celui de la distribution fait une vingtaine de Kio).
const maxScript = 1 << 20

// Distribution dit si path est un boot.sh publié par la distribution : celui
// de cette version (current) ou l'un de Published, reconnu par son SHA-256,
// comme pour le remplacement. Faux dans tous les autres cas : script
// personnel ou modifié, fichier absent, illisible, trop gros, ou qui n'est pas
// un fichier ordinaire (un lien). Lecture seule, rien n'est écrit.
//
// Le gardien de hlcamd s'en sert (V19, CF-01) : sa ligne de commande de repli
// est celle de ces scripts-là. Sur une caméra dont le boot.sh est personnel,
// la ligne que ce script lance n'est pas connue, et rien n'est relancé sans
// une ligne vue en marche ; cette ligne n'y est retenue qu'une fois son
// hlcamd en vie depuis six minutes (lot D, LC-1).
func Distribution(path string, current []byte) bool {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxScript {
		return false
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 || len(b) > maxScript {
		return false
	}
	if len(current) > 0 && bytes.Equal(b, current) {
		return true
	}
	_, ours := Published[sum(b)]
	return ours
}

// Result of a look at boot.sh.
type Result int

const (
	NotYet   Result = iota // conditions not met, look again later
	Current                // already this version's
	Custom                 // not one of ours: left alone
	Replaced               // done
	Held                   // un script plus récent existe, mais le réglage est coupé : rien n'est écrit
)

// Updater replaces Path by New.
type Updater struct {
	Path   string // /data/boot.sh
	Backup string // /data/boot.sh.avant-v19
	// Done : témoin écrit une fois boot.sh remplacé (/data/boot.sh.pose-v19), son
	// empreinte dedans. Le nom ne change pas avec les versions : c'est elle qui compte.
	// Vide : pas de témoin (comportement d'avant).
	Done  string
	New   []byte
	Shell string // shell that checks the syntax: the script's own, /bin/bash
	// Validated tells whether this version is the one in service for good.
	Validated func() bool
	// Enabled : le réglage « remplacer boot.sh » (config, boot_script), relu à
	// chaque regard. Vide : toujours activé (comportement d'avant le réglage).
	Enabled func() bool
	Log     *slog.Logger

	// Lus et écrits par sync/atomic (des entiers nus : un Updater reste copiable).
	state    int32 // dernier résultat, pour State (0 : pas encore regardé)
	heldSaid int32 // 1 : la ligne « script plus récent, réglage coupé » est déjà au journal
}

// États rendus par State, pour la page de la caméra et Home Assistant.
const (
	StateUnknown  = "inconnu"    // pas encore regardé (premier regard 15 min après le lancement)
	StateWaiting  = "attente"    // version pas encore validée par QIARA Plus (ou QIARA Plus absent)
	StateCurrent  = "a-jour"     // boot.sh est celui de cette version
	StateCustom   = "personnel"  // script personnel, remis à la main, ou absent : jamais touché
	StateReplaced = "remplace"   // remplacé, en service au prochain démarrage de la caméra
	StateHeld     = "disponible" // un script plus récent existe, le réglage est coupé
	StateError    = "erreur"     // remplacement en échec (place sur /data ?), voir le journal
)

const stateErr = 100 // valeur interne de state pour une erreur

// State dit où en est boot.sh d'après le dernier regard.
func (u *Updater) State() string {
	switch v := atomic.LoadInt32(&u.state); v {
	case 0:
		return StateUnknown
	case stateErr:
		return StateError
	default:
		switch Result(v - 1) {
		case Current:
			return StateCurrent
		case Custom:
			return StateCustom
		case Replaced:
			return StateReplaced
		case Held:
			return StateHeld
		}
		return StateWaiting
	}
}

const minFree = 1 << 20 // bytes left free on /data

// maxFails : nombre d'essais finis par une erreur, de suite, au bout duquel
// boot.sh est laissé tel quel jusqu'au prochain démarrage du démon (le gardien
// de hlcamd couvre ce qui manque à l'ancien script).
const maxFails = 6

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// Run looks every period until boot.sh is settled one way or the other.
// Tant que la version n'est pas validée, il regarde de nouveau à la même
// cadence, sans rien écrire au journal. Après une erreur, l'attente double à
// chaque fois (every, 2x, 4x, puis 8x au plus) et il abandonne après maxFails
// erreurs de suite : une erreur qui ne peut pas disparaître (/data pleine ou
// en lecture seule) ne remplit plus le journal et n'use plus la carte.
func (u *Updater) Run(ctx context.Context, first, every time.Duration) {
	// Une panique ici ne doit pas arrêter le démon, passerelle de l'alarme :
	// elle est dite au journal, et boot.sh reste tel quel.
	defer func() {
		if p := recover(); p != nil {
			u.Log.Error("boot.sh not updated: task abandoned after a panic", "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
		}
	}()
	wait, fails, said := first, 0, ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		r, err := u.Once(ctx)
		switch {
		case err != nil:
			fails++
			if e := err.Error(); e != said { // la même erreur n'est dite qu'une fois
				said = e
				u.Log.Warn("boot.sh not updated", "error", err, "try", fails)
			}
			if fails >= maxFails {
				u.Log.Error("boot.sh not updated: given up until the next start of the daemon", "tries", fails, "error", err)
				return
			}
			wait = every << min(fails-1, 3)
		case r != NotYet && r != Held:
			return
		default:
			// pas encore validée, ou réglage coupé (il peut être activé par la
			// page) : nouveau regard à la même cadence, sans rien écrire
			wait, fails = every, 0
		}
	}
}

// Once makes one attempt.
func (u *Updater) Once(ctx context.Context) (Result, error) {
	r, err := u.once(ctx)
	if err != nil {
		atomic.StoreInt32(&u.state, stateErr)
	} else {
		atomic.StoreInt32(&u.state, int32(r)+1)
	}
	return r, err
}

func (u *Updater) once(ctx context.Context) (Result, error) {
	st, err := os.Lstat(u.Path)
	if errors.Is(err, os.ErrNotExist) {
		// un banc, un PC, une installation d'une autre sorte : rien à mettre à jour
		u.Log.Info("no boot.sh here: nothing to update", "path", u.Path)
		return Custom, nil
	}
	if err != nil {
		return NotYet, err
	}
	if !st.Mode().IsRegular() {
		return Custom, nil
	}
	old, err := os.ReadFile(u.Path)
	if err != nil {
		return NotYet, err
	}
	if bytes.Equal(old, u.New) {
		return Current, nil
	}
	from, ours := Published[sum(old)]
	if !ours {
		u.Log.Info("boot.sh is not one of the distribution's: left alone", "sha256", sum(old)[:12])
		return Custom, nil
	}
	// Déjà remplacé une fois, et un ancien script publié est de retour : il a
	// été remis à la main (cp boot.sh.avant-v19 boot.sh), il reste. Retirer le
	// témoin permet de nouveau la mise à jour. Le script en place est celui que
	// le témoin annonce, ou un plus récent (mise à niveau par SSH) : ce n'est pas
	// un retour, il suit les versions (S-01).
	if u.Done != "" {
		if _, err := os.Lstat(u.Done); err == nil && !stillOurs(u.Done, sum(old)) {
			u.Log.Info("boot.sh was updated once and an older one is back: put back by hand, left alone", "is", from, "done", u.Done)
			return Custom, nil
		}
	}
	if !u.Validated() {
		return NotYet, nil
	}
	// Réglage coupé : on s'arrête ici, avant toute écriture (ni copie de
	// l'ancien, ni fichier temporaire, ni témoin). Dit une fois au journal.
	if u.Enabled != nil && !u.Enabled() {
		if atomic.CompareAndSwapInt32(&u.heldSaid, 0, 1) {
			u.Log.Warn("boot.sh : un script de démarrage plus récent existe, il n'est PAS installé (réglage coupé, c'est le réglage d'origine). "+
				"Rien n'est à faire : cette version relance la vidéo elle-même. Pour l'installer quand même : page de la caméra, "+
				"Configuration, Mises à jour, « Script de démarrage » ; ou mise à niveau par SSH (README, étape 5b).",
				"en_place", from, "sha256", sum(old)[:12])
		}
		return Held, nil
	}
	atomic.StoreInt32(&u.heldSaid, 0)
	dir := filepath.Dir(u.Path)
	var fs syscall.Statfs_t
	if err := syscall.Statfs(dir, &fs); err != nil {
		return NotYet, err
	}
	if uint64(fs.Bavail)*uint64(fs.Bsize) < minFree {
		return NotYet, errors.New("no room on " + dir)
	}
	if _, err := os.Lstat(u.Backup); errors.Is(err, os.ErrNotExist) {
		if err := writeSynced(u.Backup+".tmp", old); err != nil {
			return NotYet, err
		}
		if err := os.Rename(u.Backup+".tmp", u.Backup); err != nil {
			return NotYet, err
		}
	} else if err != nil {
		return NotYet, err // jamais de remplacement sans savoir que l'ancien est gardé
	}
	tmp := u.Path + ".v19.tmp"
	defer os.Remove(tmp) // gone after the rename
	if err := writeSynced(tmp, u.New); err != nil {
		return NotYet, err
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(cctx, u.Shell, "-n", tmp).CombinedOutput(); err != nil {
		return NotYet, fmt.Errorf("syntax check: %w: %.200s", err, out)
	}
	// Edited while we worked?
	if again, err := os.ReadFile(u.Path); err != nil || !bytes.Equal(again, old) {
		return NotYet, errors.New("boot.sh changed meanwhile")
	}
	if err := os.Rename(tmp, u.Path); err != nil {
		return NotYet, err
	}
	// Le témoin, après le renommage : une coupure de courant entre les deux ne
	// vaut qu'un remplacement de plus, jamais un script incomplet.
	if u.Done != "" {
		if err := writeSynced(u.Done, []byte(sum(u.New)+"\n")); err != nil {
			u.Log.Warn("boot.sh updated, but not noted as done", "error", err)
		} else {
			_ = os.Chmod(u.Done, 0o644) // une note, pas un script
		}
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	u.Log.Warn("boot.sh updated, in use at the next start of the camera", "from", from, "backup", u.Backup)
	return Replaced, nil
}

// stillOurs : le script d'empreinte inPlace est celui que le témoin annonce, ou
// un script publié plus récent. Témoin illisible ou empreinte inconnue : faux.
func stillOurs(done, inPlace string) bool {
	b, err := os.ReadFile(done)
	if err != nil {
		return false
	}
	noted := string(bytes.TrimSpace(b))
	n, was := number(Published[inPlace]), number(Published[noted])
	return noted == inPlace || was > 0 && n > was
}

// number : 19 pour « V19 », 0 si ce n'est pas une version.
func number(v string) int {
	n, err := strconv.Atoi(strings.TrimPrefix(v, "V"))
	if err != nil {
		return 0
	}
	return n
}

// writeSynced writes an executable file, syncs it and reads it back.
func writeSynced(path string, b []byte) error {
	_ = os.Remove(path)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Chmod(0o755)
	}
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		var r *os.File
		if r, err = os.Open(path); err == nil {
			var got []byte
			got, err = io.ReadAll(r)
			_ = r.Close()
			if err == nil && !bytes.Equal(got, b) {
				err = errors.New(path + ": read back different")
			}
		}
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}
