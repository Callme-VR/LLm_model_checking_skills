package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"jobpulse/internal/model"
	"jobpulse/internal/ratelimit"
	"jobpulse/internal/store"
)

const maxBodyBytes = 1 << 20 // 1 MiB

type Handler struct {
	store   *store.Store
	metrics *Metrics
	logger  *slog.Logger
}

func NewRouter(s *store.Store, limiter *ratelimit.Limiter, logger *slog.Logger) http.Handler {
	metrics := &Metrics{StartedAt: time.Now().UTC()}
	h := &Handler{
		store:   s,
		metrics: metrics,
		logger:  logger,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.healthz)
	mux.HandleFunc("GET /readyz", h.readyz)
	mux.HandleFunc("GET /v1/stats", h.stats)
	mux.HandleFunc("GET /v1/applications", h.listApplications)
	mux.HandleFunc("POST /v1/applications", h.createApplication)
	mux.HandleFunc("GET /v1/applications/{id}", h.getApplication)
	mux.HandleFunc("PATCH /v1/applications/{id}", h.updateApplication)
	mux.HandleFunc("DELETE /v1/applications/{id}", h.deleteApplication)

	var root http.Handler = mux
	root = WithRateLimit(limiter, metrics, root)
	root = WithLogging(logger, metrics, root)
	root = WithRecovery(logger, root)
	root = WithRequestID(root)
	return root
}

func (h *Handler) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"uptime_seconds": int(time.Since(h.metrics.StartedAt).Seconds()),
	})
}

func (h *Handler) readyz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (h *Handler) stats(w http.ResponseWriter, _ *http.Request) {
	pipeline := h.store.Stats()
	writeJSON(w, http.StatusOK, map[string]any{
		"pipeline": pipeline,
		"service": map[string]any{
			"requests_total": h.metrics.RequestsTotal.Load(),
			"rate_limited":   h.metrics.RateLimited.Load(),
			"uptime_seconds": int(time.Since(h.metrics.StartedAt).Seconds()),
		},
	})
}

func (h *Handler) createApplication(w http.ResponseWriter, r *http.Request) {
	var req model.CreateApplicationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		handleDecodeError(w, err)
		return
	}
	if err := req.NormalizeAndValidate(); err != nil {
		writeError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}

	app, err := h.store.Create(req)
	if err != nil {
		h.logger.Error("failed to create application", "error", err)
		writeError(w, http.StatusInternalServerError, "store_error", "failed to save application")
		return
	}

	w.Header().Set("Location", "/v1/applications/"+app.ID)
	writeJSON(w, http.StatusCreated, app)
}

func (h *Handler) listApplications(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	status := model.Status(strings.TrimSpace(q.Get("status")))
	if status != "" && !model.IsValidStatus(status) {
		writeError(w, http.StatusBadRequest, "validation_error", "invalid status filter")
		return
	}

	limit := 50
	if raw := q.Get("limit"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 200 {
			writeError(w, http.StatusBadRequest, "validation_error", "limit must be between 1 and 200")
			return
		}
		limit = v
	}

	offset := 0
	if raw := q.Get("offset"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			writeError(w, http.StatusBadRequest, "validation_error", "offset must be >= 0")
			return
		}
		offset = v
	}

	items, total := h.store.List(store.ListFilter{
		Status: status,
		Query:  q.Get("q"),
		Limit:  limit,
		Offset: offset,
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"items":  items,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

func (h *Handler) getApplication(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	app, err := h.store.Get(id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "application not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "store_error", "failed to load application")
		return
	}
	writeJSON(w, http.StatusOK, app)
}

func (h *Handler) updateApplication(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req model.UpdateApplicationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		handleDecodeError(w, err)
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}

	app, err := h.store.Update(id, req)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "application not found")
		return
	}
	if err != nil {
		h.logger.Error("failed to update application", "error", err)
		writeError(w, http.StatusInternalServerError, "store_error", "failed to update application")
		return
	}
	writeJSON(w, http.StatusOK, app)
}

func (h *Handler) deleteApplication(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := h.store.Delete(id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "application not found")
		return
	}
	if err != nil {
		h.logger.Error("failed to delete application", "error", err)
		writeError(w, http.StatusInternalServerError, "store_error", "failed to delete application")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func handleDecodeError(w http.ResponseWriter, err error) {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "request body exceeds 1 MiB limit")
		return
	}
	writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{
			"code":    code,
			"message": message,
		},
	})
}
