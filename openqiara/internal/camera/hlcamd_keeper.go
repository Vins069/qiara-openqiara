package camera

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// HlcamdKeeper starts hlcamd again when it is gone (OpenQIARA Claude V19).
//
// camera_boot.sh starts hlcamd once, and nothing supervises it afterwards.
// Before V18 it was not even started when the Wi-Fi driver reset during the
// boot (no MAC to read at that moment): no video, and Qiara Plus's guard
// restarted the camera after 10 minutes, up to three times in six hours. The
// keeper lives in the daemon so that a signed update, which replaces this
// binary only, brings the repair to cameras with an older boot.sh.
//
// It is patient, on purpose:
//   - nothing before MinUptime: boot.sh, then a post_boot.sh of the user's,
//     stop and start hlcamd during the boot;
//   - nothing before AbsentFor of continuous absence: an hlcamd started too
//     soon after the previous one dies at init and leaves the video input
//     stuck until the next restart of the camera;
//   - MaxStarts per Window: past that the guard's restart of the camera
//     remains the repair, as before;
//   - an hlcamd started here that gives no picture is stopped, and none is
//     started again for a Window: alive but blind, it would hide the fault
//     from the guard, which only sees that the process is there. S'il est
//     encore là Grace après le SIGTERM, il est tué (SIGKILL) ;
//   - nothing while PauseFile exists: touch it to stop hlcamd by hand. La
//     pause est dite au journal ; elle ne survit pas au redémarrage de la
//     caméra (/tmp), et le surveillant de QIARA Plus ne la connaît pas.
//
// A command line is remembered only while hlcamd runs. Elle est gardée dans
// StateFile, avec les relances déjà faites : un démon relancé pendant que
// hlcamd manque s'en sert. Si aucun démon n'a vu hlcamd tourner depuis le
// démarrage de la caméra, les options de la configuration servent (Options) :
// c'est la relance « de repli », avec la ligne de camera_boot.sh. Elle n'est
// faite que si le boot.sh en place est un script publié par la distribution
// (FallbackOK). Sur une caméra dont le boot.sh est personnel, le gardien ne
// rejoue que des lignes vues en marche ; sinon il ne fait rien, le dit une
// fois au journal, et la caméra se comporte comme en V18.
//
// Sur cette même caméra à boot.sh personnel, la ligne d'un hlcamd n'est
// retenue qu'une fois ce processus en vie depuis MinUptime (son âge, lu dans
// /proc, pas la durée de marche de la caméra). Un tel boot.sh lance souvent un
// premier hlcamd qu'un script de l'utilisateur tue et relance peu après avec
// d'autres réglages (débit) : si cette relance échoue, la première ligne ne
// doit pas revenir à sa place. Une ligne plus jeune n'est ni retenue, ni
// notée dans StateFile, ni rejouée ; la ligne déjà retenue reste valable tant
// qu'aucune plus récente n'a cet âge. Âge illisible : rien n'est retenu.
type HlcamdKeeper struct {
	Bin       string // /usr/bin/hlcamd
	Proc      string // /proc
	EUPIDFile string // /tmp/key.eupid
	MACFile   string // /sys/class/net/ssv0/address
	LogFile   string // /data/hlcamd.log
	PauseFile string // /tmp/hlcamd.arret
	// StateFile garde, en mémoire vive, ce que le gardien sait d'une relance du
	// démon à l'autre (hlcamd_keeper_state.go). Vide : rien n'est gardé.
	StateFile string // /tmp/hlcamd.gardien

	// Codec is the codec served, "h264" or "h265": a command line seen
	// running is remembered only if it asks for this codec.
	Codec string
	// Options are the video options of the configuration, as camera_boot.sh
	// builds them; used when no command line could be remembered. iv est la
	// valeur de --iv-detection (« 0 » ou « 1 »), video la fin de la ligne :
	// débit, image clé, puis les options du fichier /data/hlcamd_options
	// (BootLine les met à la place où camera_boot.sh les met).
	Options func() (iv string, video []string)
	// FallbackOK dit si la relance de repli est permise : le boot.sh en place
	// est un script publié par la distribution (bootsh.Distribution), relu à
	// chaque fois. nil : toujours permise. La ligne mémorisée d'un hlcamd vu
	// en marche est toujours rejouée telle quelle ; là où le repli n'est pas
	// permis, elle n'est mémorisée qu'une fois ce hlcamd en vie depuis
	// MinUptime (remember).
	FallbackOK func() bool
	// OnStart is called a little after a new hlcamd appeared, whoever
	// started it: hlcamd starts paused.
	OnStart func(ctx context.Context)
	// Check tells whether the picture is back after a start of ours; nil
	// too when there is nothing to see (shutter closed).
	Check func(ctx context.Context) error

	// Grace : délai laissé à un hlcamd arrêté (SIGTERM) avant de le tuer (SIGKILL).
	// MinUptime sert deux fois : rien n'est relancé avant cette durée de marche
	// de la caméra, et, là où le boot.sh est personnel, la ligne d'un hlcamd
	// n'est retenue qu'une fois ce processus en vie depuis cette durée.
	Every, MinUptime, AbsentFor, Settle, Window, Grace time.Duration
	MaxStarts                                          int
	Log                                                *slog.Logger

	now    func() time.Time
	uptime func() time.Duration
	start  func(argv, env []string) (int, error)
	signal func(pid int, sig syscall.Signal) error

	pid        int
	seen       bool // an hlcamd was seen at least once, or the first look is over
	argv, env  []string
	young      int // pid du hlcamd dont la ligne attend d'avoir l'âge (0 : aucun)
	goneSince  time.Time
	starts     []time.Time
	ours       int          // pid of the hlcamd started here
	blind      atomic.Int64 // pid de celui qui n'a pas donné d'image : arrêté (0 : aucun)
	saidBudget bool
	saidPause  bool
	saidWait   bool
	saidStuck  bool
	saidState  bool
	noFallback int // regards de suite sans repli permis (boot.sh personnel)

	// OnReport est appelé quand Report a changé. Il ne doit pas attendre.
	OnReport func()
	repMu    sync.Mutex
	rep      KeeperReport
}

// KeeperReport : ce que le gardien a fait depuis le démarrage de la caméra,
// pour Home Assistant (V20, D-002, E1-14).
type KeeperReport struct {
	Restarts  int    // relances de hlcamd
	Reason    string // le dernier geste, en clair
	NoPicture bool   // un hlcamd relancé n'a pas donné d'image : arrêté, et aucun autre n'est là depuis
}

// Report rend le compte rendu du moment.
func (k *HlcamdKeeper) Report() KeeperReport {
	k.repMu.Lock()
	defer k.repMu.Unlock()
	return k.rep
}

func (k *HlcamdKeeper) report(change func(*KeeperReport)) {
	k.repMu.Lock()
	before := k.rep
	change(&k.rep)
	changed := k.rep != before
	k.repMu.Unlock()
	if changed && k.OnReport != nil {
		k.OnReport()
	}
}

// NewHlcamdKeeper returns a keeper with the camera's paths and delays.
func NewHlcamdKeeper(codec string, options func() (iv string, video []string), onStart func(context.Context), logger *slog.Logger) *HlcamdKeeper {
	k := &HlcamdKeeper{
		Bin: "/usr/bin/hlcamd", Proc: "/proc", EUPIDFile: "/tmp/key.eupid",
		MACFile: "/sys/class/net/ssv0/address", LogFile: "/data/hlcamd.log",
		PauseFile: "/tmp/hlcamd.arret", StateFile: "/tmp/hlcamd.gardien",
		Codec: codec, Options: options, OnStart: onStart,
		Every: 10 * time.Second, MinUptime: 6 * time.Minute, AbsentFor: time.Minute,
		Settle: 10 * time.Second, Window: time.Hour, Grace: 15 * time.Second, MaxStarts: 3,
		Log: logger, now: time.Now,
	}
	k.uptime = k.readUptime
	k.start = k.launch
	k.signal = func(pid int, sig syscall.Signal) error { return syscall.Kill(pid, sig) }
	return k
}

// Run looks at hlcamd until ctx ends. It returns at once where there is no
// hlcamd at all (a PC, a test bench).
func (k *HlcamdKeeper) Run(ctx context.Context) {
	if _, err := os.Stat(k.Bin); err != nil {
		return
	}
	defer k.recovered("run")
	t := time.NewTicker(k.Every)
	defer t.Stop()
	for {
		k.tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (k *HlcamdKeeper) tick(ctx context.Context) {
	first := !k.seen
	k.seen = true
	if first {
		k.load() // ce que le démon précédent savait
	}
	pid, err := k.find()
	if errors.Is(err, errStuck) && !k.saidStuck {
		k.saidStuck = true
		k.Log.Error("hlcamd is dying and still holds the video input: not started again")
	}
	if err != nil {
		k.goneSince = time.Time{} // /proc unreadable, or hlcamd not quite gone: no conclusion
		return
	}
	k.saidStuck = false
	if pid != 0 {
		if !k.goneSince.IsZero() {
			k.Log.Info("hlcamd running", "pid", pid)
		}
		k.goneSince, k.saidWait, k.saidPause, k.noFallback = time.Time{}, false, false, 0
		// Un autre hlcamd que l'aveugle tourne : cette panne-là est finie, le
		// drapeau ne doit pas servir à la suivante.
		if b := k.blind.Load(); b != 0 && int(b) != pid {
			k.blind.CompareAndSwap(b, 0)
		}
		if int(k.blind.Load()) != pid {
			k.report(func(r *KeeperReport) { r.NoPicture = false })
		}
		k.remember(pid)
		if pid != k.pid {
			k.pid = pid
			if !first { // at start, main resumes or pauses the streams itself
				k.started(ctx, pid, pid == k.ours)
			}
		}
		return
	}
	now := k.now()
	if k.goneSince.IsZero() {
		k.goneSince = now
		k.Log.Warn("hlcamd is not running")
	}
	if _, err := os.Lstat(k.PauseFile); err == nil {
		if !k.saidPause { // une trace au journal, une fois par pause
			k.saidPause = true
			k.Log.Warn("hlcamd not started again: paused by hand, remove the file to end the pause", "file", k.PauseFile)
		}
		return // stopped by hand
	}
	if k.saidPause {
		k.saidPause = false
		k.Log.Info("hlcamd: the pause is over", "file", k.PauseFile)
	}
	if k.uptime() < k.MinUptime || now.Sub(k.goneSince) < k.AbsentFor {
		return
	}
	if k.blind.Swap(0) != 0 {
		k.starts = slices.Repeat([]time.Time{now}, k.MaxStarts)
		k.save()
	}
	k.starts = slices.DeleteFunc(k.starts, func(t time.Time) bool { return now.Sub(t) >= k.Window })
	if len(k.starts) >= k.MaxStarts {
		if !k.saidBudget {
			k.saidBudget = true
			k.Log.Error("hlcamd still gone: not started again for now", "starts", len(k.starts), "window", k.Window)
			if r := k.Report(); !r.NoPicture {
				k.report(func(r *KeeperReport) {
					r.Reason = "vidéo arrêtée : plus relancée pour l'instant, trop de relances en une heure"
				})
			}
		}
		return
	}
	k.saidBudget = false
	argv, env, err := k.command()
	if errors.Is(err, errNoFallback) {
		// Deux regards avant de le dire : boot.sh est peut-être en cours de copie (RC-04).
		if k.noFallback++; k.noFallback == 2 { // une fois par absence
			k.Log.Warn("hlcamd not started again: no command line was kept since the camera started (one is kept once its hlcamd has run long enough), and boot.sh is not a script published by this distribution (or cannot be read), so the line it would use is not known. Nothing is done, as before V19", "kept_after", k.MinUptime)
		}
		return
	}
	if err != nil {
		if !k.saidWait {
			k.saidWait = true
			k.Log.Warn("hlcamd cannot be started yet", "error", err)
		}
		return
	}
	// One last look: a script may have started it since.
	if pid, err := k.find(); err != nil || pid != 0 {
		return
	}
	k.starts = append(k.starts, now)
	k.report(func(r *KeeperReport) {
		r.Restarts++
		r.Reason = "vidéo arrêtée : relancée"
	})
	k.save()          // avant le lancement : une relance comptée ne s'oublie pas
	k.goneSince = now // a full AbsentFor before the next try
	k.noteStart(argv)
	pid, err = k.start(argv, env)
	if err != nil {
		k.Log.Error("hlcamd not started", "error", err)
		k.report(func(r *KeeperReport) { r.Reason = "vidéo arrêtée : relance impossible (" + err.Error() + ")" })
		return
	}
	k.ours = pid
	k.Log.Warn("hlcamd started again", "pid", pid, "try", len(k.starts), "codec", k.Codec)
}

func (k *HlcamdKeeper) started(ctx context.Context, pid int, ours bool) {
	go func() {
		defer k.recovered("check")
		select {
		case <-time.After(k.Settle): // hlcamd registers on fbxbus
		case <-ctx.Done():
			return
		}
		if k.OnStart != nil {
			k.OnStart(ctx)
		}
		if !ours || k.Check == nil {
			return
		}
		err := k.Check(ctx)
		if err == nil || ctx.Err() != nil {
			return
		}
		if there, _ := k.isHlcamd(pid); !there {
			return // gone by itself: the next tick sees it
		}
		k.Log.Error("hlcamd started again but no picture: stopped, the camera's restart is left to Qiara Plus", "pid", pid, "error", err)
		k.blind.Store(int64(pid))
		// Dit avant l'arrêt : Home Assistant doit l'apprendre avant que le
		// surveillant ne redémarre la caméra.
		k.report(func(r *KeeperReport) {
			r.NoPicture = true
			r.Reason = "vidéo relancée mais sans image (" + err.Error() + ") : arrêtée, la caméra va redémarrer"
		})
		if err := k.signal(pid, syscall.SIGTERM); err != nil {
			k.Log.Error("hlcamd not stopped", "pid", pid, "error", err)
		}
		// Sourd au SIGTERM, il resterait en place et cacherait la panne au
		// surveillant pour toujours : passé Grace (boot.sh attend 15 s lui
		// aussi), il est tué. Rien n'est relancé derrière avant une Window.
		for i := 0; i < 15; i++ {
			if !k.sleep(ctx, k.Grace/15) {
				return
			}
			if there, stuck := k.isHlcamd(pid); !there && !stuck {
				return
			}
		}
		k.Log.Error("hlcamd still there after SIGTERM: killed", "pid", pid, "after", k.Grace)
		if err := k.signal(pid, syscall.SIGKILL); err != nil {
			k.Log.Error("hlcamd not killed", "pid", pid, "error", err)
		}
	}()
}

// sleep attend d ; faux si ctx finit avant.
func (k *HlcamdKeeper) sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// recovered : une panique dans une tâche du gardien est dite au journal et la
// tâche abandonnée. Le démon est aussi la passerelle de l'alarme : il ne doit
// pas tomber pour la vidéo. Sans gardien, la caméra se comporte comme en V18.
func (k *HlcamdKeeper) recovered(task string) {
	if p := recover(); p != nil {
		k.Log.Error("hlcamd keeper: task abandoned after a panic", "task", task, "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
	}
}

// find returns the pid of the running hlcamd, 0 if there is none. A zombie
// (no command line left) does not count.
func (k *HlcamdKeeper) find() (int, error) {
	if k.pid != 0 {
		if there, _ := k.isHlcamd(k.pid); there {
			return k.pid, nil
		}
	}
	es, err := os.ReadDir(k.Proc)
	if err != nil {
		return 0, err
	}
	any, dying := false, false
	for _, e := range es {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		any = true
		there, stuck := k.isHlcamd(pid)
		if there {
			return pid, nil
		}
		dying = dying || stuck
	}
	if dying {
		return 0, errStuck
	}
	if !any {
		return 0, errors.New("no process in " + k.Proc)
	}
	return 0, nil
}

func (k *HlcamdKeeper) procFile(pid int, name string) string {
	return filepath.Join(k.Proc, strconv.Itoa(pid), name)
}

// errStuck: hlcamd's main thread is dead but others remain, held in the video
// driver for instance. A second one must not be started beside it.
var errStuck = errors.New("hlcamd is dying")

// isHlcamd tells whether pid is a running hlcamd (there), or one whose main
// thread is dead while others live on (stuck). A plain zombie is neither.
func (k *HlcamdKeeper) isHlcamd(pid int) (there, stuck bool) {
	b, err := os.ReadFile(k.procFile(pid, "comm"))
	if err != nil || strings.TrimSpace(string(b)) != "hlcamd" {
		return false, false
	}
	if c, err := os.ReadFile(k.procFile(pid, "cmdline")); err == nil && len(c) > 0 {
		return true, false
	}
	tasks, err := os.ReadDir(k.procFile(pid, "task"))
	return false, err == nil && len(tasks) > 1
}

func nulList(b []byte) []string {
	s := strings.TrimRight(string(b), "\x00")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\x00")
}

// sessionVars : ce qu'une session SSH ou un terminal ajoute à l'environnement
// de qui lance hlcamd à la main. hlcamd n'en a que faire, et l'adresse du PC ou
// le nom de la clé n'ont pas à rester dans StateFile, qu'on joindrait à un
// ticket (V20, G-14). Une liste de ce qu'on retire, et non de ce qu'on garde :
// une variable du constructeur ne doit pas disparaître.
var sessionVars = []string{"PWD", "OLDPWD", "SHLVL", "_", "TERM", "MAIL", "STY", "DISPLAY"}

// cleanEnv rend env sans les variables de session.
func cleanEnv(env []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(v string) bool {
		name, _, _ := strings.Cut(v, "=")
		return strings.HasPrefix(name, "SSH_") || strings.HasPrefix(name, "TMUX") || slices.Contains(sessionVars, name)
	})
}

// remember keeps the command line and the environment of the running hlcamd
// (some cameras start it with their own options, or a preloaded library), so
// that it comes back exactly as it was. Never one in another codec than the
// one served: the vendor's own hlcamd, seen for a moment during the boot.
// Là où le boot.sh est personnel, jamais non plus celle d'un hlcamd en vie
// depuis moins de MinUptime (tooYoung) : elle est relue à chaque passage
// jusqu'à cet âge, et celle déjà retenue reste en place d'ici là.
func (k *HlcamdKeeper) remember(pid int) {
	if pid == k.pid && k.argv != nil && k.young != pid {
		return
	}
	c, err := os.ReadFile(k.procFile(pid, "cmdline"))
	if err != nil {
		return
	}
	argv := nulList(c)
	if len(argv) < 2 || filepath.Base(argv[0]) != "hlcamd" || lastCodec(argv) != k.Codec {
		return
	}
	e, err := os.ReadFile(k.procFile(pid, "environ"))
	if err != nil {
		return
	}
	env := cleanEnv(nulList(e))
	changed := !slices.Equal(argv, k.argv) || !slices.Equal(env, k.env)
	if changed && k.tooYoung(pid) {
		if k.young != pid { // une fois par hlcamd
			k.young = pid
			k.Log.Info("hlcamd: command line not kept yet, boot.sh is a custom script: kept once this hlcamd has run long enough", "pid", pid, "kept_after", k.MinUptime)
		}
		return
	}
	if changed && k.young == pid {
		k.Log.Info("hlcamd: command line kept", "pid", pid)
	}
	k.young = 0
	k.argv, k.env = argv, env
	if changed {
		k.save()
	}
}

// tooYoung dit si la ligne du hlcamd pid ne doit pas encore être retenue : le
// boot.sh en place n'est pas un script publié par la distribution (FallbackOK,
// la reconnaissance qui décide du repli) et ce processus vit depuis moins de
// MinUptime, ou son âge ne se lit pas. Avec un script publié, ou sans contrôle
// (FallbackOK nil), jamais : la ligne est retenue dès qu'elle est vue. Le
// boot.sh n'est lu que pour un hlcamd qui n'a pas encore l'âge.
func (k *HlcamdKeeper) tooYoung(pid int) bool {
	if k.FallbackOK == nil {
		return false
	}
	if age, ok := k.procAge(pid); ok && age >= k.MinUptime {
		return false
	}
	return !k.FallbackOK()
}

// procTick : l'unité des instants de /proc/<pid>/stat (USER_HZ, 100 par
// seconde sous Linux, ARM compris).
const procTick = 10 * time.Millisecond

// procAge rend l'âge du processus pid : la durée de marche de la caméra moins
// l'instant de son départ (/proc/<pid>/stat, champ 22, compté depuis le
// démarrage de la caméra). L'heure de la caméra n'entre pas dans le calcul :
// elle saute de 1970 à l'heure réelle après le démarrage. ok est faux si l'un
// des deux ne se lit pas, ou si le départ est après la durée de marche.
func (k *HlcamdKeeper) procAge(pid int) (age time.Duration, ok bool) {
	b, err := os.ReadFile(k.procFile(pid, "stat"))
	if err != nil {
		return 0, false
	}
	// « pid (nom) état … » : le nom peut contenir espaces et parenthèses, les
	// champs se comptent après la dernière parenthèse ; le départ est le 20e.
	i := bytes.LastIndexByte(b, ')')
	if i < 0 {
		return 0, false
	}
	f := strings.Fields(string(b[i+1:]))
	if len(f) < 20 {
		return 0, false
	}
	start, err := strconv.ParseUint(f[19], 10, 64)
	up := k.uptime()
	if err != nil || up <= 0 || start > uint64(up/procTick) {
		return 0, false
	}
	return up - time.Duration(start)*procTick, true
}

func lastCodec(argv []string) string {
	c := ""
	for _, a := range argv {
		switch a {
		case "--use-h264":
			c = "h264"
		case "--use-h265":
			c = "h265"
		}
	}
	return c
}

// command returns what to start: the command line last seen running, else
// the one camera_boot.sh would use, là où le boot.sh en place est un script
// publié par la distribution (errNoFallback sinon).
func (k *HlcamdKeeper) command() (argv, env []string, err error) {
	if k.argv != nil {
		argv = append([]string{k.Bin}, k.argv[1:]...)
		return argv, k.env, nil
	}
	if k.FallbackOK != nil && !k.FallbackOK() {
		return nil, nil, errNoFallback
	}
	eupid, mac := readTrim(k.EUPIDFile), readTrim(k.MACFile)
	if eupid == "" || mac == "" {
		return nil, nil, errors.New("the EUPID or the Wi-Fi's MAC is missing")
	}
	iv, video := "1", []string(nil) // sans réglage : ceux du constructeur, comme camera_boot.sh
	if k.Options != nil {
		iv, video = k.Options()
	}
	return BootLine(k.Bin, iv, eupid, mac, k.Codec, video), slices.Clone(fallbackEnv), nil
}

// BootLine rend la ligne de commande de hlcamd que lance camera_boot.sh
// (start_hlcamd), mot pour mot et dans le même ordre : la relance de repli du
// gardien est cette ligne-là, que hlcamd reçoit à chaque démarrage sur les
// vraies caméras. iv est la valeur de --iv-detection, codec « h264 » ou
// « h265 », video ce que le script met en fin de ligne (VIDEO_OPTS :
// --1080p-bitrate, --gop-denum), suivi des options de /data/hlcamd_options
// s'il y en a. L'ordre est comparé à celui du script par
// TestHlcamdOptionsMatchBootSh (cmd/openqiarad).
func BootLine(bin, iv, eupid, mac, codec string, video []string) []string {
	argv := []string{bin, "-d", "75", "--iv-detection", iv,
		"--flip-flop-detect", "1", "--eupid", eupid, "--mac", mac, "--use-" + codec, "--no-720p", "--no-360p"}
	return append(argv, video...)
}

// errNoFallback : aucune ligne vue en marche, et le boot.sh en place n'est pas
// un script publié par la distribution : pas de relance de repli.
var errNoFallback = errors.New("no command line seen running, and boot.sh is not one of the distribution's")

// fallbackEnv : l'environnement d'une relance sans ligne de commande retenue.
// C'est celui relevé le 23/12/2026 sur une caméra en service, dans
// /proc/<pid>/environ d'un hlcamd lancé à la main (setsid, depuis une session
// d'administration) et en service en H.265 : PATH, HOME, USER, LOGNAME et
// SHELL, sans fuseau (TZ) ni chemin de bibliothèques. Les variables
// propres à la session (SSH_*, PWD, SHLVL) ne sont pas reprises. L'environnement
// du démon n'est pas transmis : le lanceur de QIARA Plus y ajoute ses réglages
// (GOGC, GOMEMLIMIT, QP…), et rien ne dit ce qu'il contient d'autre.
var fallbackEnv = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "HOME=/root", "USER=root", "LOGNAME=root", "SHELL=/bin/bash"}

func readTrim(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// noteStart écrit la relance dans le journal de hlcamd, comme le fait
// camera_boot.sh (E1-14) : sans l'EUPID ni l'adresse MAC. Un échec ne gêne rien.
func (k *HlcamdKeeper) noteStart(argv []string) {
	f, err := os.OpenFile(k.LogFile, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	opts := slices.Clone(argv[1:])
	for _, secret := range []string{"--eupid", "--mac"} {
		if i := slices.Index(opts, secret); i >= 0 {
			opts = slices.Delete(opts, i, min(i+2, len(opts)))
		}
	}
	fmt.Fprintf(f, "[openqiarad] hlcamd: %s\n", strings.Join(opts, " "))
}

// launch starts hlcamd in its own session, so that it outlives this daemon
// as the one of boot.sh does.
func (k *HlcamdKeeper) launch(argv, env []string) (int, error) {
	out, err := os.OpenFile(k.LogFile, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil { // the picture matters more than its log
		if out, err = os.OpenFile(os.DevNull, os.O_WRONLY, 0); err != nil {
			return 0, err
		}
	}
	defer out.Close()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env, cmd.Dir = env, "/"
	cmd.Stdout, cmd.Stderr = out, out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	go func() {
		err := cmd.Wait() // no zombie
		k.Log.Warn("hlcamd ended", "pid", cmd.Process.Pid, "status", err)
	}()
	return cmd.Process.Pid, nil
}

func (k *HlcamdKeeper) readUptime() time.Duration {
	f := strings.Fields(readTrim(filepath.Join(k.Proc, "uptime")))
	if len(f) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(f[0], 64)
	return time.Duration(v * float64(time.Second))
}
