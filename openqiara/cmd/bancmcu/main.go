// bancmcu : faux microcontrôleur radio pour le banc d'essai (aucune caméra).
// Répond à GET_INFO et envoie, sur ordre lu au clavier, les trames des capteurs :
//
//	pir 0 (mouvement) | pir 1 (fin) | srn <octet pile> | muet (rapport MCU « injoignable » non envoyé)
//	porte 0 (ouverte) | porte 1 (fermée) | sirene <état : 0 coupée, 3 armée, 5 alerte>
//	kpd 0 (arrêt) | kpd 1 (jour) | kpd 2 (nuit) | kpd 3 (urgence) | kpd 4 (sabotage)
//
// Adresses radio attendues dans la configuration : porte 1, pir 2, sirène 3, clavier 4
// (openqiara/cmd/bancmcu sert au banc essais/banc-demon).
package main

import (
	"bufio"
	"fmt"
	"net"
	"os"

	"github.com/caligone/openqiara/internal/charmux"
)

func ecoute(port int) *net.UDPConn {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		panic(err)
	}
	return c
}

func main() {
	ctrl, pkt, volet := ecoute(8000), ecoute(8002), ecoute(8006)
	go func() {
		b := make([]byte, 600)
		for {
			n, a, err := ctrl.ReadFromUDP(b)
			if err != nil {
				return
			}
			if n > 0 && b[0] == 0x02 {
				_, _ = ctrl.WriteToUDP([]byte{0x02, 0xb8, 0xb1, 1, 0, 0, 0, 0}, a)
			}
		}
	}()
	go func() {
		b := make([]byte, 600)
		for {
			n, _, err := volet.ReadFromUDP(b)
			if err != nil {
				return
			}
			fmt.Printf("VOLET %x\n", b[:n])
		}
	}()
	go func() {
		b := make([]byte, 600)
		for {
			n, _, err := pkt.ReadFromUDP(b)
			if err != nil {
				return
			}
			if f, err := charmux.DeserializeManagedFrame(b[:n]); err == nil {
				fmt.Printf("RECU vers=%d charge=%x\n", f.GWDst, f.Payload)
			}
		}
	}()
	dst := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8003}
	cnt := uint32(100)
	envoi := func(addr uint32, w byte, p ...byte) {
		cnt++
		f := charmux.ManagedFrame{GWDst: 1, GWSrc: addr, Counter: cnt, Src: addr, Flags: 0x80 | charmux.FlagZ | charmux.FlagW, WFlags: w, Payload: p}
		_, _ = pkt.WriteToUDP(f.Serialize(), dst)
	}
	// rapport d'état : 55 01 <horodatage : 4> <signal> <valeur> (internal/radio/sensors.go)
	etat := func(addr uint32, v int) { envoi(addr, 0x01, 0x55, 0x01, 0, 0, 0, 0, 0x01, byte(v)) }
	s := bufio.NewScanner(os.Stdin)
	for s.Scan() {
		var quoi string
		var v int
		_, _ = fmt.Sscan(s.Text(), &quoi, &v)
		switch quoi {
		case "pir":
			etat(2, v)
		case "porte":
			etat(1, v)
		case "sirene":
			etat(3, v)
		case "kpd":
			etat(4, v)
		case "srn":
			envoi(3, 0x82, 0x81, byte(v))
		}
		fmt.Println("ENVOI", s.Text())
	}
	select {}
}
