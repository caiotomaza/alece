package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

type HealthChecker interface {
	Health(context.Context) error
}

func New(health HealthChecker) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(
		w http.ResponseWriter, r *http.Request,
	) {
		ctx, cancel := context.WithTimeout(
			r.Context(), 2*time.Second,
		)
		defer cancel()

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")

		if err := health.Health(ctx); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(
				map[string]string{"status": "unavailable"},
			)
			return
		}

		_ = json.NewEncoder(w).Encode(
			map[string]string{"status": "ok"},
		)
	})

	return http.HandlerFunc(func(
		w http.ResponseWriter, r *http.Request,
	) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")

		mux.ServeHTTP(w, r)
	})
}
