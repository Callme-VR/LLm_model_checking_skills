package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"jobpulse/internal/model"
	"jobpulse/internal/ratelimit"
	"jobpulse/internal/store"
)

func newTestRouter(t *testing.T, rps float64, burst int) http.Handler {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	s, err := store.New("")
	if err != nil {
		t.Fatalf("store.New() error = %v", err)
	}
	limiter := ratelimit.New(ctx, rps, burst)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	return NewRouter(s, limiter, logger)
}

func TestApplicationCRUDLifecycle(t *testing.T) {
	router := newTestRouter(t, 100, 100)

	body := `{"company":"Quixta","role":"Junior Backend Developer","status":"applied","match_score":89,"link":"https://wellfound.com/jobs/123"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/applications", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("POST expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("expected X-Request-ID response header")
	}

	var created model.Application
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}

	listReq := httptest.NewRequest(http.MethodGet, "/v1/applications?status=applied&q=quixta", nil)
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("LIST expected 200, got %d", listRec.Code)
	}

	patchReq := httptest.NewRequest(http.MethodPatch, "/v1/applications/"+created.ID, bytes.NewBufferString(`{"status":"interviewing"}`))
	patchRec := httptest.NewRecorder()
	router.ServeHTTP(patchRec, patchReq)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("PATCH expected 200, got %d", patchRec.Code)
	}

	statsReq := httptest.NewRequest(http.MethodGet, "/v1/stats", nil)
	statsRec := httptest.NewRecorder()
	router.ServeHTTP(statsRec, statsReq)
	if statsRec.Code != http.StatusOK {
		t.Fatalf("STATS expected 200, got %d", statsRec.Code)
	}

	delReq := httptest.NewRequest(http.MethodDelete, "/v1/applications/"+created.ID, nil)
	delRec := httptest.NewRecorder()
	router.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("DELETE expected 204, got %d", delRec.Code)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/v1/applications/"+created.ID, nil)
	getRec := httptest.NewRecorder()
	router.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusNotFound {
		t.Fatalf("GET after delete expected 404, got %d", getRec.Code)
	}
}

func TestValidationAndRateLimiting(t *testing.T) {
	router := newTestRouter(t, 1, 2)

	badReq := httptest.NewRequest(http.MethodPost, "/v1/applications", bytes.NewBufferString(`{"company":"","unknown":1}`))
	badReq.RemoteAddr = "192.0.2.10:1234"
	badRec := httptest.NewRecorder()
	router.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on unknown field, got %d", badRec.Code)
	}

	okReq := httptest.NewRequest(http.MethodGet, "/v1/stats", nil)
	okReq.RemoteAddr = "192.0.2.10:1234"
	okRec := httptest.NewRecorder()
	router.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("second request within burst expected 200, got %d", okRec.Code)
	}

	limitedReq := httptest.NewRequest(http.MethodGet, "/v1/stats", nil)
	limitedReq.RemoteAddr = "192.0.2.10:1234"
	limitedRec := httptest.NewRecorder()
	router.ServeHTTP(limitedRec, limitedReq)
	if limitedRec.Code != http.StatusTooManyRequests {
		t.Fatalf("third request expected 429, got %d", limitedRec.Code)
	}

	// Health probes bypass rate limits so orchestrators never lose liveness checks under load.
	healthReq := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	healthReq.RemoteAddr = "192.0.2.10:1234"
	healthRec := httptest.NewRecorder()
	router.ServeHTTP(healthRec, healthReq)
	if healthRec.Code != http.StatusOK {
		t.Fatalf("healthz expected 200 even when rate-limited, got %d", healthRec.Code)
	}
}

func TestConcurrentCreates(t *testing.T) {
	router := newTestRouter(t, 1000, 1000)

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/v1/applications", bytes.NewBufferString(`{"company":"Acme","role":"Backend Engineer"}`))
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusCreated {
				t.Errorf("concurrent POST expected 201, got %d", rec.Code)
			}
		}()
	}
	wg.Wait()
}
