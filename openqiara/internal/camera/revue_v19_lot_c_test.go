package camera

// Revue V19 (lot C), constat CF-01 du contrôle final : pas de relance « de
// repli » sur une caméra dont le boot.sh n'est pas un script publié par la
// distribution ; la ligne mémorisée d'un hlcamd vu en marche reste rejouée
// telle quelle. Et deux contrôles demandés avec lui : le gardien ne croise pas
// une relance de hlcamd faite par un script de l'utilisateur, et ne lance
// jamais un second hlcamd à côté d'un autre.

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
)

// journalRig rend un gardien d'essai dont le journal est gardé.
func journalRig(t *testing.T, codec string) (*keeperRig, *bytes.Buffer) {
	r := newRig(t, codec)
	var b bytes.Buffer
	r.Log = slog.New(slog.NewTextHandler(&b, nil))
	return r, &b
}

// La ligne relevée sur une caméra dont les scripts sont personnels : débit de
// 2 500 000 venu d'un fichier à elle, pas de openqiara.json.
var ligneRelevee = strings.Fields("/usr/bin/hlcamd -d 75 --iv-detection 1 --flip-flop-detect 1 --eupid EU --mac 02:00:00:00:00:01 --use-h265 --no-720p --no-360p --1080p-bitrate 2500000 --iv-detection 0 --gop-denum 1")

// CF-01 : boot.sh personnel (ou absent, ou illisible), aucun hlcamd vu en
// marche depuis le démarrage de la caméra : rien n'est lancé, jamais, et le
// journal le dit une fois. Aucune relance n'est comptée.
func TestPasDeRepliSansBootShPublie(t *testing.T) {
	r, journal := journalRig(t, "h265")
	appels := 0
	r.FallbackOK = func() bool { appels++; return false }
	r.up = 40 * time.Second
	r.run(3 * time.Hour)
	if len(r.argv) != 0 {
		t.Fatalf("hlcamd lancé %d fois avec une ligne de repli sur une caméra à boot.sh personnel : %q", len(r.argv), r.argv)
	}
	if len(r.starts) != 0 {
		t.Fatalf("%d relances comptées alors que rien n'a été lancé", len(r.starts))
	}
	if appels == 0 {
		t.Fatal("le boot.sh en place n'a pas été regardé")
	}
	if n := strings.Count(journal.String(), "not a script published by this distribution"); n != 1 {
		t.Fatalf("le refus est dit %d fois au journal, attendu 1 :\n%s", n, journal.String())
	}
	if strings.Contains(journal.String(), "hlcamd started again") {
		t.Fatal("le journal annonce une relance")
	}
}

// Sur une caméra standard, rien ne change : même relance de repli que sans le
// contrôle, au même moment.
func TestRepliInchangeAvecBootShPublie(t *testing.T) {
	sans := newRig(t, "h265")
	avec := newRig(t, "h265")
	avec.FallbackOK = func() bool { return true }
	for _, r := range []*keeperRig{sans, avec} {
		r.up = 40 * time.Second
		r.run(320 * time.Second)
		if len(r.argv) != 0 {
			t.Fatalf("lancé %d fois avant le délai", len(r.argv))
		}
		r.run(time.Minute)
		if len(r.argv) != 1 {
			t.Fatalf("relances = %d, attendu 1", len(r.argv))
		}
	}
	if !slices.Equal(sans.argv[0], avec.argv[0]) || !slices.Equal(sans.envs[0], avec.envs[0]) {
		t.Fatalf("ligne ou environnement changés par le contrôle :\n%q\n%q", sans.argv[0], avec.argv[0])
	}
}

// Le boot.sh est relu à chaque fois : remis en place (ou redevenu lisible), la
// relance de repli se fait ; rien n'est retenu d'un refus.
func TestRepliDesQueLeBootShEstReconnu(t *testing.T) {
	r, _ := journalRig(t, "h265")
	publie := false
	r.FallbackOK = func() bool { return publie }
	r.run(10 * time.Minute)
	if len(r.argv) != 0 {
		t.Fatal("lancé malgré le refus")
	}
	publie = true
	r.run(10 * time.Second)
	if len(r.argv) != 1 {
		t.Fatalf("relances = %d une fois le boot.sh reconnu", len(r.argv))
	}
}

// Chemin 1 : sur la même caméra à boot.sh personnel, un hlcamd vu en marche
// revient avec sa ligne et son environnement, au caractère près. Depuis le
// lot D (LC-1), il faut que ce hlcamd ait vécu six minutes : il est ici en vie
// depuis le démarrage de la caméra, dix minutes plus tôt. Le boot.sh n'est
// même pas regardé.
func TestLigneMemoriseeRejoueeAvecBootShPersonnel(t *testing.T) {
	r, journal := journalRig(t, "h265")
	r.FallbackOK = func() bool { t.Error("boot.sh regardé alors qu'une ligne est mémorisée"); return false }
	env := []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "HOME=/root", "TZ=CET-1CEST"}
	r.proc(77, "hlcamd", ligneRelevee, env)
	r.neA(77, 30*time.Second) // lot D
	r.run(time.Minute)
	r.kill(77)
	r.run(50 * time.Second)
	if len(r.argv) != 0 {
		t.Fatal("relancé avant la minute d'absence")
	}
	r.run(30 * time.Second)
	if len(r.argv) != 1 || !slices.Equal(r.argv[0], ligneRelevee) || !slices.Equal(r.envs[0], env) {
		t.Fatalf("ligne rejouée :\n   reçu %q %q\nattendu %q %q", r.argv, r.envs, ligneRelevee, env)
	}
	if strings.Contains(journal.String(), "not a script published") {
		t.Fatal("refus dit au journal alors que la ligne mémorisée a servi")
	}
}

// Le même, après une relance du démon pendant l'absence de hlcamd (mise à jour
// signée) : la ligne gardée dans le fichier d'état sert, pas le repli.
func TestLigneMemoriseeApresRelanceDuDemonAvecBootShPersonnel(t *testing.T) {
	r := newRig(t, "h265")
	r.FallbackOK = func() bool { return false }
	r.proc(77, "hlcamd", ligneRelevee, []string{"PATH=/bin"})
	r.neA(77, 30*time.Second) // lot D (LC-1) : en vie depuis plus de six minutes
	r.run(time.Minute)
	r.kill(77)
	r.run(20 * time.Second)
	n := r.relanceDuDemon()
	n.FallbackOK = func() bool { return false }
	n.run(2 * time.Minute)
	if len(n.argv) != 1 || !slices.Equal(n.argv[0], ligneRelevee) {
		t.Fatalf("après relance du démon : %q, attendu la ligne mémorisée", n.argv)
	}
}

// Une caméra dont un script relance hlcamd seul, 90 s après le démarrage :
// « killall hlcamd », attente de sa fin (20 s au plus), 3 s de pause, puis
// lancement. hlcamd manque donc une trentaine de secondes. Le gardien ne lance
// rien : ni à ce moment (avant 6 minutes il ne fait rien du tout), ni si le
// même script est rejoué à la main des heures plus tard (il lui faut une
// minute d'absence continue). Il retient la ligne du nouveau hlcamd.
func TestLaRelanceDUnScriptNEstJamaisCroisee(t *testing.T) {
	for _, repli := range []bool{false, true} { // boot.sh personnel, puis publié
		for _, absence := range []time.Duration{10 * time.Second, 30 * time.Second, 50 * time.Second} {
			r := newRig(t, "h265")
			r.FallbackOK = func() bool { return repli }
			r.up = 20 * time.Second // le démon vient de démarrer
			avant := []string{"/usr/bin/hlcamd", "-d", "75", "--iv-detection", "1", "--use-h265", "--no-720p", "--no-360p"}
			r.proc(300, "hlcamd", avant, nil) // celui du boot.sh
			r.run(70 * time.Second)           // jusqu'à 90 s
			r.kill(300)                       // killall hlcamd
			r.run(absence)
			r.proc(400, "hlcamd", ligneRelevee, nil) // relancé par le script
			r.neA(400, r.up)                         // lot D (LC-1) : son âge se lit, retenu à six minutes de vie
			r.run(20 * time.Minute)
			// des heures plus tard, le script est rejoué à la main, trois fois
			pid := 400
			for i := 0; i < 3; i++ {
				r.up += 2 * time.Hour
				r.clock = r.clock.Add(2 * time.Hour)
				r.kill(pid)
				r.run(absence)
				pid++
				r.proc(pid, "hlcamd", ligneRelevee, nil)
				r.run(5 * time.Minute)
			}
			if len(r.argv) != 0 {
				t.Fatalf("repli %v, absence %s : le gardien a lancé %d hlcamd par-dessus le script : %q", repli, absence, len(r.argv), r.argv)
			}
			if len(r.starts) != 0 {
				t.Fatalf("repli %v, absence %s : %d relances comptées", repli, absence, len(r.starts))
			}
			if !slices.Equal(r.HlcamdKeeper.argv, ligneRelevee) {
				t.Fatalf("repli %v, absence %s : ligne retenue %q, attendu celle du script", repli, absence, r.HlcamdKeeper.argv)
			}
			// et si ce hlcamd tombe pour de bon : c'est la ligne du script qui revient
			r.kill(pid)
			r.run(80 * time.Second)
			if len(r.argv) != 1 || !slices.Equal(r.argv[0], ligneRelevee) {
				t.Fatalf("repli %v, absence %s : relance %q, attendu la ligne du script", repli, absence, r.argv)
			}
		}
	}
}

// Le hlcamd du script est tué pendant qu'il meurt lentement (fil principal
// mort, d'autres encore retenus par le pilote vidéo) : tant qu'il en reste
// quelque chose, l'absence ne compte pas, et rien n'est lancé à côté.
func TestRienPendantQueLAncienMeurt(t *testing.T) {
	r := newRig(t, "h265")
	r.proc(300, "hlcamd", ligneRelevee, nil)
	r.run(time.Minute)
	r.kill(300)
	r.proc(300, "hlcamd", nil, nil) // plus de ligne de commande
	for _, id := range []string{"300", "301"} {
		r.write(r.procFile(300, "task/"+id+"/comm"), "hlcamd\n")
	}
	r.run(10 * time.Minute)
	if len(r.argv) != 0 {
		t.Fatal("hlcamd lancé à côté d'un autre qui n'a pas fini de mourir")
	}
	r.kill(300) // enfin parti : la minute d'absence commence ici
	r.run(50 * time.Second)
	if len(r.argv) != 0 {
		t.Fatal("relancé moins d'une minute après la fin réelle de l'ancien")
	}
	r.run(20 * time.Second)
	if len(r.argv) != 1 {
		t.Fatalf("relances = %d", len(r.argv))
	}
}

// Jamais de second hlcamd : un autre apparaît au dernier moment, alors que le
// gardien a déjà constaté l'absence et choisi sa ligne. Le dernier regard,
// juste avant le lancement, le voit : rien n'est lancé, rien n'est compté.
// Joué pour la ligne mémorisée (l'autre arrive pendant la lecture de la durée
// de marche) et pour le repli (pendant la lecture du boot.sh).
func TestJamaisDeSecondHlcamd(t *testing.T) {
	// ligne mémorisée
	r := newRig(t, "h265")
	r.proc(77, "hlcamd", ligneRelevee, nil)
	r.run(time.Minute)
	r.kill(77)
	arrive := false
	r.uptime = func() time.Duration {
		if r.clock.Sub(r.goneSince) >= r.AbsentFor && !arrive { // le passage où le gardien va lancer
			arrive = true
			r.proc(900, "hlcamd", ligneRelevee, nil) // lancé à cet instant par un script
		}
		return r.up
	}
	r.run(10 * time.Minute)
	if !arrive {
		t.Fatal("essai mal monté : le gardien n'est jamais arrivé au lancement")
	}
	if len(r.argv) != 0 || len(r.starts) != 0 {
		t.Fatalf("second hlcamd lancé à côté de celui du script (%d lancements, %d comptés)", len(r.argv), len(r.starts))
	}
	// repli
	r = newRig(t, "h265")
	arrive = false
	r.FallbackOK = func() bool {
		if !arrive {
			arrive = true
			r.proc(900, "hlcamd", ligneRelevee, nil)
		}
		return true
	}
	r.run(10 * time.Minute)
	if !arrive {
		t.Fatal("essai mal monté : le repli n'a jamais été envisagé")
	}
	if len(r.argv) != 0 || len(r.starts) != 0 {
		t.Fatalf("second hlcamd lancé en repli à côté de celui du script (%d lancements, %d comptés)", len(r.argv), len(r.starts))
	}
}

// Un hlcamd lancé par le gardien n'est pas doublé non plus : après son propre
// lancement il attend une minute entière, et le hlcamd présent arrête tout.
func TestPasDeDoubleApresSaPropreRelance(t *testing.T) {
	r := newRig(t, "h265")
	r.proc(77, "hlcamd", ligneRelevee, nil)
	r.run(time.Minute)
	r.kill(77)
	r.run(2 * time.Hour)
	if len(r.argv) != 1 {
		t.Fatalf("%d lancements pour une seule absence", len(r.argv))
	}
}
