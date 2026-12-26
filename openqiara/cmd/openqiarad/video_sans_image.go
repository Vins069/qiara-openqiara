package main

import (
	"context"
	"sync"
	"time"

	"github.com/caligone/openqiara/internal/camera"
	"github.com/caligone/openqiara/internal/mediahub"
)

// « Vidéo sans image » (V20, D-002, ticket 3) : l'entité de Home Assistant qui dit que la vidéo est aveugle. Elle
// s'allume quand le gardien arrête un hlcamd relancé sans image (donc avant le redémarrage de la caméra), et quand un
// lecteur attend une image depuis deux minutes, cache ouvert. Personne ne regarde, ou cache fermé : rien ne dit si la
// vidéo marche, l'état est inconnu. Prévenir seulement : rien n'est relancé ni redémarré d'ici.
const (
	noPictureAfter = 2 * time.Minute
	// noPictureGrace : le temps normal d'une première image. Un lecteur parti avant (vignette, sonde d'une demi-seconde)
	// n'ouvre pas d'attente : des visites brèves et répétées ne font jamais une panne.
	noPictureGrace = 5 * time.Second
	// noPictureForget : un lecteur (Frigate, go2rtc) qui se décourage revient aussitôt. L'attente continue s'il revient
	// avant ce délai ; après, plus personne ne regarde.
	noPictureForget = time.Minute
	noPictureEvery  = 2 * time.Second
)

const noPictureReason = "aucune image depuis 2 minutes pour un lecteur de la vidéo, cache ouvert"

// noPictureWatch suit ce que voient les lecteurs. step est appelé à intervalles réguliers, par une seule tâche.
type noPictureWatch struct {
	mu      sync.Mutex
	state   string // "ON", "OFF" ou "" (inconnu)
	last    time.Time
	watched time.Time     // dernier passage où quelqu'un regardait
	waited  time.Duration // attente sans image, tous lecteurs réunis
	seen    uint64
}

// step rend vrai si l'état a changé. since et pictures viennent du concentrateur (Hub.Watch).
func (w *noPictureWatch) step(now, since time.Time, pictures uint64, shutterOpen bool) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	before, elapsed := w.state, now.Sub(w.last)
	picture := pictures != w.seen
	w.last, w.seen = now, pictures
	switch {
	case !shutterOpen:
		w.state, w.waited, w.watched = "", 0, time.Time{}
	case picture:
		w.state, w.waited, w.watched = "OFF", 0, now
	case since.IsZero():
		if now.Sub(w.watched) >= noPictureForget {
			w.state, w.waited = "", 0
		}
	default:
		w.watched = now
		if wait := now.Sub(since) - noPictureGrace; w.waited > 0 {
			w.waited += elapsed
		} else if wait > 0 {
			w.waited = min(wait, elapsed)
		}
		if w.waited >= noPictureAfter {
			w.state = "ON"
		}
	}
	return w.state != before
}

// diag est la part de la vidéo dans le relevé : l'état (nul : inconnu), et ses attributs.
func (w *noPictureWatch) diag(rep camera.KeeperReport) map[string]any {
	w.mu.Lock()
	state := w.state
	w.mu.Unlock()
	r := map[string]any{"video_no_picture": nil, "video_restarts": rep.Restarts, "video_last_reason": rep.Reason}
	switch {
	case rep.NoPicture && state != "OFF":
		r["video_no_picture"] = "ON"
	case state == "ON":
		r["video_no_picture"], r["video_last_reason"] = "ON", noPictureReason
	case state != "":
		r["video_no_picture"] = state
	}
	return r
}

// run tient le suivi jusqu'à la fin de ctx ; changed est appelé à chaque changement d'état et ne doit pas attendre.
func (w *noPictureWatch) run(ctx context.Context, hub *mediahub.Hub, shutterOpen func() bool, changed func()) {
	t := time.NewTicker(noPictureEvery)
	defer t.Stop()
	w.last = time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			since, pictures := hub.Watch()
			if w.step(now, since, pictures, shutterOpen()) {
				changed()
			}
		}
	}
}
