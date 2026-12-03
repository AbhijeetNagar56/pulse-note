package main

import (
	"embed"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

//go:embed templates/index.html
var templateFS embed.FS

type Note struct {
	ID        int
	Title     string
	Body      string
	Incident  bool
	CreatedAt string
}

type Store struct {
	mu     sync.RWMutex
	nextID int
	notes  []Note
}

func NewStore() *Store {
	s := &Store{nextID: 1}
	return s
}

func (s *Store) Add(title, body string, incident bool) Note {
	s.mu.Lock()
	defer s.mu.Unlock()

	n := Note{
		ID:        s.nextID,
		Title:     title,
		Body:      body,
		Incident:  incident,
		CreatedAt: time.Now().UTC().Format("15:04:05 UTC"),
	}
	s.nextID++
	s.notes = append([]Note{n}, s.notes...)
	return n
}

func (s *Store) ToggleIncident(id int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.notes {
		if s.notes[i].ID == id {
			s.notes[i].Incident = !s.notes[i].Incident
			return true
		}
	}
	return false
}

func (s *Store) Delete(id int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.notes {
		if s.notes[i].ID == id {
			s.notes = append(s.notes[:i], s.notes[i+1:]...)
			return true
		}
	}
	return false
}

func (s *Store) List() []Note {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]Note, len(s.notes))
	copy(out, s.notes)
	return out
}

type PageData struct {
	Notes         []Note
	TotalNotes    int
	IncidentCount int
	Hostname      string
}

var (
	httpRequestsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "pulsenote_http_requests_total",
			Help: "Total HTTP requests handled by PulseNote.",
		},
		[]string{"method", "path", "status"},
	)
	httpRequestDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "pulsenote_http_request_duration_seconds",
			Help:    "HTTP request duration in seconds.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "path"},
	)
	activeNotesGauge = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "pulsenote_active_notes",
			Help: "Current number of stored notes.",
		},
	)
	activeIncidentsGauge = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "pulsenote_active_incidents",
			Help: "Current number of notes marked as active incidents.",
		},
	)
)

func init() {
	prometheus.MustRegister(
		httpRequestsTotal,
		httpRequestDuration,
		activeNotesGauge,
		activeIncidentsGauge,
	)
}

func syncGauges(s *Store) {
	notes := s.List()
	incidents := 0
	for _, n := range notes {
		if n.Incident {
			incidents++
		}
	}
	activeNotesGauge.Set(float64(len(notes)))
	activeIncidentsGauge.Set(float64(incidents))
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func instrument(path string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next(rec, r)
		duration := time.Since(start).Seconds()

		httpRequestsTotal.WithLabelValues(r.Method, path, strconv.Itoa(rec.status)).Inc()
		httpRequestDuration.WithLabelValues(r.Method, path).Observe(duration)
	}
}

func newRouter(store *Store, hostname string) http.Handler {
	tmpl := template.Must(template.ParseFS(templateFS, "templates/index.html"))
	mux := http.NewServeMux()

	mux.HandleFunc("/", instrument("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		notes := store.List()
		incidents := 0
		for _, n := range notes {
			if n.Incident {
				incidents++
			}
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := tmpl.Execute(w, PageData{
			Notes:         notes,
			TotalNotes:    len(notes),
			IncidentCount: incidents,
			Hostname:      hostname,
		}); err != nil {
			log.Printf("template render error: %v", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
		}
	}))

	mux.HandleFunc("/notes", instrument("/notes", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		title := strings.TrimSpace(r.FormValue("title"))
		body := strings.TrimSpace(r.FormValue("body"))
		incident := r.FormValue("incident") == "on"

		if title == "" {
			http.Error(w, "title is required", http.StatusBadRequest)
			return
		}
		if body == "" {
			body = title
		}

		store.Add(title, body, incident)
		syncGauges(store)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}))

	mux.HandleFunc("/notes/toggle", instrument("/notes/toggle", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		id, err := strconv.Atoi(r.FormValue("id"))
		if err != nil {
			http.Error(w, "invalid id", http.StatusBadRequest)
			return
		}
		if !store.ToggleIncident(id) {
			http.NotFound(w, r)
			return
		}
		syncGauges(store)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}))

	mux.HandleFunc("/notes/delete", instrument("/notes/delete", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		id, err := strconv.Atoi(r.FormValue("id"))
		if err != nil {
			http.Error(w, "invalid id", http.StatusBadRequest)
			return
		}
		if !store.Delete(id) {
			http.NotFound(w, r)
			return
		}
		syncGauges(store)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}))

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintln(w, "ok")
	})

	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintln(w, "ready")
	})

	mux.Handle("/metrics", promhttp.Handler())

	return mux
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		hostname = "local"
	}

	store := NewStore()
	syncGauges(store)

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           newRouter(store, hostname),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("PulseNote listening on :%s (host=%s)", port, hostname)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
