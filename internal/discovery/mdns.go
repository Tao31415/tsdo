// Package discovery advertises only a short-lived public Tailcat listener.
// Neither a replica identity nor a private Tailcat address belongs on mDNS.
package discovery

import (
	"context"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/ipv4"
)

const (
	Port    = 8423
	service = "_tsdo-pair._tcp.local."
)

var (
	multicastTTL   = 255
	multicast      = &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}
	encoding       = base32.StdEncoding.WithPadding(base32.NoPadding)
	errUnavailable = errors.New("multicast unavailable")
)

// Entry intentionally cannot represent a PSK, host name, IP address, relay
// URL or group credential. Resolve Region against the local trusted map.
type Entry struct {
	Server, Disco [32]byte
	Region        uint16
}

// ID binds a selection to the whole endpoint, including its routing data.
func (e Entry) ID() string {
	h := sha256.Sum256(announcement(e, 1))
	return hex.EncodeToString(h[:16])
}

func label(k [32]byte) string { return strings.ToLower(encoding.EncodeToString(k[:])) }

func announcement(e Entry, ttl uint32) []byte {
	name := dnsmessage.MustNewName(label(e.Server) + "." + service)
	header := dnsmessage.ResourceHeader{Name: name, Class: dnsmessage.ClassINET | 0x8000, TTL: ttl}
	msg := dnsmessage.Message{
		Header:  dnsmessage.Header{Response: true, Authoritative: true},
		Answers: []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName(service), Class: dnsmessage.ClassINET, TTL: ttl}, Body: &dnsmessage.PTRResource{PTR: name}}},
		Additionals: []dnsmessage.Resource{
			{Header: header, Body: &dnsmessage.SRVResource{Port: Port, Target: dnsmessage.MustNewName(label(e.Disco) + ".local.")}},
			{Header: header, Body: &dnsmessage.TXTResource{TXT: []string{"v=1", "r=" + strconv.Itoa(int(e.Region))}}},
		},
	}
	b, _ := msg.Pack()
	return b
}

func parseKey(name, suffix string, key *[32]byte) bool {
	s, ok := strings.CutSuffix(strings.ToLower(name), suffix)
	if !ok || len(s) != 52 {
		return false
	}
	raw, err := encoding.DecodeString(strings.ToUpper(s))
	if err != nil || len(raw) != 32 {
		return false
	}
	copy(key[:], raw)
	return *key != [32]byte{} && label(*key) == s
}

// Each tsdo answer is a self-contained DNS-SD record set. Never follow a
// target via the system resolver, combine unrelated answers, or accept a
// partial/truncated response as a selectable endpoint.
func decode(wire []byte) (e Entry, live, ok bool) {
	var m dnsmessage.Message
	if len(wire) > 1500 || m.Unpack(wire) != nil || !m.Response || !m.Authoritative || m.Truncated || m.RCode != 0 || m.OpCode != 0 || len(m.Authorities) != 0 || len(m.Questions) != 0 || len(m.Answers) != 1 || len(m.Additionals) != 2 {
		return
	}
	ptr := m.Answers[0]
	p, valid := ptr.Body.(*dnsmessage.PTRResource)
	if !valid || ptr.Header.Class != dnsmessage.ClassINET || !strings.EqualFold(ptr.Header.Name.String(), service) || !parseKey(p.PTR.String(), "."+service, &e.Server) {
		return
	}
	for _, rr := range m.Additionals {
		if !strings.EqualFold(rr.Header.Name.String(), p.PTR.String()) || rr.Header.TTL != ptr.Header.TTL || rr.Header.Class&0x7fff != dnsmessage.ClassINET {
			return
		}
		switch body := rr.Body.(type) {
		case *dnsmessage.SRVResource:
			if body.Priority != 0 || body.Weight != 0 || body.Port != Port || !parseKey(body.Target.String(), ".local.", &e.Disco) {
				return
			}
		case *dnsmessage.TXTResource:
			if len(body.TXT) != 2 || body.TXT[0] != "v=1" || !strings.HasPrefix(body.TXT[1], "r=") {
				return
			}
			region, err := strconv.ParseUint(body.TXT[1][2:], 10, 16)
			if err != nil {
				return
			}
			e.Region = uint16(region)
		}
	}
	return e, ptr.Header.TTL > 0, e.Region != 0 && e.Disco != [32]byte{}
}

// Interface may restrict discovery to a single adapter, e.g. loopback in
// integration tests. No socket exists unless browsing or publishing.
type MDNS struct{ Interface string }
type sockets []*net.UDPConn

func (d MDNS) listen() (sockets, error) {
	ifs, _ := net.Interfaces()
	var conns sockets
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 {
			continue
		}
		if d.Interface != "" {
			if i.Name != d.Interface {
				continue
			}
		} else if i.Flags&(net.FlagMulticast|net.FlagLoopback|net.FlagPointToPoint) != net.FlagMulticast {
			continue
		}
		c, err := net.ListenMulticastUDP("udp4", &i, multicast)
		if err != nil {
			continue
		}
		p := ipv4.NewPacketConn(c)
		if p.SetMulticastInterface(&i) != nil || p.SetMulticastLoopback(true) != nil || p.SetMulticastTTL(multicastTTL) != nil {
			c.Close()
			continue
		}
		conns = append(conns, c)
	}
	if len(conns) == 0 {
		return nil, errUnavailable
	}
	return conns, nil
}

func (s sockets) close() {
	for _, c := range s {
		c.Close()
	}
}

func (s sockets) send(wire []byte) bool {
	sent := false
	for _, c := range s {
		if _, err := c.WriteToUDP(wire, multicast); err == nil {
			sent = true
		}
	}
	return sent
}

func read(c *net.UDPConn, f func([]byte)) {
	var buf [1501]byte
	for {
		n, from, err := c.ReadFromUDP(buf[:])
		if err != nil {
			return
		}
		if n <= 1500 && from.Port == multicast.Port {
			f(buf[:n])
		}
	}
}

// Publish announces a window, answers browse queries and withdraws the
// service before returning from stop. Bound reply frequency on busy LANs.
func (d MDNS) Publish(e Entry) (stop func(), err error) {
	conns, err := d.listen()
	if err != nil {
		return nil, err
	}
	wire := announcement(e, 15)
	if !conns.send(wire) {
		conns.close()
		return nil, errUnavailable
	}
	var wg sync.WaitGroup
	for _, c := range conns {
		wg.Go(func() {
			var last time.Time
			read(c, func(b []byte) {
				var p dnsmessage.Parser
				h, err := p.Start(b)
				if err != nil || h.Response || time.Since(last) < 100*time.Millisecond {
					return
				}
				for {
					q, err := p.Question()
					if err != nil {
						return
					}
					if q.Class&0x7fff == dnsmessage.ClassINET && (q.Type == dnsmessage.TypePTR || q.Type == dnsmessage.TypeALL) && strings.EqualFold(q.Name.String(), service) {
						last = time.Now()
						c.WriteToUDP(wire, multicast)
						return
					}
				}
			})
		})
	}
	return sync.OnceFunc(func() {
		for _, c := range conns {
			c.SetReadDeadline(time.Now())
		}
		wg.Wait()
		conns.send(announcement(e, 0))
		conns.close()
	}), nil
}

// Browse performs a bounded, fresh scan. No previously cached endpoint
// is reported on an isolated network.
func (d MDNS) Browse(ctx context.Context) ([]Entry, error) {
	conns, err := d.listen()
	if err != nil {
		return nil, err
	}
	defer conns.close()
	q := dnsmessage.Message{Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName(service), Type: dnsmessage.TypePTR, Class: dnsmessage.ClassINET}}}
	wire, _ := q.Pack()
	var mu sync.Mutex
	seen := map[Entry]bool{}
	for _, c := range conns {
		go read(c, func(b []byte) {
			e, live, ok := decode(b)
			if !ok {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			if !live {
				delete(seen, e)
			} else if len(seen) < 64 {
				seen[e] = true
			}
		})
	}
	retry := time.NewTicker(350 * time.Millisecond)
	defer retry.Stop()
	for {
		if !conns.send(wire) {
			return nil, errUnavailable
		}
		select {
		case <-retry.C:
		case <-ctx.Done():
			mu.Lock()
			defer mu.Unlock()
			result := make([]Entry, 0, len(seen))
			for e := range seen {
				result = append(result, e)
			}
			return result, nil
		}
	}
}
