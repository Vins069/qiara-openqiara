// Package web provides the embedded web UI and REST API.
package web

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/caligone/openqiara/internal/camera"
	"github.com/caligone/openqiara/internal/config"
	"github.com/caligone/openqiara/internal/homenet"
	"github.com/caligone/openqiara/internal/mqtt"
	"github.com/caligone/openqiara/internal/ota"
	"github.com/caligone/openqiara/internal/sigupdate"
	"golang.org/x/net/netutil"
)

// MQTTCallbacks allows the web server to trigger publisher updates on sensor changes.
// Despite the name, callbacks here are not MQTT-specific — HomeKit also uses
// OnSensorsChanged to rebuild its bridge when the sensor list mutates.
type MQTTCallbacks struct {
	// OnSensorRenamed is called when a sensor is renamed. It should re-publish discovery.
	OnSensorRenamed func(ctx context.Context, sensor camera.Sensor) error
	// OnSensorDeleted is called when a sensor is deleted. It should remove discovery.
	OnSensorDeleted func(ctx context.Context, sensorID int) error
	// OnSensorsChanged is called after the persisted sensor list mutates
	// (pairing complete, deletion). Publishers that need to rebuild their
	// view of the world from scratch (HomeKit bridge) wire this. Called
	// AFTER the per-sensor callbacks above so MQTT discovery is in sync first.
	OnSensorsChanged func(ctx context.Context)
	// OnAlarmCommand dispatches a UI alarm command (arm_away, arm_night, disarm)
	// to the same handler that processes MQTT/HomeKit commands. In alarmo mode
	// this forwards to alarmo/command; in standalone it feeds the local engine.
	OnAlarmCommand func(ctx context.Context, cmd string)
	// OnAlarmOrder fait comme OnAlarmCommand et le remplace s'il est réglé
	// (V20) : il rend une erreur, écrite pour l'utilisateur, quand l'ordre n'a
	// pas été transmis. La page l'affiche et ne se dit pas « armée ».
	OnAlarmOrder func(ctx context.Context, cmd string) error
}

// AlarmSnapshot represents the current alarm state for the API.
// Fields match internal/alarm.Snapshot.
type AlarmSnapshot struct {
	State          string `json:"state"`
	ArmedAt        int64  `json:"armed_at,omitempty"`
	TriggeredBy    int    `json:"triggered_by,omitempty"`
	PreviousState  string `json:"previous_state,omitempty"`
	TimerRemaining int    `json:"timer_remaining,omitempty"`
	// RestartRequired : le mode d'alarme réglé n'est pas encore en service.
	RestartRequired bool `json:"restart_required,omitempty"`
}

// AlarmProvider is the interface the web server uses to query and command the alarm engine.
// It breaks the cyclic dependency between web and alarm packages.
//
// HandleCommand reçoit une commande sans qualification de source — les call
// sites internes au web (handler POST /api/alarm) sont par construction des
// commandes distantes (HTTP), donc l'implémentation route en SourceRemote.
type AlarmProvider interface {
	Snapshot() AlarmSnapshot
	HandleCommand(cmd string)
	SetTimings(arming, pending time.Duration)
}

// Server serves the web UI and REST API for managing OpenQiara.
type Server struct {
	cam       camera.Client
	store     *config.Store
	mqttOK    func() bool
	mqttCB    *MQTTCallbacks
	startTime time.Time
	log       *slog.Logger
	srv       *http.Server
	staticFS  fs.FS
	version   string // build info string ; empty = unknown

	alarmMu    sync.RWMutex
	alarmState string // fallback when no alarm provider is attached

	alarmProvider AlarmProvider

	// Ce qui tourne depuis le démarrage : le mode d'alarme et les réglages MQTT
	// changés par la page n'entrent en service qu'au suivant.
	alarmModeInService string // sous alarmMu
	mqttInService      config.MQTTConfig

	cachedSensorCount int

	hub      *sseHub
	stopTick chan struct{}

	// debugEnabled active les endpoints /api/debug/* (envoi PKT brut au MCU,
	// séquences sirène arbitraires). Désactivé par défaut — ces endpoints
	// peuvent brick le MCU (opcodes 0x03, 0x08) ou stresser un capteur.
	debugEnabled bool

	// hlcamd permet le lazy healing du pipeline HLS (resume_streams si la
	// playlist n'est pas écrite depuis >maxAge). nil = pas de healing,
	// /api/stream/start fait un resume direct par exec.Command.
	hlcamd *camera.HlcamdResumer
	// hls serves /stream/ (internal/hlsserver).
	hls http.Handler

	// ota expose les endpoints /api/update/*. nil = endpoints renvoient
	// 503 (pas configuré en build local sans -ldflags).
	otaClient    *ota.Client
	otaInstaller *ota.Installer
	// signed : attachée après le démarrage du serveur (main crée la mise à jour signée plus tard) ; lue
	// par les requêtes en cours, d'où le pointeur atomique.
	signed atomic.Pointer[sigupdate.Updater]
	// bootScript : état de boot.sh, attaché de la même façon (absent hors OpenQIARA Claude).
	bootScript atomic.Pointer[func() string]

	// home dit si une adresse est de la maison (cross_site.go) : sans mot de
	// passe, la page ne répond qu'à celles-là.
	home homenet.Guard
	// outsiders compte les demandes refusées pour cette raison depuis la
	// dernière ligne de journal, outsiderSaid date cette ligne (secondes).
	outsiders    atomic.Int64
	outsiderSaid atomic.Int64
	// pass vérifie le mot de passe de la page (passgate.go).
	pass *passGate
}

// listSensors returns the paired sensors with their live state.
func (s *Server) listSensors(context.Context) ([]camera.Sensor, error) {
	return s.cam.CachedSensors(), nil
}

// SetAlarmProvider attaches the alarm engine to the web server.
// Safe to call after Start.
func (s *Server) SetAlarmProvider(p AlarmProvider) {
	s.alarmMu.Lock()
	defer s.alarmMu.Unlock()
	s.alarmProvider = p
}

// NewServer creates a new web server.
func NewServer(cam camera.Client, store *config.Store, mqttOK func() bool, mqttCB *MQTTCallbacks, staticFS fs.FS, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	var running config.Config
	if store != nil {
		running = store.Get()
	}
	return &Server{
		alarmModeInService: running.AlarmMode(),
		mqttInService:      running.MQTT,

		cam:        cam,
		store:      store,
		mqttOK:     mqttOK,
		mqttCB:     mqttCB,
		startTime:  time.Now(),
		log:        logger,
		staticFS:   staticFS,
		alarmState: "disarmed",
		hub:        newSSEHub(),
		stopTick:   make(chan struct{}),
		pass:       newPassGate(logger),
	}
}

// EnableDebugEndpoints expose /api/debug/* (PKT brut, sirène raw).
// À n'activer qu'en développement.
func (s *Server) EnableDebugEndpoints() {
	s.debugEnabled = true
}

// SetHlcamdResumer attache le helper de lazy healing du pipeline HLS.
// Si non appelé, /api/stream/start exec fbxbusctl directement et les
// requêtes GET /stream/ ne tentent aucun resume.
func (s *Server) SetHlcamdResumer(h *camera.HlcamdResumer) {
	s.hlcamd = h
}

// SetHLS serves /stream/ from h (internal/hlsserver) instead of hls's
// files.
func (s *Server) SetHLS(h http.Handler) {
	s.hls = h
}

// SetVersion sets the build version exposed in /api/status. Called from
// main.go with BuildInfo() — empty string is acceptable (= unknown).
func (s *Server) SetVersion(v string) {
	s.version = v
}

// SetSignedUpdate attache la mise à jour signée (API /api/v1/update/signed).
func (s *Server) SetSignedUpdate(u *sigupdate.Updater) { s.signed.Store(u) }

// SetBootScriptState attache l'état de /data/boot.sh (bootsh.Updater.State), montré par
// /api/v1/update/signed à côté du réglage boot_script.
func (s *Server) SetBootScriptState(f func() string) { s.bootScript.Store(&f) }

// SetOTA attache le client GitHub Releases et l'installer. Si non
// appelé, les endpoints /api/update/* renvoient 503.
func (s *Server) SetOTA(client *ota.Client, installer *ota.Installer) {
	s.otaClient = client
	s.otaInstaller = installer
}

// SetAlarmState updates the alarm state from an external source (e.g. KPD event).
func (s *Server) SetAlarmState(state string) {
	s.alarmMu.Lock()
	defer s.alarmMu.Unlock()
	s.alarmState = state
}

// SetAlarmModeInService dit le mode d'alarme réellement lancé, "standalone" ou
// "alarmo". Sans cet appel, c'est celui de la configuration à la création du
// serveur : juste, sauf s'il change pendant que la caméra démarre.
func (s *Server) SetAlarmModeInService(mode string) {
	s.alarmMu.Lock()
	defer s.alarmMu.Unlock()
	s.alarmModeInService = mode
}

// alarmRestartRequired dit si le mode d'alarme réglé attend un redémarrage : le
// moteur d'alarme n'est créé qu'au démarrage, et rien n'arme avant (V20, G-03).
func (s *Server) alarmRestartRequired() bool {
	if s.store == nil {
		return false
	}
	return s.store.Get().AlarmMode() != s.alarmInService()
}

// alarmInService rend le mode d'alarme en service, "standalone" ou "alarmo".
func (s *Server) alarmInService() string {
	s.alarmMu.RLock()
	defer s.alarmMu.RUnlock()
	return s.alarmModeInService
}

// Start begins serving on the given address (e.g. ":80") in a new goroutine.
// Returns immediately. Call Shutdown to stop.
func (s *Server) Start(addr string) error {
	mux, err := s.routes()
	if err != nil {
		return err
	}

	s.srv = s.httpServer(addr, s.handler(mux))

	go func() {
		s.log.Info("web server starting", "addr", addr)
		// Ce que fait ListenAndServe, avec le plafond de connexions en plus.
		if addr == "" {
			addr = ":http"
		}
		ln := s.openPort(addr)
		if ln == nil {
			return // arrêté entre-temps
		}
		err := s.srv.Serve(s.listen(ln, maxConns))
		if err != nil && err != http.ErrServerClosed {
			s.log.Error("web server error", "error", err)
		}
	}()

	// Periodic status + alarm timer updates pushed into the SSE hub.
	go s.tickLoop()

	return nil
}

// portRetry : attente entre deux essais d'ouvrir le port de la page.
const portRetry = 5 * time.Second

// openPort ouvre le port de la page, et réessaie tant qu'il est pris : un ancien
// processus qui tarde à s'arrêter privait la caméra de sa page jusqu'à la relance
// suivante (V20, constat G-15). nil : le serveur a été arrêté. Au journal, le
// premier échec, puis un par minute.
func (s *Server) openPort(addr string) net.Listener {
	for n := 0; ; n++ {
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			if n > 0 {
				s.log.Info("web server: port open", "addr", addr, "tries", n+1)
			}
			return ln
		}
		if n%12 == 0 {
			s.log.Error("web server: cannot open the port, trying again", "addr", addr, "every", portRetry, "error", err)
		}
		select {
		case <-s.stopTick:
			return nil
		case <-time.After(portRetry):
		}
	}
}

// Plafonds du serveur de la page. La caméra a 128 Mo de mémoire, sans fichier
// d'échange, et le même processus porte l'alarme : ce qu'un appareil défaillant
// ou malveillant peut lui prendre est borné, loin au-dessus d'un usage normal
// (un navigateur ouvre six connexions au plus par page).
const (
	maxConns       = 128      // connexions ouvertes à la fois ; les suivantes attendent leur tour
	maxHeaderBytes = 16 << 10 // en-têtes d'une requête (1 Mio par défaut)
)

// httpServer rend le serveur HTTP de la page, avec ses délais et ses plafonds.
func (s *Server) httpServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:        addr,
		Handler:     h,
		ReadTimeout: 10 * time.Second,
		// Une connexion muette rend sa place après 5 s.
		ReadHeaderTimeout: 5 * time.Second,
		MaxHeaderBytes:    maxHeaderBytes,
		// No WriteTimeout: SSE connections stay open indefinitely.
		// Regular handlers have their own deadlines via context if needed.
	}
}

// limitConns borne le nombre de connexions ouvertes à la fois : au-delà,
// l'acceptation attend qu'une place se libère.
func limitConns(ln net.Listener, n int) net.Listener { return netutil.LimitListener(ln, n) }

// routes construit le mux complet. Séparé de Start pour que les tests
// puissent router de vraies requêtes sans ouvrir de socket.
func (s *Server) routes() (*http.ServeMux, error) {
	mux := http.NewServeMux()

	// --- API v1 ---
	//
	// Deux familles cohabitent sous /api/v1, et la distinction est
	// sémantique, pas cosmétique :
	//
	//   RESSOURCES (/sensors, /config, /alarm, /kpd) — un état qu'on lit et
	//   qu'on écrit. GET est sûr, PUT est idempotent, la réponse décrit
	//   l'état obtenu.
	//
	//   COMMANDES (/commands/*) — un effet matériel déclenché sur le MCU ou
	//   la caméra : reboot, sirène, volet, flux, OTA. Non idempotentes,
	//   asynchrones, sans état propre à lire. Leur 200 signifie ACCEPTÉ,
	//   pas EFFECTUÉ : /commands/reboot répond avant de redémarrer, et
	//   /commands/alarm renvoie un état optimiste que le mode alarmo
	//   corrigera via MQTT quelques centaines de ms plus tard.
	//
	// Ne pas « corriger » les commandes en ressources REST : elles ne
	// modélisent pas un état, elles déclenchent un effet.

	// Ressources — capteurs
	mux.HandleFunc("GET /api/v1/sensors", s.limitBody(s.handleSensors))
	mux.HandleFunc("POST /api/v1/sensors/pair", s.limitBody(s.handleStartPairing))
	mux.HandleFunc("GET /api/v1/sensors/pair/{session}", s.limitBody(s.handlePollPairing))
	mux.HandleFunc("DELETE /api/v1/sensors/pair/{session}", s.limitBody(s.handleStopPairing))
	mux.HandleFunc("DELETE /api/v1/sensors/{id}", s.limitBody(s.handleDeleteSensor))
	mux.HandleFunc("PUT /api/v1/sensors/{id}", s.limitBody(s.handleUpdateSensor))

	// Ressources — codes du clavier. Mono-KPD assumé : s'il y a
	// plusieurs claviers appairés, on répond 409 plutôt que d'en choisir
	// un au hasard (cf. requireSingleKPD).
	mux.HandleFunc("GET /api/v1/kpd/codes", s.limitBody(s.handleGetKPDCodes))
	mux.HandleFunc("PUT /api/v1/kpd/codes", s.limitBody(s.handlePutKPDCodes))

	// Ressources — configuration. Chaque sous-ressource a son GET
	// symétrique ; /api/v1/config reste l'agrégat de lecture.
	mux.HandleFunc("GET /api/v1/config", s.limitBody(s.handleGetConfig))
	mux.HandleFunc("GET /api/v1/config/mqtt", s.limitBody(s.handleGetMQTT))
	mux.HandleFunc("PUT /api/v1/config/mqtt", s.limitBody(s.handleUpdateMQTT))
	mux.HandleFunc("GET /api/v1/config/homekit", s.limitBody(s.handleGetHomeKit))
	mux.HandleFunc("PUT /api/v1/config/homekit", s.limitBody(s.handleUpdateHomeKit))
	mux.HandleFunc("GET /api/v1/config/admin", s.limitBody(s.handleGetAdmin))
	mux.HandleFunc("PUT /api/v1/config/admin", s.limitBody(s.handleUpdateAdmin))
	mux.HandleFunc("DELETE /api/v1/config/admin", s.limitBody(s.handleDeleteAdmin))
	mux.HandleFunc("GET /api/v1/config/alarm", s.limitBody(s.handleGetAlarmConfig))
	mux.HandleFunc("PUT /api/v1/config/alarm", s.limitBody(s.handleUpdateAlarm))
	mux.HandleFunc("GET /api/v1/config/web", s.limitBody(s.handleGetWeb))
	mux.HandleFunc("PUT /api/v1/config/web", s.limitBody(s.handleUpdateWeb))
	mux.HandleFunc("GET /api/v1/config/update", s.limitBody(s.handleGetUpdateConfig))
	mux.HandleFunc("PUT /api/v1/config/update", s.limitBody(s.handlePutUpdateConfig))

	// Ressources — état courant (lecture seule)
	mux.HandleFunc("GET /api/v1/status", s.limitBody(s.handleStatus))
	mux.HandleFunc("GET /api/v1/alarm", s.limitBody(s.handleGetAlarm))
	mux.HandleFunc("GET /api/v1/update", s.limitBody(s.handleUpdateCheck))
	mux.HandleFunc("GET /api/v1/update/status", s.limitBody(s.handleUpdateStatus))
	mux.HandleFunc("GET /api/v1/update/signed", s.limitBody(s.handleGetSignedUpdate))
	mux.HandleFunc("PUT /api/v1/update/signed", s.limitBody(s.handlePutSignedUpdate))

	// Commandes — 200 = accepté, pas effectué.
	mux.HandleFunc("POST /api/v1/commands/alarm", s.limitBody(s.handleSetAlarm))
	mux.HandleFunc("POST /api/v1/commands/reboot", s.limitBody(s.handleReboot))
	mux.HandleFunc("POST /api/v1/commands/shutter", s.limitBody(s.handleShutter))
	mux.HandleFunc("POST /api/v1/commands/siren/test", s.limitBody(s.handleSirenTest))
	mux.HandleFunc("POST /api/v1/commands/siren/alarm_test", s.limitBody(s.handleSirenAlarmTest))
	mux.HandleFunc("POST /api/v1/commands/stream/start", s.limitBody(s.handleStartStream))
	mux.HandleFunc("POST /api/v1/commands/update/install", s.limitBody(s.handleUpdateInstall))
	if s.debugEnabled {
		mux.HandleFunc("POST /api/v1/commands/debug/pkt", s.limitBody(s.handleDebugPKT))
		mux.HandleFunc("POST /api/v1/commands/debug/siren/sequence", s.limitBody(s.handleDebugSirenSeq))
	}

	// Flux d'événements (SSE) et segments HLS.
	mux.HandleFunc("GET /api/v1/events", s.limitBody(s.handleEvents))
	mux.HandleFunc("GET /stream/", s.limitBody(s.handleHLSStream))

	// Deux filets distincts, à ne pas confondre :
	//
	//   /api/v1/… inconnu → 404. C'est une route absente DANS la version
	//   courante : une faute de frappe, une méthode non supportée, ou une
	//   route pas encore déployée.
	//
	//   /api/… non versionné → 410. La ressource a existé et ne reviendra
	//   pas. Sans ce filet, un vieux client tomberait sur le FileServer et
	//   recevrait l'index.html en 200 — un échec silencieux bien pire.
	//
	// Le pattern /api/v1/ est plus spécifique que /api/, donc ServeMux le
	// choisit en premier. Les confondre ferait répondre « utiliser /api/v1 »
	// à un client déjà sur /api/v1, et surtout 410 est terminal : un cache
	// est en droit de le mémoriser définitivement, ce qui condamnerait toute
	// route v1 ajoutée plus tard.
	//
	// Enregistrés par méthode et non en pattern nu : un pattern sans méthode
	// entre en conflit avec le `GET /` du FileServer (ServeMux panique au
	// montage, "matches fewer methods but has a more general path pattern").
	// HEAD est absent pour la même raison — ServeMux le traite comme un
	// sous-ensemble de GET, donc `HEAD /api/` entrerait en conflit avec
	// chaque `GET /api/v1/…`. Un HEAD est donc servi par le `GET /api/…`
	// correspondant, sans corps de réponse : sans conséquence.
	for _, m := range []string{"GET", "POST", "PUT", "DELETE", "PATCH"} {
		mux.HandleFunc(m+" /api/v1/", s.limitBody(s.handleNotFoundV1))
		mux.HandleFunc(m+" /api/", s.limitBody(s.handleGoneUnversioned))
	}

	// Static files (SPA)
	staticSub, err := fs.Sub(s.staticFS, "static")
	if err != nil {
		return nil, fmt.Errorf("embed sub: %w", err)
	}
	fileServer := http.FileServer(http.FS(staticSub))
	mux.Handle("GET /", fileServer)

	return mux, nil
}

// tickLoop periodically pushes status and timer updates into the SSE hub.
// Runs at 1s during active timers (arming/pending/triggered) and 5s otherwise.
func (s *Server) tickLoop() {
	t := time.NewTicker(1 * time.Second)
	defer t.Stop()

	var lastStatusPush time.Time
	for {
		select {
		case <-s.stopTick:
			return
		case now := <-t.C:
			// Push alarm snapshot if the engine is in a timer state.
			s.alarmMu.RLock()
			provider := s.alarmProvider
			s.alarmMu.RUnlock()
			if provider != nil {
				snap := provider.Snapshot()
				if snap.TimerRemaining > 0 {
					s.hub.Publish(sseEvent{Type: "alarm", Data: snap})
				}
			}

			// Push a status update every 5 seconds.
			if now.Sub(lastStatusPush) >= 5*time.Second {
				lastStatusPush = now
				s.hub.Publish(sseEvent{Type: "status", Data: s.buildStatus()})
			}
		}
	}
}

// buildStatus returns the current status payload for periodic SSE pushes.
// IMPORTANT: this MUST NOT call cam.Sensors() or any other MCU call — it runs
// every 5s on a ticker and would interfere with pairing/reinit dialogs on the
// CTRL channel. The sensor count is cached via sensorCount()/setSensorCount().
func (s *Server) buildStatus() map[string]any {
	s.alarmMu.RLock()
	count := s.cachedSensorCount
	s.alarmMu.RUnlock()
	return map[string]any{
		"mqtt_connected": s.mqttOK != nil && s.mqttOK(),
		"sensor_count":   count,
		"uptime":         int(time.Since(s.startTime).Seconds()),
		"version":        s.version,
	}
}

// SetSensorCount updates the cached sensor count used by the tick loop.
// Called from main.go after Sensors() returns successfully.
func (s *Server) SetSensorCount(n int) {
	s.alarmMu.Lock()
	s.cachedSensorCount = n
	s.alarmMu.Unlock()
}

// Shutdown gracefully stops the server.
func (s *Server) Shutdown(ctx context.Context) error {
	if s.stopTick != nil {
		select {
		case <-s.stopTick:
			// already closed
		default:
			close(s.stopTick)
		}
	}
	if s.srv == nil {
		return nil
	}
	return s.srv.Shutdown(ctx)
}

// --- Middleware ---

// maxBodyBytes bounds a request body on the API: the largest
// legitimate body (a configuration) is well under a few kilobytes, and the
// camera has about 128 MB of RAM with no swap. Past the limit the JSON
// decoder fails and the handler answers 400.
const maxBodyBytes = 64 << 10

func (s *Server) limitBody(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		}
		next(w, r)
	}
}

// handler is the chain every request goes through before the routes.
func (s *Server) handler(mux http.Handler) http.Handler {
	return s.protectHeaders(s.blockOtherSites(s.basicAuth(mux)))
}

// basicAuth is a middleware that requires HTTP Basic Auth when the admin
// password is configured. If the password is empty, it is a no-op.
// Username is fixed to "admin".
func (s *Server) basicAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg := s.store.Get()

		// Pas d'auth configurée → accès ouvert.
		if !cfg.Admin.AuthEnabled() {
			next.ServeHTTP(w, r)
			return
		}

		user, pass, ok := r.BasicAuth()
		from, home := s.home.Remote(r.RemoteAddr)
		if !ok || user != "admin" || !s.pass.check(r.Context(), cfg.Admin, from, home, pass) {
			w.Header().Set("WWW-Authenticate", `Basic realm="OpenQiara"`)
			http.Error(w, "Authentification requise", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// --- Handlers ---

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	sensors, err := s.listSensors(r.Context())
	sensorCount := 0
	if err == nil {
		sensorCount = len(sensors)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"uptime":         int(time.Since(s.startTime).Seconds()),
		"mqtt_connected": s.mqttOK(),
		"sensor_count":   sensorCount,
		"version":        s.version,
	})
}

func (s *Server) handleSensors(w http.ResponseWriter, r *http.Request) {
	sensors, err := s.listSensors(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "impossible de lister les capteurs: "+err.Error())
		return
	}

	type sensorWithMeta struct {
		camera.Sensor
		Label        string `json:"label"`
		NightAllowed bool   `json:"night_allowed"`
		Instant      bool   `json:"instant"`
	}
	entries := make(map[int]config.SensorEntry)
	for _, se := range s.store.Get().Sensors {
		entries[se.ID] = se
	}
	result := make([]sensorWithMeta, 0, len(sensors))
	for _, sensor := range sensors {
		se := entries[sensor.ID]
		result = append(result, sensorWithMeta{Sensor: sensor, Label: se.Label, NightAllowed: se.NightAllowed, Instant: se.Instant})
	}

	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleStartPairing(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Type string `json:"type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON invalide")
		return
	}
	body.Type = strings.ToUpper(strings.TrimSpace(body.Type))
	if body.Type == "" {
		writeErr(w, http.StatusBadRequest, "champ 'type' requis (DWS, PIR, SRN, KPD)")
		return
	}
	session, err := s.cam.StartPairing(r.Context(), body.Type)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "échec démarrage appairage: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"session": session})
}

func (s *Server) handlePollPairing(w http.ResponseWriter, r *http.Request) {
	session, err := strconv.Atoi(r.PathValue("session"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "session d'appairage invalide")
		return
	}

	sensor, done, err := s.cam.PollPairing(r.Context(), session)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erreur polling appairage: "+err.Error())
		return
	}

	// The radio client saved the paired sensor in the config already.
	if done && sensor != nil {
		if s.mqttCB != nil && s.mqttCB.OnSensorsChanged != nil {
			s.mqttCB.OnSensorsChanged(r.Context())
		}
	}

	resp := map[string]any{"done": done}
	if sensor != nil {
		resp["sensor"] = sensor
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleStopPairing(w http.ResponseWriter, r *http.Request) {
	session, err := strconv.Atoi(r.PathValue("session"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "session d'appairage invalide")
		return
	}

	if err := s.cam.StopPairing(r.Context(), session); err != nil {
		writeErr(w, http.StatusInternalServerError, "échec annulation appairage: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteSensor(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	// `pair` est un segment littéral du même niveau que {id} : une requête
	// sur /sensors/pair sans session atterrit ici. Répondre « ID capteur
	// invalide » enverrait le client sur une fausse piste.
	if idStr == "pair" {
		writeErr(w, http.StatusNotFound, "session d'appairage manquante (/sensors/pair/{session})")
		return
	}
	id, err := strconv.Atoi(idStr)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "ID capteur invalide")
		return
	}

	if err := s.cam.DeleteSensor(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "échec suppression capteur: "+err.Error())
		return
	}

	// Remove from MQTT
	if s.mqttCB != nil && s.mqttCB.OnSensorDeleted != nil {
		if err := s.mqttCB.OnSensorDeleted(r.Context(), id); err != nil {
			s.log.Warn("mqtt remove discovery failed", "id", id, "error", err)
		}
	}

	// Remove from config and persist deletion
	_ = s.store.Update(func(c *config.Config) {
		for i := range c.Sensors {
			if c.Sensors[i].ID == id {
				c.Sensors = append(c.Sensors[:i], c.Sensors[i+1:]...)
				break
			}
		}
		// Persist deleted ID so it doesn't come back from GetNodes after reboot
		for _, did := range c.DeletedIDs {
			if did == id {
				return // already in the list
			}
		}
		c.DeletedIDs = append(c.DeletedIDs, id)
	})

	if s.mqttCB != nil && s.mqttCB.OnSensorsChanged != nil {
		s.mqttCB.OnSensorsChanged(r.Context())
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleUpdateSensor met à jour les métadonnées d'un capteur : libellé et
// flags de comportement alarme. Le nom d'origine (handleRenameSensor) ne
// décrivait plus que le premier des six champs acceptés.
func (s *Server) handleUpdateSensor(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	if idStr == "pair" {
		writeErr(w, http.StatusNotFound, "route inconnue (/sensors/pair n'accepte que POST et DELETE)")
		return
	}
	id, err := strconv.Atoi(idStr)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "ID capteur invalide")
		return
	}

	var body struct {
		Label        *string `json:"label,omitempty"`
		NightAllowed *bool   `json:"night_allowed,omitempty"`
		Instant      *bool   `json:"instant,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON invalide")
		return
	}
	if body.Label != nil {
		trimmed := strings.TrimSpace(*body.Label)
		if !validLabel(trimmed) {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("nom de capteur invalide : %d caractères affichables au plus", maxLabelLen))
			return
		}
		body.Label = &trimmed
	}
	if body.Label == nil && body.NightAllowed == nil && body.Instant == nil {
		writeErr(w, http.StatusBadRequest, "au moins un champ requis")
		return
	}

	apply := func(e *config.SensorEntry) {
		if body.Label != nil {
			e.Label = *body.Label
		}
		if body.NightAllowed != nil {
			e.NightAllowed = *body.NightAllowed
		}
		if body.Instant != nil {
			e.Instant = *body.Instant
		}
	}

	if err := s.store.Update(func(c *config.Config) {
		for i := range c.Sensors {
			if c.Sensors[i].ID == id {
				apply(&c.Sensors[i])
				return
			}
		}
		entry := config.SensorEntry{ID: id}
		apply(&entry)
		c.Sensors = append(c.Sensors, entry)
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "échec sauvegarde: "+err.Error())
		return
	}

	// Re-publish MQTT discovery with new name (only if label was updated).
	if body.Label != nil && s.mqttCB != nil && s.mqttCB.OnSensorRenamed != nil {
		sensor := camera.Sensor{ID: id, Label: *body.Label}
		// Enrich with type info from camera
		if sensors, err := s.listSensors(r.Context()); err == nil {
			for _, cs := range sensors {
				if cs.ID == id {
					sensor.Type = cs.Type
					sensor.TypeName = cs.TypeName
					break
				}
			}
		}
		if err := s.mqttCB.OnSensorRenamed(r.Context(), sensor); err != nil {
			s.log.Warn("mqtt rename discovery failed", "id", id, "error", err)
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// maskedSecret remplace tout secret renvoyé en lecture. Le handler d'écriture
// le reconnaît et laisse alors la valeur stockée intacte, ce qui permet à
// l'UI de renvoyer la config telle qu'elle l'a reçue sans effacer le mot de
// passe.
const maskedSecret = "********"

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Get()
	masked := cfg.MQTT
	if masked.Password != "" {
		masked.Password = maskedSecret
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mqtt":    masked,
		"homekit": maskHomeKit(cfg.HomeKit),
		"admin":   map[string]any{"password_set": cfg.Admin.AuthEnabled()},
		"web":     map[string]any{"enabled": cfg.WebEnabled()},
		"alarm":   s.alarmConfigPayload(),
		"update":  cfg.Update,
	})
}

// handleNotFoundV1 répond aux routes /api/v1/* qui n'existent pas dans cette
// version : faute de frappe, méthode non supportée, ou route pas encore
// déployée. 404 et non 410 — la ressource n'a pas disparu, elle n'a jamais
// existé ici, et un client a le droit de réessayer après une mise à jour.
func (s *Server) handleNotFoundV1(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusNotFound, map[string]any{
		"error":  "route inconnue",
		"path":   r.URL.Path,
		"method": r.Method,
		"see":    "docs/api.md",
	})
}

// handleGoneUnversioned répond aux routes /api/* non versionnées, retirées au
// profit de /api/v1. 410 plutôt que de laisser le FileServer servir
// l'index.html en 200, ce qu'un vieux client parserait comme une réponse
// valide.
func (s *Server) handleGoneUnversioned(w http.ResponseWriter, r *http.Request) {
	// Pas de chemin de remplacement calculé : il serait faux pour les routes
	// déplacées (/api/alarm → /api/v1/commands/alarm, /api/codes →
	// /api/v1/kpd/codes). La table de correspondance est dans docs/api.md.
	writeJSON(w, http.StatusGone, map[string]any{
		"error":   "API non versionnée supprimée, voir /api/v1",
		"path":    r.URL.Path,
		"see":     "docs/api.md",
		"version": "v1",
	})
}

func (s *Server) handleGetMQTT(w http.ResponseWriter, r *http.Request) {
	masked := s.store.Get().MQTT
	if masked.Password != "" {
		masked.Password = maskedSecret
	}
	writeJSON(w, http.StatusOK, masked)
}

func (s *Server) handleGetHomeKit(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, maskHomeKit(s.store.Get().HomeKit))
}

// maskHomeKit masque le setup code avant toute lecture. C'est un secret
// d'appairage au même titre que le mot de passe MQTT : qui le lit peut
// rattacher un contrôleur HomeKit, donc piloter l'alarme. Renvoyer la
// valeur masquée telle quelle en écriture laisse le PIN stocké intact.
func maskHomeKit(hk config.HomeKitConfig) config.HomeKitConfig {
	if hk.Pin != "" {
		hk.Pin = maskedSecret
	}
	return hk
}

// handleGetAdmin n'expose jamais le hash : seulement si l'auth est active.
func (s *Server) handleGetAdmin(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"password_set": s.store.Get().Admin.AuthEnabled(),
	})
}

func (s *Server) handleGetWeb(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"enabled": s.store.Get().WebEnabled()})
}

func (s *Server) handleGetAlarmConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.alarmConfigPayload())
}

// alarmConfigPayload construit la vue publique de la config alarme. Partagée
// entre GET /api/v1/config (agrégat) et GET /api/v1/config/alarm pour que les
// deux ne puissent pas diverger.
func (s *Server) alarmConfigPayload() map[string]any {
	cfg := s.store.Get()
	alarmCommand, alarmState := cfg.AlarmoTopics()
	return map[string]any{
		"mode":                  cfg.AlarmMode(),
		"alarmo_command_topic":  alarmCommand,
		"alarmo_state_topic":    alarmState,
		"siren_sounds":          cfg.SirenSoundsMode(),
		"arming_delay_seconds":  int(cfg.ArmingDelay().Seconds()),
		"pending_delay_seconds": int(cfg.PendingDelay().Seconds()),
		"wail_duration_seconds": int(cfg.WailDuration().Seconds()),
		"restart_required":      s.alarmRestartRequired(),
	}
}

func (s *Server) handleUpdateAlarm(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mode                *string `json:"mode,omitempty"`
		AlarmoCommandTopic  *string `json:"alarmo_command_topic,omitempty"`
		AlarmoStateTopic    *string `json:"alarmo_state_topic,omitempty"`
		SirenSounds         *string `json:"siren_sounds,omitempty"`
		ArmingDelaySeconds  *int    `json:"arming_delay_seconds,omitempty"`
		PendingDelaySeconds *int    `json:"pending_delay_seconds,omitempty"`
		WailDurationSeconds *int    `json:"wail_duration_seconds,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON invalide")
		return
	}
	if body.Mode != nil {
		if *body.Mode != "standalone" && *body.Mode != "alarmo" {
			writeErr(w, http.StatusBadRequest, "mode invalide (standalone ou alarmo)")
			return
		}
	}
	if body.SirenSounds != nil {
		if *body.SirenSounds != "all" && *body.SirenSounds != "alarm_only" && *body.SirenSounds != "none" {
			writeErr(w, http.StatusBadRequest, "siren_sounds invalide (all, alarm_only ou none)")
			return
		}
	}
	// Bornes de la sirène, qui compte les délais sur un octet (secondes)
	// et l'alarme par pas de 2 s.
	if body.ArmingDelaySeconds != nil && (*body.ArmingDelaySeconds < 0 || *body.ArmingDelaySeconds > 255) {
		writeErr(w, http.StatusBadRequest, "arming_delay_seconds doit être entre 0 et 255")
		return
	}
	if body.PendingDelaySeconds != nil && (*body.PendingDelaySeconds < 0 || *body.PendingDelaySeconds > 255) {
		writeErr(w, http.StatusBadRequest, "pending_delay_seconds doit être entre 0 et 255")
		return
	}
	if body.WailDurationSeconds != nil && (*body.WailDurationSeconds < 1 || *body.WailDurationSeconds > 510) {
		writeErr(w, http.StatusBadRequest, "wail_duration_seconds doit être entre 1 et 510")
		return
	}
	mode := s.store.Get().AlarmMode()
	err := s.store.Update(func(cfg *config.Config) {
		if body.Mode != nil {
			cfg.Alarm.Mode = *body.Mode
		}
		if body.AlarmoCommandTopic != nil {
			cfg.Alarm.AlarmoCommandTopic = *body.AlarmoCommandTopic
		}
		if body.AlarmoStateTopic != nil {
			cfg.Alarm.AlarmoStateTopic = *body.AlarmoStateTopic
		}
		if body.SirenSounds != nil {
			cfg.Alarm.SirenSounds = *body.SirenSounds
		}
		if body.ArmingDelaySeconds != nil {
			cfg.Alarm.ArmingDelaySeconds = *body.ArmingDelaySeconds
		}
		if body.PendingDelaySeconds != nil {
			cfg.Alarm.PendingDelaySeconds = *body.PendingDelaySeconds
		}
		if body.WailDurationSeconds != nil {
			cfg.Alarm.WailDurationSeconds = *body.WailDurationSeconds
		}
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "échec sauvegarde: "+err.Error())
		return
	}
	if body.Mode != nil && *body.Mode != mode {
		s.log.Warn("alarm mode changed from the web page", "mode", *body.Mode, "was", mode, "depuis", r.RemoteAddr)
	}
	// Propage les nouveaux délais au moteur en cours d'exécution. Sans ça,
	// l'engine garde les valeurs initiales chargées au boot et ignore les
	// changements de config jusqu'au prochain restart.
	if body.ArmingDelaySeconds != nil || body.PendingDelaySeconds != nil {
		s.alarmMu.RLock()
		p := s.alarmProvider
		s.alarmMu.RUnlock()
		cfg := s.store.Get()
		if p != nil {
			p.SetTimings(cfg.ArmingDelay(), cfg.PendingDelay())
			s.log.Info("alarm timings updated",
				"arming", cfg.ArmingDelay(),
				"pending", cfg.PendingDelay())
		} else {
			s.log.Warn("alarm timings updated in config but engine not attached",
				"arming", cfg.ArmingDelay(),
				"pending", cfg.PendingDelay())
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "restart_required": s.alarmRestartRequired()})
}

func (s *Server) handleUpdateWeb(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled *bool `json:"enabled,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON invalide")
		return
	}
	if body.Enabled == nil {
		writeErr(w, http.StatusBadRequest, "champ 'enabled' requis")
		return
	}
	err := s.store.Update(func(cfg *config.Config) {
		cfg.Web.Enabled = body.Enabled
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "échec sauvegarde: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "restart_required": true})
}

// handleUpdateAdmin définit le mot de passe admin. Désactiver l'auth passe
// par DELETE : une chaîne vide ici est refusée, pour qu'aucun client ne
// puisse ouvrir l'API par accident en envoyant un champ vide (#45).
func (s *Server) handleUpdateAdmin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON invalide")
		return
	}
	// Un mot de passe trop court donnerait une fausse impression de
	// protection sur une UI qui pilote une alarme.
	if len(body.Password) < minAdminPasswordLen {
		writeErr(w, http.StatusBadRequest,
			fmt.Sprintf("mot de passe trop court (%d caractères minimum) — DELETE pour désactiver l'auth", minAdminPasswordLen))
		return
	}

	hash, err := config.HashAdminPassword(body.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "échec hash: "+err.Error())
		return
	}
	s.setAdminPasswordHash(w, r, hash, body.Password)
}

// handleDeleteAdmin désactive l'authentification : l'API devient ouverte.
func (s *Server) handleDeleteAdmin(w http.ResponseWriter, r *http.Request) {
	s.setAdminPasswordHash(w, r, "", "")
}

func (s *Server) setAdminPasswordHash(w http.ResponseWriter, r *http.Request, hash, plain string) {
	err := s.store.Update(func(cfg *config.Config) {
		cfg.Admin.PasswordHash = hash
		// Vide systématiquement le champ legacy : on ne veut surtout pas
		// laisser l'ancien clair traîner.
		cfg.Admin.Password = ""
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "échec sauvegarde: "+err.Error())
		return
	}

	// L'ancien mot de passe ne vaut déjà plus rien (passGate.print) ; le
	// nouveau est reconnu tout de suite.
	authEnabled := hash != ""
	if s.pass.forget(); authEnabled {
		s.pass.remember(config.AdminConfig{PasswordHash: hash}, plain)
	}
	s.log.Warn("admin password updated", "auth_enabled", authEnabled, "depuis", r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "auth_enabled": authEnabled})
}

func (s *Server) handleUpdateMQTT(w http.ResponseWriter, r *http.Request) {
	// TLS is an advanced, file-only setting: the tls_* fields are deliberately
	// absent here so this handler can never touch them. It leaves the
	// file-configured TLS setup untouched (no partial-PUT wipe possible) and
	// keeps certificate paths out of reach of the web API.
	var body struct {
		Broker      string `json:"broker"`
		Username    string `json:"username"`
		Password    string `json:"password"`
		TopicPrefix string `json:"topic_prefix"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON invalide")
		return
	}
	if err := validateBrokerURL(body.Broker); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	// With file-configured TLS, a plaintext broker would make the MQTT
	// publisher fail at next boot: refuse it here, where the user sees it.
	if body.Broker != "" && s.store.Get().MQTT.HasTLS() && !mqtt.IsTLSScheme(body.Broker) {
		writeErr(w, http.StatusBadRequest, "broker invalide : TLS configuré par fichier, schéma TLS requis (ssl://, mqtts://…)")
		return
	}

	// Le mot de passe enregistré n'est jamais présenté à un autre courtier : sans
	// cela, un appareil de la maison le recevait en désignant le sien (X-03).
	before := s.store.Get().MQTT
	if body.Broker != "" && body.Broker != before.Broker && before.Password != "" &&
		(body.Password == "" || body.Password == maskedSecret) {
		s.log.Warn("mqtt broker change refused: the password was not typed again", "broker", brokerHost(body.Broker), "depuis", r.RemoteAddr)
		writeErr(w, http.StatusBadRequest, "adresse du courtier MQTT changée : retapez aussi le mot de passe MQTT (celui qui est enregistré n'est jamais envoyé à une autre adresse)")
		return
	}

	err := s.store.Update(func(cfg *config.Config) {
		if body.Broker != "" {
			cfg.MQTT.Broker = body.Broker
		}
		if body.Username != "" {
			cfg.MQTT.Username = body.Username
		}
		if body.Password != "" && body.Password != maskedSecret {
			cfg.MQTT.Password = body.Password
		}
		if body.TopicPrefix != "" {
			cfg.MQTT.TopicPrefix = body.TopicPrefix
		}
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "échec sauvegarde config: "+err.Error())
		return
	}

	if m := s.store.Get().MQTT; m != before {
		s.log.Warn("mqtt settings changed from the web page", "broker", brokerHost(m.Broker), "depuis", r.RemoteAddr)
	}
	// Broker settings are only read at boot; a reboot is required to apply them,
	// if they differ from the ones in service.
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "reboot_required": s.store.Get().MQTT != s.mqttInService})
}

func (s *Server) handleUpdateHomeKit(w http.ResponseWriter, r *http.Request) {
	var body config.HomeKitConfig
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON invalide")
		return
	}
	if err := validateHomeKitPin(body.Pin); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	err := s.store.Update(func(cfg *config.Config) {
		cfg.HomeKit.Enabled = body.Enabled
		// La valeur masquée renvoyée en lecture ne doit jamais devenir le
		// PIN réel : l'UI relit la config puis la réécrit telle quelle.
		if body.Pin != "" && body.Pin != maskedSecret {
			cfg.HomeKit.Pin = body.Pin
		}
		if body.Name != "" {
			cfg.HomeKit.Name = body.Name
		}
		cfg.HomeKit.Camera = body.Camera
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "échec sauvegarde config: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// --- Validation helpers ---

// maxLabelLen borne le nom d'un capteur, en caractères.
const maxLabelLen = 64

// validLabel dit si un nom de capteur est court et affichable : lettres,
// signes, espaces et emojis, sans caractère de commande ni de mise en page
// (saut de ligne, inversion du sens d'écriture). U+200D assemble les emojis.
func validLabel(s string) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= maxLabelLen &&
		!strings.ContainsFunc(s, func(r rune) bool { return r != '\u200d' && !unicode.IsGraphic(r) })
}

// minAdminPasswordLen est la longueur minimale du mot de passe admin quand
// l'auth est activée. Volontairement bas : l'UI n'est pas exposée à
// Internet, et un seuil trop haut pousserait à désactiver l'auth.
const minAdminPasswordLen = 8

// brokerHost rend l'adresse d'un courtier pour le journal, sans le compte
// qu'elle peut porter (tcp://compte:mot-de-passe@hôte).
func brokerHost(broker string) string { return broker[strings.LastIndex(broker, "@")+1:] }

// validateBrokerURL vérifie qu'un broker MQTT est d'une forme exploitable.
// Vide = champ non modifié (les handlers config ignorent les chaînes vides),
// donc accepté ici. On n'impose pas de schéma (paho accepte tcp://, ssl://,
// ws://, wss:// et host:port nu) mais on rejette ce qui ne pourra jamais
// se connecter : espaces internes, absence d'hôte.
func validateBrokerURL(broker string) error {
	if broker == "" {
		return nil
	}
	if strings.ContainsAny(broker, " \t\r\n") {
		return fmt.Errorf("broker invalide : espaces non autorisés")
	}
	hostPort := broker
	if i := strings.Index(hostPort, "://"); i >= 0 {
		scheme := hostPort[:i]
		switch scheme {
		case "tcp", "ssl", "tls", "mqtt", "mqtts", "ws", "wss":
		default:
			return fmt.Errorf("schéma broker invalide : %q (tcp, ssl, mqtt, ws, wss)", scheme)
		}
		hostPort = hostPort[i+3:]
	}
	if hostPort == "" {
		return fmt.Errorf("broker invalide : hôte manquant")
	}
	// Port explicite → doit être numérique et dans les bornes. SplitHostPort
	// gère IPv6 entre crochets ; une erreur signifie "pas de port", ce qui
	// est valide (paho applique 1883 par défaut).
	if host, port, err := net.SplitHostPort(hostPort); err == nil {
		if host == "" {
			return fmt.Errorf("broker invalide : hôte manquant")
		}
		n, perr := strconv.Atoi(port)
		if perr != nil || n < 1 || n > 65535 {
			return fmt.Errorf("port broker invalide : %q", port)
		}
	}
	return nil
}

// validateHomeKitPin vérifie le setup code HomeKit : exactement 8 chiffres.
// Vide = inchangé (le handler ne réécrit pas un Pin vide) et le défaut
// 00102003 est appliqué plus bas par le publisher. Apple interdit quelques
// codes triviaux — les accepter produirait un accessoire qu'iOS refuse
// d'appairer, donc autant le dire ici.
func validateHomeKitPin(pin string) error {
	// Vide = inchangé ; masqué = l'UI a relu puis réécrit la config sans
	// toucher au PIN. Les deux laissent la valeur stockée intacte.
	if pin == "" || pin == maskedSecret {
		return nil
	}
	if len(pin) != 8 {
		return fmt.Errorf("pin HomeKit invalide : 8 chiffres attendus")
	}
	for _, c := range pin {
		if c < '0' || c > '9' {
			return fmt.Errorf("pin HomeKit invalide : chiffres uniquement")
		}
	}
	switch pin {
	case "00000000", "11111111", "22222222", "33333333", "44444444",
		"55555555", "66666666", "77777777", "88888888", "99999999",
		"12345678", "87654321":
		return fmt.Errorf("pin HomeKit interdit par Apple (code trivial)")
	}
	return nil
}

// --- Alarm & KPD codes ---

func (s *Server) handleGetAlarm(w http.ResponseWriter, r *http.Request) {
	s.alarmMu.RLock()
	provider := s.alarmProvider
	// In alarmo mode, or before the engine starts: s.alarmState is kept in
	// sync by the alarmo/state subscription in main.go.
	snap := AlarmSnapshot{State: s.alarmState}
	s.alarmMu.RUnlock()

	// Le mode en service, pas celui réglé : jusqu'au redémarrage, c'est lui
	// qui commande la maison (Q-04, R3-02).
	if provider != nil && s.alarmInService() != "alarmo" {
		snap = provider.Snapshot()
	}
	snap.RestartRequired = s.alarmRestartRequired()
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleSetAlarm(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON invalide")
		return
	}

	// Validate action.
	switch body.Action {
	case "arm_away", "arm_night", "disarm":
		// ok
	default:
		writeErr(w, http.StatusBadRequest, "action invalide (arm_away, arm_night, disarm)")
		return
	}

	s.alarmMu.RLock()
	provider := s.alarmProvider
	s.alarmMu.RUnlock()

	// Mode d'alarme changé, pas encore en service : un armement n'armerait
	// rien de durable. Un désarmement passe si l'alarme en service peut le
	// recevoir : Alarmo, ou un moteur, qui sonne peut-être.
	disarmed := false
	if s.alarmRestartRequired() {
		alarmo := s.alarmInService() == "alarmo"
		if body.Action != "disarm" || provider == nil && !alarmo {
			s.log.Warn("alarm order ignored: the alarm mode was changed, restart the camera to apply it", "cmd", body.Action, "depuis", r.RemoteAddr)
			writeErr(w, http.StatusConflict, "ordre refusé : le mode d'alarme a été changé et n'est pas encore en service. Redémarrez la caméra (page Configuration, « Redémarrer la caméra »)")
			return
		}
		if !alarmo {
			provider.HandleCommand(body.Action)
			disarmed = true
		}
	}

	s.log.Info("alarm order from the web page", "cmd", body.Action, "depuis", r.RemoteAddr)

	// Route via the unified command dispatcher (same path as MQTT/HomeKit).
	// It knows whether to feed the local engine (standalone) or forward to
	// alarmo/command (alarmo mode).
	var order func(context.Context, string) error
	if cb := s.mqttCB; cb != nil && cb.OnAlarmOrder != nil {
		order = cb.OnAlarmOrder
	} else if cb != nil && cb.OnAlarmCommand != nil {
		order = func(ctx context.Context, cmd string) error { cb.OnAlarmCommand(ctx, cmd); return nil }
	}
	if order != nil {
		if err := order(r.Context(), body.Action); err != nil {
			s.log.Warn("alarm order not transmitted", "cmd", body.Action, "error", err)
			if !disarmed {
				writeErr(w, http.StatusServiceUnavailable, "ordre non transmis, l'alarme n'a pas changé : "+err.Error())
				return
			}
		}
		// Optimistic SSE push so the UI reflects the change immediately. In
		// alarmo mode the real state comes back a few hundred ms later via
		// the alarmo/state subscription, which will correct any mismatch.
		var optimistic string
		switch body.Action {
		case "arm_away":
			optimistic = "armed_away"
		case "arm_night":
			optimistic = "armed_night"
		case "disarm":
			optimistic = "disarmed"
		}
		s.SetAlarmState(optimistic)
		s.PublishEvent("alarm", AlarmSnapshot{State: optimistic})

		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": optimistic})
		return
	}

	if provider != nil {
		provider.HandleCommand(body.Action)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": provider.Snapshot().State})
		return
	}

	// Rien n'est encore lancé pour recevoir l'ordre : ne pas se dire « armée ».
	writeErr(w, http.StatusServiceUnavailable, "ordre non transmis : la caméra démarre, l'alarme n'est pas encore prête. Réessayez dans une minute")
}

// errNoKPD / errMultipleKPD qualifient les deux échecs de résolution du
// clavier. Le second existe parce que l'ancien findKPDSensor prenait
// silencieusement le premier KPD du slice : avec deux claviers appairés,
// l'écriture du code partait vers l'un ou l'autre selon l'ordre de
// persistance, sans que l'utilisateur puisse le savoir.
var (
	errNoKPD       = fmt.Errorf("aucun clavier (KPD) appairé")
	errMultipleKPD = fmt.Errorf("plusieurs claviers appairés, ciblage requis")
)

// requireSingleKPD résout LE clavier de l'installation. L'API assume un
// KPD unique : s'il y en a plusieurs, on refuse explicitement au lieu de
// choisir.
func (s *Server) requireSingleKPD() (*config.SensorEntry, error) {
	cfg := s.store.Get()
	idx := -1
	for i, se := range cfg.Sensors {
		if se.Type != "KPD" {
			continue
		}
		if idx >= 0 {
			return nil, errMultipleKPD
		}
		idx = i
	}
	if idx < 0 {
		return nil, errNoKPD
	}
	return &cfg.Sensors[idx], nil
}

// writeKPDErr traduit une erreur de résolution clavier en réponse HTTP :
// 404 quand il n'y en a aucun, 409 quand le ciblage est ambigu.
func writeKPDErr(w http.ResponseWriter, err error) {
	if err == errMultipleKPD {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeErr(w, http.StatusNotFound, err.Error())
}

// maxKPDCodes borne la liste de codes d'un clavier. Ce n'est pas une
// limite connue du clavier (deux codes vérifiés sur le matériel), mais une
// marge prudente : la liste entière part dans une trame radio à chaque
// réveil du clavier.
const maxKPDCodes = 10

// validateKPDCodes vérifie une liste de codes avant de l'enregistrer :
// 4 chiffres chacun (en désarmant, le clavier ne remonte que 4 chiffres),
// pas de doublon, au plus maxKPDCodes. Elle renvoie la liste aux libellés
// nettoyés de leurs espaces.
func validateKPDCodes(codes []config.KPDCode) ([]config.KPDCode, error) {
	if len(codes) > maxKPDCodes {
		return nil, fmt.Errorf("au plus %d codes par clavier", maxKPDCodes)
	}
	out := make([]config.KPDCode, 0, len(codes))
	for _, c := range codes {
		if len(c.Password) != 4 || strings.Trim(c.Password, "0123456789") != "" {
			return nil, errors.New("le code doit être composé de 4 chiffres")
		}
		if slices.ContainsFunc(out, func(o config.KPDCode) bool { return o.Password == c.Password }) {
			return nil, errors.New("deux codes identiques")
		}
		out = append(out, config.KPDCode{Password: c.Password, Label: strings.TrimSpace(c.Label)})
	}
	return out, nil
}

// handleGetKPDCodes lit les codes du clavier, en clair : l'UI les affiche
// pour que l'utilisateur les retrouve. 404 si aucun clavier n'est appairé,
// liste vide pour un clavier sans code.
func (s *Server) handleGetKPDCodes(w http.ResponseWriter, r *http.Request) {
	kpd, err := s.requireSingleKPD()
	if err != nil {
		writeKPDErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sensor_id": kpd.ID,
		"codes":     append([]config.KPDCode{}, kpd.KPDCodes...),
	})
}

// handlePutKPDCodes remplace la liste entière : un client la relit, la
// modifie et la renvoie. Une liste vide est acceptée ; le clavier n'est
// alors plus servi, car sans code son bouton OFF suffirait à désarmer.
func (s *Server) handlePutKPDCodes(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Codes []config.KPDCode `json:"codes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON invalide")
		return
	}
	codes, err := validateKPDCodes(body.Codes)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	kpd, err := s.requireSingleKPD()
	if err != nil {
		writeKPDErr(w, err)
		return
	}
	if err := s.store.Update(func(cfg *config.Config) {
		if i := slices.IndexFunc(cfg.Sensors, func(se config.SensorEntry) bool { return se.ID == kpd.ID }); i >= 0 {
			cfg.Sensors[i].KPDCodes = codes
		}
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "échec sauvegarde: "+err.Error())
		return
	}

	// Radio backend: the codes go out at the keypad's next wake.
	if rc, ok := s.cam.(*camera.RadioClient); ok {
		rc.Reload()
	}

	s.log.Info("KPD codes updated", "count", len(codes), "depuis", r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleShutter(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Open bool `json:"open"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON invalide")
		return
	}
	if err := s.cam.SetShutter(r.Context(), body.Open); err != nil {
		writeErr(w, http.StatusInternalServerError, "échec shutter: "+err.Error())
		return
	}
	s.log.Info("shutter set", "open", body.Open)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "open": body.Open})
}

// videoRefused : hors de la maison, la vidéo ne se donne pas, même avec le bon
// mot de passe (D-027) ; c'est la règle du flux RTSP, et le même réglage
// (rtsp.allow_remote) les ouvre tous les deux. Le refus est écrit dans w.
func (s *Server) videoRefused(w http.ResponseWriter, r *http.Request) bool {
	if s.store.Get().RTSP.AllowRemote {
		return false
	}
	from, home := s.home.Remote(r.RemoteAddr)
	if home {
		return false
	}
	s.log.Debug("video refused outside the home", "from", from)
	writeErr(w, http.StatusForbidden, "la vidéo n'est donnée qu'à la maison, même avec le mot de passe : passez par un VPN (adresse vue : "+from.String()+")")
	return true
}

func (s *Server) handleStartStream(w http.ResponseWriter, r *http.Request) {
	// Avant tout : ne pas ouvrir le cache pour qui ne verra rien.
	if s.videoRefused(w, r) {
		return
	}
	// Open shutter first
	if err := s.cam.SetShutter(r.Context(), true); err != nil {
		s.log.Warn("shutter open failed (continuing)", "error", err)
	}

	// Wake hlcamd now (cooldown + log in the resumer): the viewer asked.
	if s.hlcamd != nil {
		if err := s.hlcamd.ForceResume(r.Context()); err != nil {
			// Skipped (cooldown/inflight) n'est pas une erreur fatale —
			// hlcamd a probablement déjà été réveillé il y a <Xs.
			s.log.Debug("resume skipped on stream start", "error", err)
		}
	}
	s.log.Info("video stream started")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":  true,
		"hls": "/stream/HLS_TEST.m3u8",
		"720": "/stream/720p/HLS_TEST.m3u8",
	})
}

// handleHLSStream serves the camera as HLS (internal/hlsserver).
func (s *Server) handleHLSStream(w http.ResponseWriter, r *http.Request) {
	if s.videoRefused(w, r) {
		return
	}
	if s.hls == nil {
		writeErr(w, http.StatusNotFound, "flux vidéo non configuré")
		return
	}
	s.hls.ServeHTTP(w, r)
}

func (s *Server) handleSirenTest(w http.ResponseWriter, r *http.Request) {
	// Find the first SRN sensor
	sensors, err := s.listSensors(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "échec liste capteurs: "+err.Error())
		return
	}
	var srnID int
	for _, sensor := range sensors {
		if sensor.Type == "SRN" {
			srnID = sensor.ID
			break
		}
	}
	if srnID == 0 {
		writeErr(w, http.StatusNotFound, "aucune sirène appairée")
		return
	}

	if err := s.cam.TriggerSiren(r.Context(), srnID); err != nil {
		writeErr(w, http.StatusInternalServerError, "échec test sirène: "+err.Error())
		return
	}

	s.log.Info("siren test triggered", "id", srnID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleSirenAlarmTest déclenche le wail d'alarme intrusion sur la
// première sirène appairée, pour la durée WailDuration de la config.
func (s *Server) handleSirenAlarmTest(w http.ResponseWriter, r *http.Request) {
	sensors, err := s.listSensors(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "échec liste capteurs: "+err.Error())
		return
	}
	var srnID int
	for _, sensor := range sensors {
		if sensor.Type == "SRN" {
			srnID = sensor.ID
			break
		}
	}
	if srnID == 0 {
		writeErr(w, http.StatusNotFound, "aucune sirène appairée")
		return
	}

	wailDur := s.store.Get().WailDuration()
	ctx, cancel := context.WithTimeout(r.Context(), wailDur+5*time.Second)
	defer cancel()

	s.log.Warn("siren alarm test triggered", "id", srnID, "wail_seconds", int(wailDur.Seconds()))
	if err := s.cam.TriggerSirenAlarm(ctx, srnID, wailDur); err != nil {
		writeErr(w, http.StatusInternalServerError, "échec alarm test: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": srnID})
}

func (s *Server) handleDebugPKT(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Hex string `json:"hex"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON invalide")
		return
	}
	data, err := hex.DecodeString(body.Hex)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "hex invalide: "+err.Error())
		return
	}
	if err := s.cam.SendPKT(r.Context(), data); err != nil {
		writeErr(w, http.StatusInternalServerError, "send PKT failed: "+err.Error())
		return
	}
	s.log.Info("debug PKT sent", "hex", body.Hex, "len", len(data))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "len": len(data)})
}

// handleDebugSirenSeq envoie un payload hex arbitraire à une SRN, avec
// option handshake 55 0b préalable et stop 55 05 00 84 final. Sert à
// tester de nouveaux opcodes SRN sans rebuild.
//
//	POST /api/debug/siren/sequence
//	{
//	  "addr": 6,                   // adresse radio de la SRN (requis)
//	  "payload": "5505010a28",     // payload applicatif hex, à partir du 55
//	  "handshake": true,           // envoyer 55 0b avant (défaut true)
//	  "stop": true,                // envoyer 55 05 00 84 après (défaut true)
//	  "hold_ms": 3400              // attente entre payload et stop (défaut 3400)
//	}
func (s *Server) handleDebugSirenSeq(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Addr      int    `json:"addr"`
		Payload   string `json:"payload"`
		Handshake *bool  `json:"handshake"`
		Stop      *bool  `json:"stop"`
		HoldMs    int    `json:"hold_ms"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON invalide")
		return
	}
	if body.Addr <= 0 {
		writeErr(w, http.StatusBadRequest, "addr requis (adresse radio de la sirène)")
		return
	}
	if body.Payload == "" {
		writeErr(w, http.StatusBadRequest, "payload hex requis")
		return
	}
	payload, err := hex.DecodeString(body.Payload)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "payload hex invalide: "+err.Error())
		return
	}
	withHandshake := true
	if body.Handshake != nil {
		withHandshake = *body.Handshake
	}
	withStop := true
	if body.Stop != nil {
		withStop = *body.Stop
	}
	holdMs := body.HoldMs
	if holdMs == 0 {
		holdMs = 3400
	}

	rc, ok := s.cam.(*camera.RadioClient)
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, "passerelle radio indisponible")
		return
	}

	// Timeout : handshake (300ms) + hold + stop, marge généreuse.
	timeout := time.Duration(holdMs+2000) * time.Millisecond
	if timeout < 10*time.Second {
		timeout = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	if err := rc.SendSirenDebug(ctx, uint32(body.Addr), payload, withHandshake, withStop, time.Duration(holdMs)*time.Millisecond); err != nil {
		writeErr(w, http.StatusInternalServerError, "séquence sirène: "+err.Error())
		return
	}

	s.log.Info("siren debug sequence done",
		"addr", body.Addr, "payload", body.Payload,
		"handshake", withHandshake, "stop", withStop, "hold_ms", holdMs)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleReboot(w http.ResponseWriter, r *http.Request) {
	s.log.Info("reboot requested via web UI", "depuis", r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})

	// Reboot after response is sent
	go func() {
		time.Sleep(500 * time.Millisecond)
		s.log.Info("rebooting camera...")
		cmd := exec.Command("reboot")
		_ = cmd.Run()
	}()
}

// --- JSON helpers ---

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
