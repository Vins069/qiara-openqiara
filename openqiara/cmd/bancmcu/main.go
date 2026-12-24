// bancmcu : faux microcontrôleur radio pour le banc d'essai (aucune caméra).
// Répond à GET_INFO et envoie, sur ordre lu au clavier, les trames des capteurs :
//
//	pir 1 | pir 0 | srn <octet pile> | muet (rapport MCU « injoignable » non envoyé)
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
	s := bufio.NewScanner(os.Stdin)
	for s.Scan() {
		var quoi string
		var v int
		_, _ = fmt.Sscan(s.Text(), &quoi, &v)
		switch quoi {
		case "pir":
			envoi(2, 0x01, 0x55, 0x01, 0, 0, 0, 0, 0x01, byte(v))
		case "srn":
			envoi(3, 0x82, 0x81, byte(v))
		}
		fmt.Println("ENVOI", s.Text())
	}
	select {}
}
