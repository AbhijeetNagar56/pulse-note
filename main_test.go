package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

func newTestRouter(t *testing.T) (http.Handler, *Store) {
	t.Helper()

	store := NewStore()
	syncGauges(store)
	return newRouter(store, "test-pod"), store
}

func postForm(t *testing.T, handler http.Handler, path string, values url.Values) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestStoreLifecycle(t *testing.T) {
	store := &Store{nextID: 1}

	created := store.Add("DB Failover", "Primary replica promoted.", true)
	if created.ID != 1 || !created.Incident {
		t.Fatalf("unexpected created note: %+v", created)
	}

	if !store.ToggleIncident(created.ID) {
		t.Fatal("expected ToggleIncident to return true")
	}
	if notes := store.List(); len(notes) != 1 || notes[0].Incident {
		t.Fatalf("expected incident flag to become false, got %+v", notes)
	}

	if !store.Delete(created.ID) {
		t.Fatal("expected Delete to return true")
	}
	if got := len(store.List()); got != 0 {
		t.Fatalf("expected 0 notes after delete, got %d", got)
	}
}

func TestProbesAndMetricsEndpoints(t *testing.T) {
	router, _ := newTestRouter(t)

	for _, path := range []string{"/", "/healthz", "/readyz"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("%s: expected 200, got %d", path, rec.Code)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("/metrics: expected 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "pulsenote_http_requests_total") {
		t.Fatal("expected pulsenote_http_requests_total in /metrics output")
	}
}

func TestNoteCreateToggleAndDeleteFlow(t *testing.T) {
	router, _ := newTestRouter(t)

	// Create
	rec := postForm(t, router, "/notes", url.Values{
		"title":    {"CI Pipeline Green"},
		"body":     {"Build and unit tests passed."},
		"incident": {"on"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST /notes: expected 303, got %d", rec.Code)
	}

	// Verify rendered HTML
	getReq := httptest.NewRequest(http.MethodGet, "/", nil)
	getRec := httptest.NewRecorder()
	router.ServeHTTP(getRec, getReq)

	if getRec.Code != http.StatusOK {
		t.Fatalf("GET /: expected 200, got %d", getRec.Code)
	}
	html := getRec.Body.String()
	for _, want := range []string{"CI Pipeline Green", "Build and unit tests passed."} {
		if !strings.Contains(html, want) {
			t.Errorf("expected rendered page to contain %q", want)
		}
	}

	// Toggle status (#1)
	rec = postForm(t, router, "/notes/toggle", url.Values{"id": {"1"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST /notes/toggle: expected 303, got %d", rec.Code)
	}

	// Delete (#1)
	rec = postForm(t, router, "/notes/delete", url.Values{"id": {"1"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST /notes/delete: expected 303, got %d", rec.Code)
	}

	if got := testutil.ToFloat64(activeNotesGauge); got != 0 {
		t.Fatalf("expected activeNotesGauge to return to 0, got %v", got)
	}
}

func TestValidationErrors(t *testing.T) {
	router, _ := newTestRouter(t)

	cases := []struct {
		name   string
		path   string
		form   url.Values
		expect int
	}{
		{
			name:   "blank title",
			path:   "/notes",
			form:   url.Values{"title": {"   "}},
			expect: http.StatusBadRequest,
		},
		{
			name:   "non-numeric id on delete",
			path:   "/notes/delete",
			form:   url.Values{"id": {"abc"}},
			expect: http.StatusBadRequest,
		},
		{
			name:   "missing note id on toggle",
			path:   "/notes/toggle",
			form:   url.Values{"id": {"999"}},
			expect: http.StatusNotFound,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := postForm(t, router, tc.path, tc.form)
			if rec.Code != tc.expect {
				t.Fatalf("%s: expected %d, got %d", tc.name, tc.expect, rec.Code)
			}
		})
	}
}
