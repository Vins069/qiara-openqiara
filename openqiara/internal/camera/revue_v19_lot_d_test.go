package camera

// Revue V19 (lot D), constat LC-1 du lot C : sur une caméra dont le boot.sh
// n'est pas un script publié par la distribution, le gardien ne retient la
// ligne d'un hlcamd qu'une fois ce processus en vie depuis MinUptime (six
// minutes). Le hlcamd lancé par le script de démarrage, tué vers 90 s par un
// script de l'utilisateur qui le relance avec d'autres réglages (débit), n'est
// donc jamais rejoué. Sur une caméra à script publié, rien ne change.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

// La ligne du premier hlcamd, celui du boot.sh personnel : sans le débit.
var lignePremier = strings.Fields("/usr/bin/hlcamd -d 75 --iv-detection 1 --flip-flop-detect 1 --eupid EU --mac 02:00:00:00:00:01 --use-h265 --no-720p --no-360p")

var envScript = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "HOME=/root", "TZ=CET-1CEST"}

// nait pose dans le faux /proc un hlcamd qui démarre à l'instant : ligne de
// commande, environnement et /proc/<pid>/stat, dont le champ 22 est l'instant
// de départ en centièmes de seconde depuis le démarrage de la caméra.
func (r *keeperRig) nait(pid int, argv, env []string) {
	r.proc(pid, "hlcamd", argv, env)
	r.neA(pid, r.up)
}

// neA note dans le faux /proc que le processus pid est parti quand la caméra
// marchait depuis la durée donnée.
func (r *keeperRig) neA(pid int, depart time.Duration) {
	r.stat(pid, fmt.Sprintf("%d (hlcamd) S 1 %d %d 0 -1 4194560 120 0 0 0 3 2 0 0 20 0 5 0 %d 12345678 512 4294967295 0 0 0 0 0 0 0 0 0 0 0 0 0 17 0 0 0 0 0 0\n",
		pid, pid, pid, int64(depart/(10*time.Millisecond))))
}

func (r *keeperRig) stat(pid int, contenu string) { r.write(r.procFile(pid, "stat"), contenu) }

// ligneNotee rend la ligne de commande gardée dans le fichier d'état (nil : aucune, ou pas de fichier).
func (r *keeperRig) ligneNotee() []string {
	r.t.Helper()
	b, err := os.ReadFile(r.StateFile)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		r.t.Fatal(err)
	}
	var st keeperState
	if err := json.Unmarshal(b, &st); err != nil {
		r.t.Fatalf("fichier d'état illisible : %v\n%s", err, b)
	}
	return st.Argv
}

// personnel rend un gardien d'essai sur une caméra à boot.sh personnel, au
// tout début de sa marche (20 s), journal gardé.
func personnel(t *testing.T) (*keeperRig, *bytes.Buffer) {
	r, journal := journalRig(t, "h265")
	r.FallbackOK = func() bool { return false }
	r.up = 20 * time.Second
	return r, journal
}

// suite rend le gardien du démon relancé sur la même caméra, même boot.sh
// (personnel ou non), journal gardé.
func (r *keeperRig) suite(publie bool) (*keeperRig, *bytes.Buffer) {
	n := r.relanceDuDemon()
	var b bytes.Buffer
	n.Log = slog.New(slog.NewTextHandler(&b, nil))
	n.FallbackOK = func() bool { return publie }
	return n, &b
}

const refus = "not a script published by this distribution"

// rienDeRejoue : rien de lancé, rien de compté, aucune ligne retenue ni notée,
// et le refus dit exactement une fois au journal.
func rienDeRejoue(t *testing.T, cas string, r *keeperRig, journal *bytes.Buffer) {
	t.Helper()
	if len(r.argv) != 0 {
		t.Fatalf("%s : hlcamd rejoué %d fois : %q", cas, len(r.argv), r.argv)
	}
	if len(r.starts) != 0 {
		t.Fatalf("%s : %d relances comptées alors que rien n'a été lancé", cas, len(r.starts))
	}
	if r.HlcamdKeeper.argv != nil {
		t.Fatalf("%s : ligne retenue %q", cas, r.HlcamdKeeper.argv)
	}
	if l := r.ligneNotee(); l != nil {
		t.Fatalf("%s : ligne notée dans le fichier d'état : %q", cas, l)
	}
	if n := strings.Count(journal.String(), refus); n != 1 {
		t.Fatalf("%s : le refus est dit %d fois au journal, attendu 1 :\n%s", cas, n, journal.String())
	}
	if strings.Contains(journal.String(), "hlcamd started again") {
		t.Fatalf("%s : le journal annonce une relance :\n%s", cas, journal.String())
	}
}

// (a) Script personnel : le premier hlcamd, lancé par le boot.sh, vit de 30 s
// à 90 s ; le script de l'utilisateur le tue et son propre lancement échoue.
// Rien n'est rejoué, en trois heures ; le journal le dit une seule fois.
func TestLC1PremierHlcamdPuisAbsence(t *testing.T) {
	r, journal := personnel(t)
	r.run(10 * time.Second)
	r.nait(300, lignePremier, envScript) // à 30 s
	r.run(time.Minute)
	if r.HlcamdKeeper.argv != nil || r.ligneNotee() != nil {
		t.Fatalf("ligne d'un hlcamd de moins de six minutes retenue (%q) ou notée (%q)", r.HlcamdKeeper.argv, r.ligneNotee())
	}
	r.kill(300) // à 90 s : killall hlcamd, puis rien
	r.run(3 * time.Hour)
	rienDeRejoue(t, "premier hlcamd de 60 s", r, journal)
	if n := strings.Count(journal.String(), "not kept yet"); n != 1 {
		t.Fatalf("l'attente de la ligne est dite %d fois au journal, attendu 1 :\n%s", n, journal.String())
	}
}

// (a) Le même, pour toutes les durées de vie en dessous de six minutes, et
// pour un hlcamd dont l'âge ne se lit pas (pas de /proc/<pid>/stat, fichier
// vide, abîmé, instant de départ dans le futur) : dans le doute, rien.
func TestLC1TropJeuneOuAgeIllisible(t *testing.T) {
	for _, vie := range []time.Duration{10 * time.Second, 3 * time.Minute, 5*time.Minute + 50*time.Second} {
		r, journal := personnel(t)
		r.nait(300, lignePremier, envScript)
		r.run(vie)
		r.kill(300)
		r.run(time.Hour)
		rienDeRejoue(t, "vie de "+vie.String(), r, journal)
	}
	for nom, stat := range map[string]string{
		"sans stat":         "",
		"stat vide":         "\n",
		"stat tronqué":      "300 (hlcamd) S 1 300 300 0 -1\n",
		"départ illisible":  "300 (hlcamd) S 1 300 300 0 -1 4194560 120 0 0 0 3 2 0 0 20 0 5 0 bientôt 12345678 512\n",
		"départ négatif":    "300 (hlcamd) S 1 300 300 0 -1 4194560 120 0 0 0 3 2 0 0 20 0 5 0 -100 12345678 512\n",
		"départ futur":      "300 (hlcamd) S 1 300 300 0 -1 4194560 120 0 0 0 3 2 0 0 20 0 5 0 99999999999 12345678 512\n",
		"départ démesuré":   "300 (hlcamd) S 1 300 300 0 -1 4194560 120 0 0 0 3 2 0 0 20 0 5 0 18446744073709551615 12345678 512\n",
		"sans parenthèse":   "300 hlcamd S 1 300 300 0 -1 4194560 120 0 0 0 3 2 0 0 20 0 5 0 100 12345678 512\n",
		"uptime illisible":  "300 (hlcamd) S 1 300 300 0 -1 4194560 120 0 0 0 3 2 0 0 20 0 5 0 100 12345678 512\n",
		"nom à parenthèses": "300 (a) S 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 1 (hlcamd) S 1 300 300 0 -1 4194560 120 0 0 0 3 2 0 0 20 0 5 0 99999999999 1 1\n",
	} {
		r, journal := personnel(t)
		r.proc(300, "hlcamd", lignePremier, envScript)
		if stat != "" {
			r.stat(300, stat)
		}
		if nom == "uptime illisible" {
			vrai := r.uptime
			r.uptime = func() time.Duration { // lu par l'âge seulement : le reste du gardien garde le sien
				if r.goneSince.IsZero() {
					return 0
				}
				return vrai()
			}
		}
		r.run(20 * time.Minute)
		r.kill(300)
		r.run(time.Hour)
		rienDeRejoue(t, nom, r, journal)
	}
}

// (b) Script personnel : le hlcamd relancé par le script à 100 s, avec le
// débit, vit six minutes, puis manque six minutes. La ligne rejouée est
// exactement la sienne, environnement compris, après une minute d'absence, et
// c'est elle qui est notée dans le fichier d'état.
func TestLC1LigneDuScriptRejouee(t *testing.T) {
	r, journal := personnel(t)
	r.run(10 * time.Second)
	r.nait(300, lignePremier, envScript) // à 30 s, par le boot.sh
	r.run(time.Minute)
	r.kill(300) // à 90 s, par le script
	r.run(10 * time.Second)
	r.nait(400, ligneRelevee, envScript) // à 100 s, avec le débit
	r.run(6*time.Minute - 10*time.Second)
	if r.HlcamdKeeper.argv != nil || r.ligneNotee() != nil {
		t.Fatalf("à 5 min 50 s de vie, ligne déjà retenue (%q) ou notée (%q)", r.HlcamdKeeper.argv, r.ligneNotee())
	}
	r.run(20 * time.Second) // six minutes de vie passées
	if !slices.Equal(r.HlcamdKeeper.argv, ligneRelevee) || !slices.Equal(r.ligneNotee(), ligneRelevee) {
		t.Fatalf("à six minutes de vie, ligne retenue %q, notée %q, attendu celle du script", r.HlcamdKeeper.argv, r.ligneNotee())
	}
	r.kill(400)
	r.run(50 * time.Second)
	if len(r.argv) != 0 {
		t.Fatal("rejoué avant la minute d'absence")
	}
	r.run(6*time.Minute - 50*time.Second)
	if len(r.argv) != 1 || !slices.Equal(r.argv[0], ligneRelevee) || !slices.Equal(r.envs[0], envScript) {
		t.Fatalf("ligne rejouée :\n   reçu %q %q\nattendu %q %q", r.argv, r.envs, ligneRelevee, envScript)
	}
	if !slices.Contains(r.argv[0], "2500000") || slices.Equal(r.argv[0], lignePremier) {
		t.Fatalf("la ligne rejouée n'est pas celle avec le débit : %q", r.argv[0])
	}
	if strings.Contains(journal.String(), refus) {
		t.Fatalf("refus dit au journal alors que la ligne du script a servi :\n%s", journal.String())
	}
	if n := strings.Count(journal.String(), "not kept yet"); n != 2 { // une fois par hlcamd attendu, pas une fois par passage
		t.Fatalf("l'attente est dite %d fois au journal, attendu 2 :\n%s", n, journal.String())
	}
}

// Une ligne retenue reste valable tant qu'aucune ligne plus récente n'a six
// minutes de vie : des heures plus tard, un hlcamd lancé avec une autre ligne
// meurt jeune, c'est la ligne retenue qui revient. Une fois qu'un hlcamd à la
// nouvelle ligne a vécu six minutes, c'est la sienne.
func TestLC1LigneRetenueResteValable(t *testing.T) {
	autre := slices.Replace(slices.Clone(ligneRelevee), slices.Index(ligneRelevee, "2500000"), slices.Index(ligneRelevee, "2500000")+1, "4000000")
	r, _ := personnel(t)
	r.nait(400, ligneRelevee, envScript)
	r.run(10 * time.Minute)
	r.up, r.clock = r.up+2*time.Hour, r.clock.Add(2*time.Hour)
	r.kill(400)
	r.run(10 * time.Second)
	r.nait(410, autre, nil) // lancé à la main, autre débit
	r.run(3 * time.Minute)
	if !slices.Equal(r.HlcamdKeeper.argv, ligneRelevee) || !slices.Equal(r.ligneNotee(), ligneRelevee) {
		t.Fatalf("ligne retenue %q, notée %q : remplacée par celle d'un hlcamd de trois minutes", r.HlcamdKeeper.argv, r.ligneNotee())
	}
	r.kill(410)
	r.run(80 * time.Second)
	if len(r.argv) != 1 || !slices.Equal(r.argv[0], ligneRelevee) || !slices.Equal(r.envs[0], envScript) {
		t.Fatalf("rejoué %q %q, attendu la ligne retenue", r.argv, r.envs)
	}
	// le hlcamd rejoué par le gardien porte la ligne retenue : rien à attendre, rien à redire
	r.run(10 * time.Minute)
	r.kill(r.next)
	r.run(10 * time.Second)
	r.nait(420, autre, nil)
	r.run(7 * time.Minute) // cette fois il vit
	if !slices.Equal(r.HlcamdKeeper.argv, autre) || !slices.Equal(r.ligneNotee(), autre) {
		t.Fatalf("ligne retenue %q, notée %q, attendu la nouvelle après six minutes de vie", r.HlcamdKeeper.argv, r.ligneNotee())
	}
	r.kill(420)
	r.run(80 * time.Second)
	if len(r.argv) != 2 || !slices.Equal(r.argv[1], autre) || len(r.envs[1]) != 0 {
		t.Fatalf("rejoué %q %q, attendu la nouvelle ligne", r.argv, r.envs)
	}
}

// (c) Script publié : rien ne change. Le même déroulé que (a) et (b), sans le
// contrôle du boot.sh (comme avant le lot C), avec un boot.sh publié, et avec
// un boot.sh publié sans /proc/<pid>/stat : mêmes lignes retenues et notées
// aux mêmes instants, mêmes relances aux mêmes instants. La ligne du premier
// hlcamd est retenue dès qu'il est vu, et rejouée, comme avant.
func TestLC1ScriptPublieInchange(t *testing.T) {
	type releve struct {
		retenue, notee [][]string // à chaque passage
		lances         [][]string
		envs           [][]string
		quand          []time.Duration
	}
	joue := func(publie func() bool, stat bool) releve {
		r := newRig(t, "h265")
		r.FallbackOK = publie
		r.up = 20 * time.Second
		var v releve
		lance := r.start
		r.start = func(argv, env []string) (int, error) { v.quand = append(v.quand, r.up); return lance(argv, env) }
		pas := func(d time.Duration) {
			for e := time.Duration(0); e < d; e += r.Every {
				r.run(r.Every)
				v.retenue, v.notee = append(v.retenue, slices.Clone(r.HlcamdKeeper.argv)), append(v.notee, r.ligneNotee())
			}
		}
		nait := func(pid int, argv []string) {
			if stat {
				r.nait(pid, argv, envScript)
			} else {
				r.proc(pid, "hlcamd", argv, envScript)
			}
		}
		pas(10 * time.Second)
		nait(300, lignePremier)
		pas(time.Minute)
		r.kill(300) // à 90 s, et le script échoue
		pas(10 * time.Minute)
		r.kill(r.next) // celui du gardien tombe
		pas(10 * time.Second)
		nait(400, ligneRelevee) // le script, à la main
		pas(3 * time.Minute)
		r.kill(400)
		pas(10 * time.Minute)
		v.lances, v.envs = r.argv, r.envs
		return v
	}
	avant := joue(nil, false) // le gardien d'avant le lot C : pas de contrôle du boot.sh
	if len(avant.lances) != 2 || !slices.Equal(avant.lances[0], lignePremier) || !slices.Equal(avant.lances[1], ligneRelevee) {
		t.Fatalf("essai mal monté : relances %q", avant.lances)
	}
	if !slices.Equal(avant.retenue[1], lignePremier) || !slices.Equal(avant.notee[1], lignePremier) {
		t.Fatalf("script publié : la ligne n'est pas retenue dès le premier regard (%q, %q)", avant.retenue[1], avant.notee[1])
	}
	if avant.quand[0] < 6*time.Minute || avant.quand[0] > 6*time.Minute+10*time.Second {
		t.Fatalf("première relance à %s, attendue à six minutes de marche", avant.quand[0])
	}
	for nom, v := range map[string]releve{
		"boot.sh publié":            joue(func() bool { return true }, true),
		"boot.sh publié, sans stat": joue(func() bool { return true }, false),
		"sans contrôle, avec stat":  joue(nil, true),
	} {
		egal := func(a, b [][]string) bool {
			return slices.EqualFunc(a, b, func(x, y []string) bool { return slices.Equal(x, y) })
		}
		if !egal(v.lances, avant.lances) || !egal(v.envs, avant.envs) || !slices.Equal(v.quand, avant.quand) {
			t.Fatalf("%s : relances changées\n   reçu %q à %v\nattendu %q à %v", nom, v.lances, v.quand, avant.lances, avant.quand)
		}
		if !egal(v.retenue, avant.retenue) || !egal(v.notee, avant.notee) {
			t.Fatalf("%s : lignes retenues ou notées changées au fil des passages", nom)
		}
	}
}

// (c) Le boot.sh est relu à chaque regard : redevenu un script publié pendant
// qu'un hlcamd jeune tourne, sa ligne est retenue aussitôt, comme sur une
// caméra standard.
func TestLC1BootShRedevenuPublie(t *testing.T) {
	r, _ := personnel(t)
	publie := false
	r.FallbackOK = func() bool { return publie }
	r.nait(300, lignePremier, envScript)
	r.run(time.Minute)
	if r.HlcamdKeeper.argv != nil {
		t.Fatal("ligne retenue avant six minutes avec un boot.sh personnel")
	}
	publie = true
	r.run(10 * time.Second)
	if !slices.Equal(r.HlcamdKeeper.argv, lignePremier) || !slices.Equal(r.ligneNotee(), lignePremier) {
		t.Fatalf("boot.sh publié : ligne retenue %q, notée %q", r.HlcamdKeeper.argv, r.ligneNotee())
	}
}

// (d) Relance du démon au milieu (mise à jour signée, surveillant) : mêmes
// garanties. Le fichier d'état ne porte jamais la ligne d'un hlcamd de moins
// de six minutes, et l'âge compté est celui du processus, pas la durée
// pendant laquelle ce démon-ci l'a vu.
func TestLC1RelanceDuDemonAuMilieu(t *testing.T) {
	// pendant la vie du premier hlcamd : rien n'est rejoué
	r, _ := personnel(t)
	r.run(10 * time.Second)
	r.nait(300, lignePremier, envScript)
	r.run(30 * time.Second)
	n, journal := r.suite(false)
	n.run(30 * time.Second)
	n.kill(300)
	n.run(3 * time.Hour)
	rienDeRejoue(t, "démon relancé pendant la vie du premier hlcamd", n, journal)

	// pendant l'absence qui suit : rien n'est rejoué
	r, _ = personnel(t)
	r.run(10 * time.Second)
	r.nait(300, lignePremier, envScript)
	r.run(time.Minute)
	r.kill(300)
	r.run(20 * time.Second)
	n, journal = r.suite(false)
	n.run(3 * time.Hour)
	rienDeRejoue(t, "démon relancé pendant l'absence", n, journal)

	// pendant les six premières minutes du hlcamd du script : sa ligne est
	// retenue à six minutes de vie, pas six minutes après la relance du démon
	r, _ = personnel(t)
	r.run(10 * time.Second)
	r.nait(300, lignePremier, envScript)
	r.run(time.Minute)
	r.kill(300)
	r.run(10 * time.Second)
	r.nait(400, ligneRelevee, envScript) // à 100 s
	r.run(3 * time.Minute)
	n, journal = r.suite(false)
	n.run(3*time.Minute - 20*time.Second)
	if n.HlcamdKeeper.argv != nil || n.ligneNotee() != nil {
		t.Fatalf("avant six minutes de vie, ligne retenue (%q) ou notée (%q) par le démon relancé", n.HlcamdKeeper.argv, n.ligneNotee())
	}
	n.run(30 * time.Second)
	if !slices.Equal(n.ligneNotee(), ligneRelevee) {
		t.Fatalf("à six minutes de vie, ligne notée par le démon relancé : %q", n.ligneNotee())
	}
	n.kill(400)
	n.run(6 * time.Minute)
	if len(n.argv) != 1 || !slices.Equal(n.argv[0], ligneRelevee) || !slices.Equal(n.envs[0], envScript) {
		t.Fatalf("démon relancé pendant les six minutes : rejoué %q %q, attendu la ligne avec le débit\n%s", n.argv, n.envs, journal.String())
	}

	// après que la ligne du script a été retenue, hlcamd déjà tombé : le démon
	// relancé rejoue la ligne notée, celle avec le débit
	r, _ = personnel(t)
	r.run(10 * time.Second)
	r.nait(300, lignePremier, envScript)
	r.run(time.Minute)
	r.kill(300)
	r.run(10 * time.Second)
	r.nait(400, ligneRelevee, envScript)
	r.run(7 * time.Minute)
	r.kill(400)
	r.run(20 * time.Second)
	n, _ = r.suite(false)
	n.run(6 * time.Minute)
	if len(n.argv) != 1 || !slices.Equal(n.argv[0], ligneRelevee) || !slices.Equal(n.envs[0], envScript) {
		t.Fatalf("démon relancé pendant l'absence : rejoué %q %q, attendu la ligne avec le débit", n.argv, n.envs)
	}

	// un démon relancé alors que le hlcamd du script a déjà six minutes : sa
	// ligne est retenue au premier regard
	r, _ = personnel(t)
	r.nait(400, ligneRelevee, envScript)
	r.up, r.clock = r.up+time.Hour, r.clock.Add(time.Hour)
	n, _ = r.suite(false)
	n.run(10 * time.Second)
	if !slices.Equal(n.ligneNotee(), ligneRelevee) {
		t.Fatalf("hlcamd d'une heure : ligne notée %q au premier regard du démon relancé", n.ligneNotee())
	}
}

// (d) Script publié et relance du démon : comme avant, la ligne du hlcamd vu
// une minute est notée et rejouée par le démon relancé.
func TestLC1RelanceDuDemonScriptPublie(t *testing.T) {
	r := newRig(t, "h265")
	r.FallbackOK = func() bool { return true }
	r.up = 20 * time.Second
	r.nait(300, lignePremier, envScript)
	r.run(time.Minute)
	r.kill(300)
	r.run(20 * time.Second)
	n, _ := r.suite(true)
	n.run(6 * time.Minute)
	if len(n.argv) != 1 || !slices.Equal(n.argv[0], lignePremier) || !slices.Equal(n.envs[0], envScript) {
		t.Fatalf("script publié, démon relancé : rejoué %q %q, attendu la ligne vue en marche", n.argv, n.envs)
	}
}

// L'âge lu dans /proc/<pid>/stat : champ 22, en centièmes de seconde, compté
// après la dernière parenthèse du nom.
func TestLC1AgeDuProcessus(t *testing.T) {
	r := newRig(t, "h265")
	r.up = 1000 * time.Second
	for stat, attendu := range map[string]time.Duration{
		"7 (hlcamd) S 1 7 7 0 -1 4194560 120 0 0 0 3 2 0 0 20 0 5 0 4000 12345678 512\n":        960 * time.Second,
		"7 (hl camd) x) R 1 7 7 0 -1 4194560 120 0 0 0 3 2 0 0 20 0 5 0 99999 12345678 512\n":   10 * time.Millisecond,
		"7 (a) S 1 (b c) S 1 7 7 0 -1 4194560 120 0 0 0 3 2 0 0 20 0 5 0 100000 12345678 512\n": 0,
		"7 (hlcamd) S 1 7 7 0 -1 4194560 120 0 0 0 3 2 0 0 20 0 5 0 0\n":                        1000 * time.Second,
	} {
		r.stat(7, stat)
		if age, ok := r.procAge(7); !ok || age != attendu {
			t.Errorf("âge %s (%v), attendu %s, pour %q", age, ok, attendu, stat)
		}
	}
	r.stat(7, "7 (hlcamd) S 1 7 7 0 -1 4194560 120 0 0 0 3 2 0 0 20 0 5 0 100001 12345678 512\n")
	if age, ok := r.procAge(7); ok {
		t.Errorf("départ après la durée de marche : âge %s accepté", age)
	}
	if age, ok := r.procAge(8); ok {
		t.Errorf("processus absent : âge %s accepté", age)
	}
}

// Le même calcul sur le vrai /proc de la machine d'essai : un processus lancé
// à l'instant a un âge de quelques secondes au plus, qui croît avec le temps.
func TestLC1AgeDuProcessusVraiProc(t *testing.T) {
	if _, err := os.Stat("/proc/self/stat"); err != nil {
		t.Skip("pas de /proc sur cette machine")
	}
	k := NewHlcamdKeeper("h265", nil, nil, slog.New(slog.DiscardHandler))
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Skip("pas de commande sleep : ", err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	a1, ok := k.procAge(cmd.Process.Pid)
	if !ok || a1 < 0 || a1 > 5*time.Second {
		t.Fatalf("âge d'un processus lancé à l'instant : %s (%v)", a1, ok)
	}
	time.Sleep(1200 * time.Millisecond)
	a2, ok := k.procAge(cmd.Process.Pid)
	if !ok || a2-a1 < time.Second || a2-a1 > 5*time.Second {
		t.Fatalf("âge après 1,2 s : %s puis %s (%v)", a1, a2, ok)
	}
	if moi, ok := k.procAge(os.Getpid()); !ok || moi < a2 {
		t.Fatalf("âge de l'essai lui-même : %s (%v), plus jeune que son enfant (%s)", moi, ok, a2)
	}
}
