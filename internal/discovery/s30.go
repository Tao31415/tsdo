//go:build s30

package discovery

import (
	"bytes"
	"net"
	"sync"
)

// LimitS30ToHost asks the kernel to loop mDNS back locally without
// forwarding to the link. It affects only sockets opened by this test
// process. Set it before starting any replicas, restore after shutdown.
func LimitS30ToHost() func() {
	previous := multicastTTL
	multicastTTL = 0
	return func() { multicastTTL = previous }
}

// SeparateS30Loopback puts the isolated rehearsal's child process on a
// different UDP port. Call once before creating any sockets in that process.
// The real two-host test and normal builds always use standard mDNS.
func SeparateS30Loopback() error {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return err
	}
	defer c.Close()
	port := c.LocalAddr().(*net.UDPAddr).Port
	if port == multicast.Port {
		return errUnavailable
	}
	multicast = &net.UDPAddr{IP: multicast.IP, Port: port}
	return nil
}

// S30Trace contains no packet, address, identity or key.
type S30Trace struct {
	Live, Withdrawn, Unexpected bool
}

// ObserveS30 passively checks the actual DNS-SD datagrams for one window.
// The first scan elicits live responses even if we missed the opening packet.
// Stop after a fresh post-close scan to catch replies after withdrawal.
func (d MDNS) ObserveS30(id string) (stop func() S30Trace, err error) {
	conns, err := d.listen()
	if err != nil {
		return nil, err
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	var trace S30Trace
	for _, c := range conns {
		wg.Go(func() {
			read(c, func(b []byte) {
				e, live, ok := decode(b)
				if !ok || e.ID() != id {
					return
				}
				mu.Lock()
				defer mu.Unlock()
				var ttl uint32
				if live {
					ttl = 15
					trace.Live = true
					if trace.Withdrawn {
						trace.Unexpected = true
					}
				} else {
					trace.Withdrawn = true
				}
				if !bytes.Equal(b, announcement(e, ttl)) {
					trace.Unexpected = true
				}
			})
		})
	}
	return sync.OnceValue(func() S30Trace {
		conns.close()
		wg.Wait()
		return trace
	}), nil
}
