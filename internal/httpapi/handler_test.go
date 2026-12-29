package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeHealth struct {
	err error
}

func (f fakeHealth) Health(context.Context) error {
	return f.err
}

func TestHealth(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
		body   string
	}{
		{
			"available", nil,
			http.StatusOK, `"status":"ok"`,
		},
		{
			"unavailable", errors.New("private detail"),
			http.StatusServiceUnavailable,
			`"status":"unavailable"`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			handler := New(fakeHealth{err: tc.err})
			request := httptest.NewRequest(
				http.MethodGet, "/healthz", nil,
			)
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, request)

			if response.Code != tc.status {
				t.Fatalf("unexpected status: %d", response.Code)
			}

			body := response.Body.String()

			if !strings.Contains(body, tc.body) {
				t.Fatalf("unexpected body: %s", body)
			}

			if strings.Contains(body, "private detail") {
				t.Fatal("internal error exposed")
			}
		})
	}
}

func TestHealthRejectsPost(t *testing.T) {
	handler := New(fakeHealth{})
	request := httptest.NewRequest(
		http.MethodPost, "/healthz", nil,
	)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("unexpected status: %d", response.Code)
	}
}
