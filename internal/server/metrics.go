package server

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type telemetry struct {
	rooms, players, spectators prometheus.Gauge
	rounds, missed, dropped    prometheus.Counter
	in, out                    prometheus.Counter
	errors                     *prometheus.CounterVec
	rtt                        prometheus.Histogram
	ticks                      *prometheus.HistogramVec
	registry                   *prometheus.Registry
}

func newTelemetry() *telemetry {
	gauge := func(name, help string) prometheus.Gauge {
		return prometheus.NewGauge(prometheus.GaugeOpts{Namespace: "achtung", Name: name, Help: help})
	}
	counter := func(name, help string) prometheus.Counter {
		return prometheus.NewCounter(prometheus.CounterOpts{Namespace: "achtung", Name: name, Help: help})
	}
	traffic := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "achtung_bytes_total", Help: "WebSocket payload bytes."}, []string{"direction"})
	m := &telemetry{
		rooms: gauge("rooms", "Open rooms."), players: gauge("players", "Registered players."),
		spectators: gauge("spectators", "Connected spectator devices."),
		rounds:     counter("rounds_total", "Rounds started."),
		missed:     counter("missed_ticks_total", "Ticks past their deadline by at least one tick."),
		dropped:    counter("dropped_seconds_total", "Simulation time discarded during overload."),
		in:         traffic.WithLabelValues("in"), out: traffic.WithLabelValues("out"),
		errors:   prometheus.NewCounterVec(prometheus.CounterOpts{Name: "achtung_errors_total", Help: "Rejected messages and transport errors."}, []string{"reason"}),
		rtt:      prometheus.NewHistogram(prometheus.HistogramOpts{Name: "achtung_rtt_seconds", Help: "WebSocket ping round trip.", Buckets: []float64{.005, .01, .02, .03, .05, .075, .1, .2, .5, 1, 3}}),
		ticks:    prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "achtung_tick_seconds", Help: "Simulation and state delivery time per executed tick.", Buckets: []float64{.00001, .000025, .00005, .0001, .00025, .0005, .001, .0015, .002, .004, .008, .016}}, []string{"slot"}),
		registry: prometheus.NewRegistry(),
	}
	m.registry.MustRegister(m.rooms, m.players, m.spectators, m.rounds, m.missed, m.dropped, traffic, m.errors, m.rtt, m.ticks, collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	return m
}

// Operations must not be registered on the public listener.
func (s *Server) Operations() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(s.metrics.registry, promhttp.HandlerOpts{}))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.stopping {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	return mux
}
