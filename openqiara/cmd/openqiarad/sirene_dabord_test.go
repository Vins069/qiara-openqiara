package main

import (
	"context"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/caligone/openqiara/internal/alarm"
	"github.com/caligone/openqiara/internal/camera"
	"github.com/caligone/openqiara/internal/publisher"
)

// camEssai ne sert que ses événements.
type camEssai struct {
	camera.Client
	ev chan camera.SensorEvent
}

func (c camEssai) Events() <-chan camera.SensorEvent { return c.ev }

// pubBloquee : un Home Assistant qui ne répond pas. Chaque publication attend la fin de l'essai.
type pubBloquee struct {
	publisher.Publisher
	fin chan struct{}
}

func (p pubBloquee) PublishSensorState(context.Context, camera.Sensor) error { <-p.fin; return nil }

type sireneEssai chan string

func (s sireneEssai) Present() bool  { return true }
func (s sireneEssai) Arm(bool, bool) {}
func (s sireneEssai) Disarm()        {}
func (s sireneEssai) EntryDelay()    {}
func (s sireneEssai) Alert()         { s <- "alerte" }

// G-01 : l'événement d'un détecteur, comme le rapport de la sirène, va au moteur d'alarme avant d'être publié.
func TestForwardEventsAlarmeAvantPublication(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	sirene, fin, rapport := make(sireneEssai, 4), make(chan struct{}), make(chan string, 1)
	moteur := alarm.New(filepath.Join(t.TempDir(), "alarm.json"), sirene, func(int) alarm.SensorConfig { return alarm.SensorConfig{Instant: true} }, nil, log)
	defer moteur.Close()
	moteur.HandleCommand("arm_away", alarm.SourceRemote)
	for _, c := range []struct {
		nom string
		evt camera.SensorEvent
		vu  <-chan string
	}{
		{"détecteur", camera.SensorEvent{SensorID: 2, Sensor: camera.Sensor{ID: 2, Type: "PIR", Motion: new(true)}}, sirene},
		{"rapport de la sirène", camera.SensorEvent{SensorID: 3, SirenReport: true, Sensor: camera.Sensor{ID: 3, Type: "SRN", SirenState: "off"}}, rapport},
	} {
		cam := camEssai{ev: make(chan camera.SensorEvent, 1)}
		fini := make(chan struct{})
		go func() {
			defer close(fini)
			forwardEvents(context.Background(), cam, []publisher.Publisher{pubBloquee{fin: fin}}, nil, moteur, nil, func(s string) { rapport <- s }, log)
		}()
		cam.ev <- c.evt
		select {
		case <-c.vu:
		case <-time.After(2 * time.Second):
			t.Errorf("%s : l'alarme attend la publication", c.nom)
		}
		close(cam.ev)
		defer func() { <-fini }()
	}
	close(fin)
}
