package mqtt

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"slices"
	"syscall"
	"time"
)

// What Home Assistant has not been told yet, the sensors' changes and last
// states (missed.go) and the last order lost (alarm.go), is also kept in a small file: after 15
// minutes without a network the guard restarts the camera, and the reports of
// a long outage would go with the memory. The file is there only while
// something is waiting. Written by a task of its own: OrderLost is called by
// the alarm's loop, and a failing card can block for seconds. The memory
// remains the reference: whatever happens to the file, what is in memory is
// reported.

const (
	missedFileEvery = 10 * time.Second // between two writes: a busy room must not wear the card
	missedFileRetry = 30 * time.Second // after a failure, and to see that the clock has been set
	missedFileMax   = 64 << 10         // bytes; a few hundred are used
	missedFileStop  = 2 * time.Second  // for the last write, when stopping
)

// missedFile is the task's; nil when nothing is kept (KeepMissed not called).
type missedFile struct {
	path    string
	changed chan struct{}      // something to write, or to erase
	flush   chan chan struct{} // write now, and close the channel given
}

// missedSaved is the file. The time elapsed is lost with the process: a time
// is the clock's, or is absent if the clock was not set.
type missedSaved struct {
	Changes []changeSaved `json:"changes,omitempty"`
	Dropped int           `json:"dropped,omitempty"`
	Order   *orderSaved   `json:"order,omitempty"`
	States  []stateSaved  `json:"states,omitempty"`
}

// stateSaved is the last state of a door (open) or motion sensor (motion),
// and when the sensor was last heard.
type stateSaved struct {
	SensorID int    `json:"id"`
	On       bool   `json:"on"`
	Motion   bool   `json:"motion,omitempty"`
	At       string `json:"at,omitempty"`
}

type changeSaved struct {
	SensorID int    `json:"id"`
	Sensor   string `json:"sensor"`
	Change   string `json:"change"`
	At       string `json:"at,omitempty"`
}

type orderSaved struct {
	Order  string `json:"order"`
	Reason string `json:"reason"`
	Count  int    `json:"count"`
	At     string `json:"at,omitempty"`
}

// missedState tells one content of the file from another. clock: a time not
// known when the file was written may be known once the clock is set.
type missedState struct {
	changes int // the version of the list, 0 when reported
	states  int // the version of the last states, 0 when the broker has them
	order   *lostOrder
	clock   bool
}

// clockSet: the camera has no battery-backed clock, it starts in 1970 until
// the network gives the time (same test as clock_ok, internal/sonde).
func clockSet(t time.Time) bool { return t.Year() >= 2020 }

// dated says when something happened, seen from now: the time, "" if it is
// not known, and the seconds elapsed, nil if they are not. at is zero, or
// without its monotonic reading, when it comes from the file.
func dated(at, now time.Time) (string, *int) {
	if at.IsZero() {
		return "", nil
	}
	ago := now.Sub(at)
	s := int(ago.Seconds())
	switch {
	case clockSet(now): // counted back: the clock may have been set since
		return now.Add(-ago).UTC().Format(time.RFC3339), &s
	case clockSet(at): // read from the file, and not set yet since the restart
		return at.UTC().Format(time.RFC3339), nil
	}
	return "", &s
}

// KeepMissed keeps in a file what Home Assistant has not been told, and takes
// back what the previous run left there. Call it before Connect.
func (p *HAPublisher) KeepMissed(ctx context.Context, path string) {
	k := &missedFile{path: path, changed: make(chan struct{}, 1), flush: make(chan chan struct{})}
	saved, err := readMissed(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		p.log.Warn("reports left by the previous run not read", "file", path, "error", err)
		k.changed <- struct{}{} // nothing to say: erased
	}
	p.takeBack(saved)
	written, _ := p.toKeep(time.Now())
	p.missedFile = k
	go p.runMissedFile(ctx, k, written, err != nil && !errors.Is(err, os.ErrNotExist))
}

func (p *HAPublisher) takeBack(s missedSaved) {
	date := func(at string) time.Time {
		t, _ := time.Parse(time.RFC3339, at) // zero if absent
		return t
	}
	if len(s.Changes)+len(s.States) > 0 {
		p.missedMu.Lock()
		for _, c := range s.Changes {
			p.missed.add(missedChange{c.SensorID, c.Sensor, c.Change, date(c.At)})
			// A door closed after the restart did change. A motion is always news.
			if c.Change == "ouverture" || c.Change == "fermeture" {
				// For the next change only: what may be published is in States.
				p.missed.setLast(c.SensorID, lastValue{on: c.Change == "ouverture", lost: true})
			}
		}
		p.missed.dropped += s.Dropped
		p.missed.unsaid = map[int]bool{}
		for _, v := range s.States {
			p.missed.setLast(v.SensorID, lastValue{on: v.On, motion: v.Motion, at: date(v.At)})
			p.missed.unsaid[v.SensorID] = true
		}
		p.missedMu.Unlock()
	}
	if o := s.Order; o != nil {
		p.lostMu.Lock()
		p.lost = &lostOrder{order: o.Order, reason: o.Reason, at: date(o.At), count: max(1, o.Count)}
		p.lostMu.Unlock()
	}
	if len(s.Changes)+len(s.States) > 0 || s.Order != nil {
		p.log.Info("reports of the previous run taken back", "changes", len(s.Changes), "states", len(s.States), "order", s.Order != nil)
	}
}

// toKeep is what the file has to say now.
func (p *HAPublisher) toKeep(now time.Time) (missedState, missedSaved) {
	var st missedState
	var s missedSaved
	down := !p.LinkUp()
	p.missedMu.Lock()
	// The link down, all the states: the broker may come back without its own.
	if m := &p.missed; down || len(m.unsaid) > 0 {
		for _, id := range slices.Sorted(maps.Keys(m.last)) {
			if v := m.last[id]; v.keep() {
				at, _ := dated(v.at, now)
				s.States = append(s.States, stateSaved{id, v.on, v.motion, at})
				st.states = m.lastVer
			}
		}
	}
	if m := &p.missed; m.version != m.reported {
		st.changes, s.Dropped = m.version, m.dropped
		for _, c := range m.list {
			at, _ := dated(c.at, now)
			s.Changes = append(s.Changes, changeSaved{c.sensorID, c.name, c.change, at})
		}
	}
	p.missedMu.Unlock()
	p.lostMu.Lock()
	if o := p.lost; o != nil {
		at, _ := dated(o.at, now)
		st.order, s.Order = o, &orderSaved{o.order, o.reason, o.count, at}
	}
	p.lostMu.Unlock()
	st.clock = st != missedState{} && clockSet(now)
	return st, s
}

// runMissedFile keeps the file in step. written: what it says. stale: a file
// to replace or erase is there, whatever it says.
func (p *HAPublisher) runMissedFile(ctx context.Context, k *missedFile, written missedState, stale bool) {
	var last time.Time
	next := time.NewTimer(missedFileRetry)
	defer next.Stop()
	said := false
	for {
		var done chan struct{}
		select {
		case <-ctx.Done():
			return
		case <-k.changed:
			if wait := missedFileEvery - time.Since(last); !last.IsZero() && wait > 0 {
				next.Reset(wait)
				continue
			}
		case <-next.C:
		case done = <-k.flush:
		}
		now := time.Now()
		p.ageLast(now)
		if st, s := p.toKeep(now); stale || st != written {
			var err error
			if st == (missedState{}) {
				if err = os.Remove(k.path); errors.Is(err, os.ErrNotExist) {
					err = nil
				}
			} else {
				err = writeMissed(k.path, s)
			}
			if stale = err != nil; !stale {
				written, said = st, false
			} else if !said {
				said = true
				p.log.Warn("reports for Home Assistant not kept, a restart would lose them", "file", k.path, "error", err)
			}
			last = time.Now()
		}
		next.Reset(missedFileRetry)
		if done != nil {
			close(done)
		}
	}
}

// keepMissedSoon wakes the task up. Never waits.
func (p *HAPublisher) keepMissedSoon() {
	if p.missedFile == nil {
		return
	}
	select {
	case p.missedFile.changed <- struct{}{}:
	default: // told already
	}
}

// keepMissedNow writes what waits before the program stops, missedFileStop at
// most: a card that blocks must not hold the restart back.
func (p *HAPublisher) keepMissedNow() {
	if p.missedFile == nil {
		return
	}
	done, late := make(chan struct{}), time.After(missedFileStop)
	select {
	case p.missedFile.flush <- done:
	case <-late:
		return
	}
	select {
	case <-done:
	case <-late:
	}
}

// writeMissed writes the file whole or not at all, as the alarm's state.
func writeMissed(path string, s missedSaved) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// readMissed never blocks on what is not a file, nor reads a huge one.
func readMissed(path string) (missedSaved, error) {
	var s missedSaved
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return s, err
	}
	defer func() { _ = f.Close() }()
	if fi, err := f.Stat(); err != nil {
		return s, err
	} else if !fi.Mode().IsRegular() || fi.Size() > missedFileMax {
		return s, errors.New("not a file of ours")
	}
	b, err := io.ReadAll(io.LimitReader(f, missedFileMax))
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return missedSaved{}, err // nothing rather than half of it
	}
	return s, nil
}
