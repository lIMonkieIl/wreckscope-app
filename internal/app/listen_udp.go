package app

import (
	"context"
	"log"
	"net"
	"strconv"
	"time"

	"wreckscope/internal/wf2"
)

func (a *App) listenUDP(ctx context.Context) {
	sock, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: a.udpPort})
	if err != nil {
		msg := "UDP " + strconv.Itoa(a.udpPort) + " in use — close the other recovery tool"
		log.Printf("UDP bind failed: %v", err)
		a.setUDPListen(false, msg)
		return
	}
	defer sock.Close()
	a.setUDPListen(true, "")
	log.Printf("UDP listening 127.0.0.1:%d", a.udpPort)
	_ = sock.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	buf := make([]byte, 65535)
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		_ = sock.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		n, _, err := sock.ReadFromUDP(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			if ctx.Err() != nil {
				return
			}
			log.Printf("UDP error: %v", err)
			continue
		}
		if a.engine.Mode() != "live" {
			continue
		}
		if wf2.Decode(buf[:n], a.engine) {
			a.notify()
		}
	}
}
