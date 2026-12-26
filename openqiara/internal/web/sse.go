package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// sseEvent is a single server-sent event broadcast to connected clients.
type sseEvent struct {
	Type string `json:"type"` // "alarm", "sensors", "status"
	Data any    `json:"data"`
}

// sseHub is the fan-out for server-sent events. Sources push events into it,
// connected clients each receive their own copy via a buffered channel.
//
// Usage:
//
//	hub := newSSEHub()
//	hub.Publish(sseEvent{Type: "alarm", Data: snap})   // from engine callback
//	// In HTTP handler:
//	ch := hub.Subscribe(); defer hub.Unsubscribe(ch)
//	for ev := range ch { write to ResponseWriter }
type sseHub struct {
	mu      sync.RWMutex
	clients map[chan sseEvent]struct{}
	// lastByType stores the most recent event of each type so newly-connected
	// clients receive the current state immediately (no waiting for the next update).
	lastByType map[string]sseEvent
}

func newSSEHub() *sseHub {
	return &sseHub{
		clients:    make(map[chan sseEvent]struct{}),
		lastByType: make(map[string]sseEvent),
	}
}

// Publish sends an event to all subscribed clients. Non-blocking: if a client's
// buffer is full, the event is dropped for that client (slow consumer).
//
// Le lock est tenu pendant le send aux clients : Unsubscribe ne peut pas
// close un channel qu'on est en train d'écrire. Les sends étant
// non-bloquants (select + default), tenir le lock n'introduit pas de
// risque de deadlock, et Publish est suffisamment peu fréquent pour que
// la contention reste négligeable.
func (h *sseHub) Publish(ev sseEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.lastByType[ev.Type] = ev
	for ch := range h.clients {
		select {
		case ch <- ev:
		default:
			// Slow consumer — drop this event for this client.
		}
	}
}

// Subscribe registers a new client and returns its event channel.
// The channel is pre-filled with the latest event of each type (if any),
// so the client is immediately in sync with the current state.
func (h *sseHub) Subscribe() chan sseEvent {
	ch := make(chan sseEvent, 16)
	h.mu.Lock()
	h.clients[ch] = struct{}{}
	// Replay latest state snapshots to the new client.
	for _, ev := range h.lastByType {
		select {
		case ch <- ev:
		default:
		}
	}
	h.mu.Unlock()
	return ch
}

// maxSSEClients : plafond d'abonnés au flux d'événements. Chaque page ouverte
// en tient un ; 32 laissent de la marge à plusieurs tablettes et téléphones,
// et bornent la mémoire qu'un appareil défaillant ou malveillant peut prendre
// à la caméra (128 Mo, sans fichier d'échange).
const maxSSEClients = 32

// TrySubscribe inscrit un abonné comme Subscribe, sauf s'il y en a déjà max :
// il rend alors faux, et rien n'est inscrit.
func (h *sseHub) TrySubscribe(max int) (chan sseEvent, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.clients) >= max {
		return nil, false
	}
	ch := make(chan sseEvent, 16)
	h.clients[ch] = struct{}{}
	for _, ev := range h.lastByType {
		select {
		case ch <- ev:
		default:
		}
	}
	return ch, true
}

// count rend le nombre d'abonnés.
func (h *sseHub) count() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

// Unsubscribe removes a client and closes its channel.
func (h *sseHub) Unsubscribe(ch chan sseEvent) {
	h.mu.Lock()
	delete(h.clients, ch)
	h.mu.Unlock()
	close(ch)
}

// HandleEvents is the HTTP handler that upgrades the request to SSE.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	// Chaque abonné tient une place (maxSSEClients) : pas pour un autre site.
	if fromOtherSite(r) {
		writeErr(w, http.StatusForbidden, "flux d'événements refusé : il est demandé par un autre site que la page de la caméra")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "streaming non supporté par ce transport")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no") // disable nginx buffering if behind one
	w.WriteHeader(http.StatusOK)

	ch, ok := s.hub.TrySubscribe(maxSSEClients)
	if !ok {
		// Trop d'abonnés : celui-ci n'est pas inscrit. La consigne « retry »
		// fait réessayer le navigateur dans 30 s, quand une place sera libre.
		_, _ = fmt.Fprint(w, "retry: 30000\n: trop de clients, nouvel essai dans 30 s\n\n")
		flusher.Flush()
		return
	}
	defer s.hub.Unsubscribe(ch)

	// Send an initial comment line to flush headers immediately.
	_, _ = fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	// Ping every 30s to keep the connection alive through proxies.
	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case ev, ok := <-ch:
			if !ok {
				return
			}
			payload, err := json.Marshal(ev.Data)
			if err != nil {
				continue
			}
			// SSE format: "event: <type>\ndata: <json>\n\n"
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, payload); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

// PublishEvent is a public method for other goroutines to inject events into the hub.
// Used by main.go callbacks (alarm engine, camera events).
func (s *Server) PublishEvent(eventType string, data any) {
	if s.hub == nil {
		return
	}
	s.hub.Publish(sseEvent{Type: eventType, Data: data})
}
