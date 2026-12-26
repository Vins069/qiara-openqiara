package camera

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Ce que le gardien sait de hlcamd est gardé dans un petit fichier en mémoire
// vive (StateFile, /tmp/hlcamd.gardien), pour survivre à une relance du démon
// (mise à jour signée, relance par le surveillant de QIARA Plus) :
//
//   - la ligne de commande et l'environnement du dernier hlcamd vu en marche.
//     Sans cela, un démon relancé pendant que hlcamd manque le relançait avec
//     les options de repli, pas avec celles d'un post_boot.sh de l'utilisateur
//     (débit, image clé, bibliothèque préchargée). C'est la ligne retenue par
//     remember, et elle seule : là où le boot.sh est personnel, jamais celle
//     d'un hlcamd en vie depuis moins de MinUptime ;
//   - les relances déjà faites dans la fenêtre : trois par heure en tout, et
//     non trois par démarrage du démon.
//
// Le fichier est dans /tmp : il disparaît au redémarrage de la caméra, ce qui
// est voulu. Rien n'est écrit sur la carte. Il n'est relu qu'à coup sûr :
// fichier ordinaire (jamais un lien), à nous, que nous seuls pouvons écrire,
// petit, de ce démarrage de la caméra et du codec servi. Dans le doute il est
// ignoré, et le gardien fait comme sans lui.

// keeperState est le contenu de StateFile. Les instants sont des durées depuis
// le démarrage de la caméra (/proc/uptime), en secondes : l'horloge de la
// caméra saute de 1970 à l'heure réelle après le démarrage.
type keeperState struct {
	Boot   string    `json:"boot"`  // /proc/sys/kernel/random/boot_id, vide s'il est illisible
	Up     float64   `json:"up"`    // à l'enregistrement
	Codec  string    `json:"codec"` // codec servi
	Argv   []string  `json:"argv,omitempty"`
	Env    []string  `json:"env,omitempty"`
	Starts []float64 `json:"starts,omitempty"` // relances comptées dans la fenêtre
	// Ajouts de la V20 (Report) : absents d'un fichier de la V19, ignorés par elle.
	Restarts  int    `json:"restarts,omitempty"`
	Reason    string `json:"reason,omitempty"`
	NoPicture bool   `json:"no_picture,omitempty"`
}

const maxKeeperState = 64 << 10 // octets : une ligne de commande et un environnement tiennent en quelques centaines

func (k *HlcamdKeeper) bootID() string {
	return readTrim(filepath.Join(k.Proc, "sys", "kernel", "random", "boot_id"))
}

// save note l'état. Appelé par tick seulement (une seule tâche). Une erreur
// est dite une fois et n'empêche rien.
func (k *HlcamdKeeper) save() {
	up := k.uptime()
	if k.StateFile == "" || up <= 0 {
		return
	}
	now := k.now()
	rep := k.Report()
	st := keeperState{Boot: k.bootID(), Up: up.Seconds(), Codec: k.Codec, Argv: k.argv, Env: k.env,
		Restarts: rep.Restarts, Reason: rep.Reason, NoPicture: rep.NoPicture}
	for _, t := range k.starts {
		st.Starts = append(st.Starts, (up - now.Sub(t)).Seconds())
	}
	err := func() error {
		b, err := json.Marshal(st)
		if err != nil {
			return err
		}
		if len(b) > maxKeeperState {
			return errors.New("state too large")
		}
		tmp := k.StateFile + ".tmp"
		_ = os.Remove(tmp)
		f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
		if err != nil {
			return err
		}
		_, err = f.Write(b)
		if e := f.Close(); err == nil {
			err = e
		}
		if err == nil {
			err = os.Rename(tmp, k.StateFile)
		}
		if err != nil {
			_ = os.Remove(tmp)
		}
		return err
	}()
	if err != nil && !k.saidState {
		k.saidState = true
		k.Log.Warn("hlcamd keeper: state not kept, a restart of the daemon forgets it", "file", k.StateFile, "error", err)
	}
}

// load relit l'état laissé par le démon précédent. Appelé une fois, au premier
// passage de tick.
func (k *HlcamdKeeper) load() {
	up := k.uptime()
	if k.StateFile == "" || up <= 0 {
		return
	}
	st, err := k.readState()
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			k.Log.Warn("hlcamd keeper: state left by the previous daemon ignored", "file", k.StateFile, "error", err)
		}
		return
	}
	if st.Boot != k.bootID() || st.Up > up.Seconds()+1 || st.Up < 0 || st.Codec != k.Codec {
		k.Log.Info("hlcamd keeper: state of another boot or codec ignored", "file", k.StateFile)
		return
	}
	// La ligne de commande : même règle que pour un hlcamd vu en marche.
	if len(st.Argv) >= 2 && filepath.Base(st.Argv[0]) == "hlcamd" && lastCodec(st.Argv) == k.Codec {
		k.argv, k.env = st.Argv, cleanEnv(st.Env) // la V19 gardait tout
	}
	k.report(func(r *KeeperReport) {
		*r = KeeperReport{Restarts: max(0, st.Restarts), Reason: st.Reason, NoPicture: st.NoPicture}
	})
	now := k.now()
	for _, s := range st.Starts {
		ago := up - time.Duration(s*float64(time.Second))
		if ago < 0 || ago >= k.Window || len(k.starts) >= k.MaxStarts {
			continue
		}
		k.starts = append(k.starts, now.Add(-ago))
	}
	k.Log.Info("hlcamd keeper: state of the previous daemon read", "command", k.argv != nil, "starts", len(k.starts))
}

func (k *HlcamdKeeper) readState() (keeperState, error) {
	var st keeperState
	f, err := os.OpenFile(k.StateFile, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return st, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return st, err
	}
	sys, ok := fi.Sys().(*syscall.Stat_t)
	switch {
	case !fi.Mode().IsRegular():
		return st, errors.New("not a regular file")
	case !ok || int(sys.Uid) != os.Geteuid():
		return st, errors.New("not ours")
	case fi.Mode().Perm()&0o022 != 0:
		return st, errors.New("writable by others")
	case fi.Size() > maxKeeperState:
		return st, errors.New("too large")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxKeeperState+1))
	if err != nil {
		return st, err
	}
	if len(b) > maxKeeperState {
		return st, errors.New("too large")
	}
	return st, json.Unmarshal(b, &st)
}
