package alarm

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// G-21 : une écriture ratée est signalée une fois, refaite, et sa réussite signalée ; c'est le dernier état qui
// est écrit, pas celui de l'échec.
func TestEcritureRateeSignaleeEtRefaite(t *testing.T) {
	ancien := saveRetry
	saveRetry = 30 * time.Millisecond
	dir := filepath.Join(t.TempDir(), "absent")
	e := New(filepath.Join(dir, "alarm.json"), &fakeSiren{}, nil, nil, nil)
	t.Cleanup(func() { e.Close(); saveRetry = ancien })
	vu := make(chan bool, 10)
	e.SetOnSave(func(err error) { vu <- err == nil })
	e.HandleCommand("arm_away", SourceRemote)
	time.Sleep(100 * time.Millisecond) // plusieurs essais ratés
	e.HandleCommand("disarm", SourceLocal)
	if len(vu) != 1 || <-vu {
		t.Fatal("l'échec doit être signalé une fois, au premier")
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	select {
	case ok := <-vu:
		if !ok {
			t.Fatal("échec signalé deux fois")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("écriture jamais refaite")
	}
	e2 := New(filepath.Join(dir, "alarm.json"), &fakeSiren{}, nil, nil, nil)
	t.Cleanup(e2.Close)
	if err := e2.Load(); err != nil || e2.Snapshot().State != StateDisarmed {
		t.Errorf("relu : %v, %s", err, e2.Snapshot().State)
	}
}

// R1-04 : la reprise d'une écriture ratée se bloque (carte mourante ; ici un tube sans lecteur). Ni la sirène ni
// le clavier ne l'attendent, et c'est le dernier état qui finit sur la carte.
func TestRepriseBloqueeNeRetientPasLAlarme(t *testing.T) {
	ancien := saveRetry
	saveRetry = 50 * time.Millisecond
	dir := filepath.Join(t.TempDir(), "absent")
	fichier := filepath.Join(dir, "alarm.json")
	siren := &fakeSiren{}
	e := New(fichier, siren, func(int) SensorConfig { return SensorConfig{Instant: true} }, nil, nil)
	t.Cleanup(func() { e.Close(); saveRetry = ancien })
	e.HandleCommand("arm_away", SourceRemote) // écriture ratée, à refaire
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(fichier+".tmp", 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond) // la reprise est en cours et ne finit pas
	debloque := make(chan struct{})
	go func() {
		defer close(debloque)
		time.Sleep(2 * time.Second)
		if r, err := os.OpenFile(fichier+".tmp", os.O_RDONLY|syscall.O_NONBLOCK, 0); err == nil {
			time.Sleep(200 * time.Millisecond)
			_ = r.Close()
		}
	}()
	t0 := time.Now()
	e.HandleSensorEvent(2, "PIR", true)
	e.HandleCommand("disarm", SourceLocal)
	if d := time.Since(t0); d > time.Second {
		t.Errorf("la sirène et le clavier ont attendu %v, derrière la reprise", d)
	}
	expect(t, e, siren, StateDisarmed, "arm", "alert", "disarm")
	<-debloque
	for fin := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		e2 := New(fichier, &fakeSiren{}, nil, nil, nil)
		if b, err := os.ReadFile(fichier); err == nil && len(b) > 0 && e2.Load() == nil && e2.Snapshot().State == StateDisarmed {
			return
		}
		if time.Now().After(fin) {
			t.Fatal("le dernier état n'est jamais arrivé sur la carte")
		}
	}
}
