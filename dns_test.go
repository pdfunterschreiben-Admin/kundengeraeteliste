package main

import (
	"context"
	"net"
	"testing"
	"time"
)

// Ein stummer DNS-Server darf die Namensauflösung nicht blockieren.
func TestDNSAusweich(t *testing.T) {
	stumm, _ := net.ListenPacket("udp", "127.0.0.1:0")
	defer stumm.Close()
	gut, _ := net.ListenPacket("udp", "127.0.0.1:0")
	defer gut.Close()
	anfragen := 0
	go func() {
		b := make([]byte, 512)
		for {
			n, adr, err := gut.ReadFrom(b)
			if err != nil {
				return
			}
			anfragen++
			q := b[:n]
			ende := 12
			for q[ende] != 0 {
				ende += int(q[ende]) + 1
			}
			ende += 5
			typ := uint16(q[ende-4])<<8 | uint16(q[ende-3])
			a := append([]byte{}, q[:ende]...)
			a[2], a[3] = 0x81, 0x80
			a[6], a[7] = 0, 0
			if typ == 1 {
				a[7] = 1
				a = append(a, 0xc0, 0x0c, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 10, 1, 2, 3)
			}
			gut.WriteTo(a, adr)
		}
	}()
	r := dnsMitAusweich([]string{stumm.LocalAddr().String(), gut.LocalAddr().String()})
	for i := 0; i < 3; i++ {
		start := time.Now()
		ctx, ab := context.WithTimeout(context.Background(), 20*time.Second)
		ips, err := r.LookupIP(ctx, "ip4", "script.google.com")
		ab()
		if err != nil || len(ips) == 0 || ips[0].String() != "10.1.2.3" {
			t.Fatalf("Versuch %d: %v %v", i, ips, err)
		}
		t.Logf("Versuch %d: %v in %v", i, ips, time.Since(start).Round(time.Millisecond))
		if i > 0 && time.Since(start) > time.Second {
			t.Errorf("bevorzugter Server nicht gemerkt (%v)", time.Since(start))
		}
	}
}
