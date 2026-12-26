package mqtt

import (
	"context"
	"encoding/json"
	"time"

	"github.com/caligone/openqiara/internal/camera"
)

// What the sensors saw while Home Assistant could not be reached. Only the
// last state of a sensor is published when the connection is back: a door
// opened and closed two hours ago must not set Alarmo off now. The changes
// themselves are reported here, dated, for a person to read, and so are the
// notices (tamper, emergency key), which are never replayed either.

// missedPerSensor bounds what is kept, per sensor, so that a motion sensor in
// a busy room does not push out the one opening of a door. The notices of a
// sensor are counted apart from its states.
const missedPerSensor = 5

// missedNew: a change this long after a report starts a new list. Sooner, it
// is the end of the same outage.
const missedNew = time.Minute

type missedChange struct {
	sensorID     int
	name, change string
	at           time.Time // see dated
}

// lastValue is the last value of a door (open) or motion sensor (motion).
type lastValue struct {
	on, motion bool
	lost       bool      // no longer reachable, or not heard for too long
	at         time.Time // when the sensor was last heard; zero if not known, see dated
}

// lastHeardEvery bounds the writes of the file for a sensor heard again
// without a change.
const lastHeardEvery = time.Hour

type missedChanges struct {
	last     map[int]lastValue
	lastVer  int          // bumped by each change of last
	unsaid   map[int]bool // the sensors whose last value is not on the broker
	list     []missedChange
	dropped  int // older changes left out
	version  int // bumped by each change
	reported int // the version Home Assistant has
	when     time.Time
}

// SetHAStopped: Home Assistant said it stops (homeassistant/status) while the
// broker stays up. An order for Alarmo or the state of a sensor still goes
// out, in case that is out of date, but nobody is likely to hear it: reported
// as well.
func (p *HAPublisher) SetHAStopped(v bool) { p.haStopped.Store(v) }

// HAStopped is what SetHAStopped was last told.
func (p *HAPublisher) HAStopped() bool { return p.haStopped.Load() }

func missedTopic(prefix string) string { return prefix + "/sensor/missed" }

// PublishSensorEvent publishes what a sensor said at at. superseded: it has
// said something else since. Too old by then, it is not published, so that
// Home Assistant never takes the past for the present; a change that could
// not be told in time is reported.
func (p *HAPublisher) PublishSensorEvent(ctx context.Context, sensor camera.Sensor, at time.Time, superseded bool) error {
	heard := at
	if t, ok := lastSeen(sensor); ok && t.Before(at) {
		heard = t // said again on a new connection
	}
	if !sensor.StateKnown() {
		sensor, heard = p.withLast(sensor)
	}
	change := p.sensorChange(sensor, heard)
	late := time.Since(at) > publishTimeout
	var err error
	if !late || !superseded {
		err = p.PublishState(ctx, sensor)
	}
	p.stateSaid(sensor, err == nil && (!late || !superseded))
	if change != "" && (late || err != nil || p.HAStopped()) {
		p.addMissed(missedChange{sensor.ID, sensorDisplayName(sensor), change, at})
	}
	p.reportMissed()
	return err
}

// reportMissed sends the report if there is something new, or keeps it.
func (p *HAPublisher) reportMissed() {
	if p.LinkUp() {
		p.publishMissed()
	} else {
		p.keepMissedSoon()
	}
}

// sensorChange names the change of a door or motion sensor last heard at
// heard, "" for none.
func (p *HAPublisher) sensorChange(s camera.Sensor, heard time.Time) string {
	value, on, off := s.Open, "ouverture", "fermeture"
	if s.Type == "PIR" {
		value, on, off = s.Motion, "mouvement", "" // its end says nothing
	} else if s.Type != "DWS" {
		return ""
	}
	if value == nil {
		return ""
	}
	p.missedMu.Lock()
	defer p.missedMu.Unlock()
	before := p.missed.last[s.ID].on
	p.missed.setLast(s.ID, lastValue{*value, s.Type == "PIR", !s.Reachable, heard})
	switch {
	case before == *value:
		return ""
	case *value:
		return on
	}
	return off
}

func (m *missedChanges) setLast(id int, v lastValue) {
	if m.last == nil {
		m.last = map[int]lastValue{}
	}
	m.last[id] = v
	m.lastVer++
}

// stateSaid notes whether the broker has the last value of a sensor.
func (p *HAPublisher) stateSaid(s camera.Sensor, said bool) {
	p.missedMu.Lock()
	defer p.missedMu.Unlock()
	if _, ok := p.missed.last[s.ID]; !ok {
		return
	}
	if !said {
		if p.missed.unsaid == nil {
			p.missed.unsaid = map[int]bool{}
		}
		p.missed.unsaid[s.ID] = true
	} else if p.missed.unsaid[s.ID] {
		if delete(p.missed.unsaid, s.ID); len(p.missed.unsaid) == 0 {
			p.keepMissedSoon() // nothing left to keep
		}
	}
}

// withLast gives a door or motion sensor not heard since the start the last
// value the previous run kept (missed_file.go), if any (D-036). A door closed
// while the camera restarted is then said open until its next report. A past
// motion is never said again (D-020), nor a state too old. The time is when
// the sensor was last heard, zero if not known.
func (p *HAPublisher) withLast(s camera.Sensor) (camera.Sensor, time.Time) {
	p.missedMu.Lock()
	defer p.missedMu.Unlock()
	v, ok := p.missed.last[s.ID]
	if !ok || !v.keep() || v.tooOld(time.Now()) || v.motion != (s.Type == "PIR") {
		return s, time.Time{}
	}
	if v.motion {
		s.Motion = &v.on
	} else {
		s.Open = &v.on
	}
	return s, v.at
}

// tooOld: the sensor has not been heard for so long that it would be shown
// unreachable, had the camera been running. The file can stay on the card for
// weeks: a camera unplugged, or put back to a version that ignores it. Not
// known if the clock is not set, now or then: the state is then kept.
func (v lastValue) tooOld(now time.Time) bool {
	_, ago := dated(v.at, now)
	return ago != nil && *ago > int(camera.SensorSilence.Seconds())
}

// lastSeen is when a sensor was last heard by this run, if the clock was set.
func lastSeen(s camera.Sensor) (time.Time, bool) {
	t := time.Unix(s.LastSeen, 0)
	return t, clockSet(t)
}

// SetSensors gives the sensors' live state: a door left open says nothing
// for days but its heartbeats, which prove that its state still holds. Call
// it before KeepMissed.
func (p *HAPublisher) SetSensors(live func() []camera.Sensor) { p.liveSensors = live }

// ageLast drops the last states too old, then notes the sensors heard since.
// In that order: a sensor heard again after weeks may have changed meanwhile.
func (p *HAPublisher) ageLast(now time.Time) {
	var live []camera.Sensor
	if p.liveSensors != nil {
		live = p.liveSensors()
	}
	p.missedMu.Lock()
	defer p.missedMu.Unlock()
	for id, v := range p.missed.last {
		if v.keep() && v.tooOld(now) {
			v.lost = true
			p.missed.setLast(id, v)
			delete(p.missed.unsaid, id)
			p.log.Info("last state of a sensor too old, forgotten", "id", id, "heard", v.at.UTC().Format(time.RFC3339))
		}
	}
	for _, s := range live {
		v, ok := p.missed.last[s.ID]
		if t, set := lastSeen(s); ok && set && v.keep() && t.Sub(v.at) >= lastHeardEvery {
			v.at = t
			p.missed.setLast(s.ID, v)
		}
	}
}

// keep: worth saying after a restart. Not a motion, which is over, nor what a
// sensor lost since last said.
func (v lastValue) keep() bool { return !v.lost && !(v.motion && v.on) }

// HasLast tells whether PublishSensorEvent has a state for s, from s itself or
// from the previous run.
func (p *HAPublisher) HasLast(s camera.Sensor) bool {
	if !s.StateKnown() {
		s, _ = p.withLast(s)
	}
	return s.StateKnown()
}

// forgetLast drops the last values of the sensors gone.
func (p *HAPublisher) forgetLast(gone func(id int, v lastValue) bool) {
	p.missedMu.Lock()
	defer p.missedMu.Unlock()
	for id, v := range p.missed.last {
		if gone(id, v) {
			delete(p.missed.last, id)
			delete(p.missed.unsaid, id)
			p.missed.lastVer++
		}
	}
	p.keepMissedSoon()
}

// isState tells a door or motion state from a notice.
func isState(change string) bool {
	return change == "ouverture" || change == "fermeture" || change == "mouvement"
}

func (p *HAPublisher) addMissed(c missedChange) {
	p.missedMu.Lock()
	defer p.missedMu.Unlock()
	p.missed.add(c)
}

func (m *missedChanges) add(c missedChange) {
	if m.version == m.reported && time.Since(m.when) > missedNew {
		m.list, m.dropped = nil, 0
	}
	m.version++
	m.list = append(m.list, c)
	n, oldest := 0, 0
	for i := len(m.list) - 1; i >= 0; i-- {
		if m.list[i].sensorID == c.sensorID && isState(m.list[i].change) == isState(c.change) {
			n, oldest = n+1, i
		}
	}
	if n > missedPerSensor {
		m.list = append(m.list[:oldest:oldest], m.list[oldest+1:]...)
		m.dropped++
	}
}

// publishMissed reports the changes not reported yet. Retained: Home
// Assistant may be back after us.
func (p *HAPublisher) publishMissed() {
	p.missedSend.Lock() // one report at a time: the last one is the complete one
	defer p.missedSend.Unlock()
	p.missedMu.Lock()
	m := p.missed
	payload := m.report(time.Now())
	p.missedMu.Unlock()
	if m.version == m.reported {
		return
	}
	defer p.keepMissedSoon()
	if err := p.publishOnce(missedTopic(p.prefix), payload, retained); err != nil {
		p.log.Warn("missed changes not reported yet", "error", err)
		return
	}
	p.missedMu.Lock()
	p.missed.reported, p.missed.when = m.version, time.Now()
	p.missedMu.Unlock()
}

// report is the message. The camera has no battery-backed clock: it starts in
// 1970 until the network gives the time. A change is therefore dated by the
// time elapsed since, which the setting of the clock does not touch, counted
// back from the present time. If that one is not known either, "at" is left
// out and "ago_s", the seconds before the report, is all there is; neither,
// if the camera has restarted since without ever knowing the time.
func (m missedChanges) report(now time.Time) []byte {
	type entry struct {
		Sensor string `json:"sensor"`
		Change string `json:"change"`
		At     string `json:"at,omitempty"`
		Ago    *int   `json:"ago_s,omitempty"`
	}
	changes := []entry{}
	for _, c := range m.list {
		at, ago := dated(c.at, now)
		changes = append(changes, entry{c.name, c.change, at, ago})
	}
	b, _ := json.Marshal(map[string]any{"changes": changes, "dropped": m.dropped})
	return b
}

// missedText is the entity's state, in Home Assistant's own time zone, which
// the camera does not know. 255 characters at most: the attributes have
// everything.
const missedText = `{% set l = namespace(t=[]) %}{% for c in value_json.changes %}` +
	`{% set h = (c.at | as_datetime | as_local).strftime('le %d/%m à %H h %M') if c.at is defined else 'il y a ' ~ (c.ago_s / 60) | round | int ~ ' min au retour, horloge non réglée' if c.ago_s is defined else 'avant un redémarrage de la caméra, heure inconnue' %}` +
	`{% set l.t = l.t + [c.sensor ~ ' : ' ~ c.change ~ ' ' ~ h] %}{% endfor %}` +
	`{{ (l.t | join(' ; '))[:250] }}`

func (p *HAPublisher) publishMissedDiscovery(ctx context.Context) {
	payload, _ := json.Marshal(discoveryPayload{
		Name:                "Changements pendant la coupure",
		UniqueID:            "openqiara_missed_changes",
		StateTopic:          missedTopic(p.prefix),
		ValueTemplate:       missedText,
		JSONAttributesTopic: missedTopic(p.prefix),
		EntityCategory:      "diagnostic",
		Icon:                "mdi:door-open",
		Device:              cameraDevice(),
		DefaultEntityID:     "sensor.openqiara_camera_changements_pendant_la_coupure",
	})
	if err := p.publish(ctx, "homeassistant/sensor/openqiara_missed_changes/config", payload, retained); err != nil {
		p.log.Warn("missed changes discovery failed", "error", err)
	}
}
