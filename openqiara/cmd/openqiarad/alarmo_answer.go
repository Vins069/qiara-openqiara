package main

import (
	"sync/atomic"
	"time"
)

// alarmoAnswer is how long Alarmo has to react to an order. It answers
// within a second when it is there.
var alarmoAnswer = 10 * time.Second

// alarmoWatch tells an order for Alarmo that changed nothing. The broker
// taking it does not mean that anybody heard it: after a restart of the
// whole Home Assistant machine the broker is back a minute or two before
// Alarmo, and Alarmo can be missing altogether.
type alarmoWatch struct {
	changes atomic.Int64 // Alarmo's changes of state seen
}

// expects tells whether an order has to change Alarmo's state: not when it
// is there already, or on its way (the exit delay).
func expects(order, state string) bool {
	switch order {
	case "DISARM":
		return state != "disarmed"
	case "ARM_AWAY":
		return state != "armed_away" && state != "arming"
	case "ARM_NIGHT":
		return state != "armed_night" && state != "arming"
	}
	return false
}

// sending is called before an order goes out, with Alarmo's state as last
// known. The function it returns waits for the answer, once the order is
// out, and calls lost if none came.
func (w *alarmoWatch) sending(order, state string) func(lost func()) {
	if !expects(order, state) {
		return func(func()) {}
	}
	before := w.changes.Load()
	return func(lost func()) {
		time.AfterFunc(alarmoAnswer, func() {
			if w.changes.Load() == before {
				lost()
			}
		})
	}
}
