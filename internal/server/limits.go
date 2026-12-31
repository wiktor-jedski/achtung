package server

import (
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is immutable after startup. Enable proxy trust only behind Caddy.
type Config struct {
	Origin     string
	TrustProxy bool
	Seed       uint64
	RoomsPerIP int
	Failures   int
	Sockets    int
	Steering   int
	Actions    int
	Message    int
}

func Defaults() Config {
	return Config{RoomsPerIP: 5, Failures: 20, Sockets: 32, Steering: 120, Actions: 10, Message: 4096}
}

func Environment() (Config, error) {
	c := Defaults()
	c.Origin = os.Getenv("ACHTUNG_ORIGIN")
	if c.Origin != "" {
		u, err := url.Parse(c.Origin)
		if err != nil || u.Host == "" || u.Scheme != "https" || c.Origin != "https://"+u.Host {
			return c, fmt.Errorf("ACHTUNG_ORIGIN must be an HTTPS origin")
		}
	}
	var err error
	if s, ok := os.LookupEnv("ACHTUNG_TRUST_PROXY"); ok {
		if c.TrustProxy, err = strconv.ParseBool(s); err != nil {
			return c, fmt.Errorf("ACHTUNG_TRUST_PROXY must be a boolean")
		}
	}
	if s, ok := os.LookupEnv("ACHTUNG_SEED"); ok {
		if c.Seed, err = strconv.ParseUint(s, 10, 64); err != nil || c.Seed == 0 {
			return c, fmt.Errorf("ACHTUNG_SEED must be a positive integer")
		}
	}
	for key, field := range map[string]*int{
		"ACHTUNG_CREATIONS": &c.RoomsPerIP, "ACHTUNG_FAILED_JOINS": &c.Failures,
		"ACHTUNG_CONNECTIONS": &c.Sockets, "ACHTUNG_STEERING": &c.Steering,
		"ACHTUNG_ACTIONS": &c.Actions, "ACHTUNG_MESSAGE_BYTES": &c.Message,
	} {
		if s, ok := os.LookupEnv(key); ok {
			if *field, err = strconv.Atoi(s); err != nil || *field < 1 {
				return c, fmt.Errorf("%s must be a positive integer", key)
			}
		}
	}
	return c, nil
}

func (c Config) address(r *http.Request) (netip.Addr, bool) {
	if c.TrustProxy {
		// The edge appends the authenticated peer after any incoming values.
		v := r.Header.Get("X-Forwarded-For")
		ip, err := netip.ParseAddr(strings.TrimSpace(v[strings.LastIndexByte(v, ',')+1:]))
		return ip.Unmap(), err == nil
	}
	a, err := netip.ParseAddrPort(r.RemoteAddr)
	return a.Addr().Unmap(), err == nil
}

// A sliding window cannot admit a double burst at a second boundary.
type window struct {
	times []time.Time
	next  int
}

func (w *window) full(now time.Time, interval time.Duration, limit int) bool {
	return len(w.times) == limit && now.Sub(w.times[w.next]) < interval
}

func (w *window) add(now time.Time, limit int) {
	if len(w.times) < limit {
		w.times = append(w.times, now)
		return
	}
	w.times[w.next] = now
	w.next = (w.next + 1) % limit
}

func (w *window) allow(now time.Time, interval time.Duration, limit int) bool {
	if w.full(now, interval, limit) {
		return false
	}
	w.add(now, limit)
	return true
}

type quota struct {
	open              int
	last              time.Time
	creates, failures window
}

func (s *Server) reserve(ip netip.Addr, now time.Time) *quota {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping {
		return nil
	}
	if now.After(s.cleanup) {
		for k, q := range s.clients {
			if q.open == 0 && now.Sub(q.last) >= 10*time.Minute {
				delete(s.clients, k)
			}
		}
		s.cleanup = now.Add(time.Minute)
	}
	q := s.clients[ip]
	if q == nil {
		q = &quota{}
		s.clients[ip] = q
	}
	if q.open >= s.config.Sockets {
		return nil
	}
	q.open++
	s.work.Add(1)
	return q
}

func (s *Server) release(q *quota) {
	s.mu.Lock()
	q.open--
	q.last = time.Now()
	s.mu.Unlock()
	s.work.Done()
}
