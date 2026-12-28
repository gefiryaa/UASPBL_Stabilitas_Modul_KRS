package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

type statusResponse struct {
	Success bool       `json:"success"`
	Message string     `json:"message"`
	Data    *KRSStatus `json:"data"`
}

type failingStatusStore struct{}

func (failingStatusStore) GetStatus(context.Context, string) (KRSStatus, error) {
	return KRSStatus{}, errors.New("store unavailable")
}

func requestStatus(t *testing.T, app *fiber.App, id, nim string) *http.Response {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/krs/status/"+id, nil)
	if nim != "" {
		req.Header.Set("X-NIM", nim)
	}
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test() error = %v", err)
	}
	return resp
}

func decodeStatusResponse(t *testing.T, resp *http.Response) (statusResponse, []byte) {
	t.Helper()
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	var body statusResponse
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return body, raw
}

func TestStatusRouteRequiresNIM(t *testing.T) {
	app := fiber.New()
	registerStatusRoute(app, NewMemoryStatusStore())

	for _, nim := range []string{"", "   "} {
		resp := requestStatus(t, app, "status-1", nim)
		body, _ := decodeStatusResponse(t, resp)
		if resp.StatusCode != fiber.StatusUnauthorized {
			t.Errorf("status code for NIM %q = %d, want %d", nim, resp.StatusCode, fiber.StatusUnauthorized)
		}
		if body.Success {
			t.Errorf("success for NIM %q = true, want false", nim)
		}
	}
}

func TestStatusRouteHidesMissingAndForeignStatuses(t *testing.T) {
	app := fiber.New()
	registerStatusRoute(app, NewMemoryStatusStore(KRSStatus{
		ID:    "status-1",
		NIM:   "nim-1",
		State: StatusQueued,
	}))

	tests := []struct {
		name string
		id   string
		nim  string
	}{
		{name: "unknown ID", id: "unknown", nim: "nim-1"},
		{name: "another NIM", id: "status-1", nim: "nim-2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := requestStatus(t, app, tt.id, tt.nim)
			body, _ := decodeStatusResponse(t, resp)
			if resp.StatusCode != fiber.StatusNotFound {
				t.Errorf("status code = %d, want %d", resp.StatusCode, fiber.StatusNotFound)
			}
			if body.Success {
				t.Error("success = true, want false")
			}
		})
	}
}

func TestStatusRouteReturnsUnavailableWhenStoreFails(t *testing.T) {
	app := fiber.New()
	registerStatusRoute(app, failingStatusStore{})

	resp := requestStatus(t, app, "status-1", "nim-1")
	body, _ := decodeStatusResponse(t, resp)
	if resp.StatusCode != fiber.StatusServiceUnavailable {
		t.Errorf("status code = %d, want %d", resp.StatusCode, fiber.StatusServiceUnavailable)
	}
	if body.Success {
		t.Error("success = true, want false")
	}
}

func TestStatusRouteReturnsAllStates(t *testing.T) {
	tests := []struct {
		name   string
		state  StatusState
		reason string
	}{
		{name: "queued", state: StatusQueued},
		{name: "processing", state: StatusProcessing},
		{name: "confirmed", state: StatusConfirmed},
		{name: "failed", state: StatusFailed, reason: "quota exceeded"},
		{name: "compensated", state: StatusCompensated},
	}

	statuses := make([]KRSStatus, 0, len(tests))
	for _, tt := range tests {
		statuses = append(statuses, KRSStatus{
			ID:     tt.name,
			NIM:    "nim-1",
			State:  tt.state,
			Reason: tt.reason,
		})
	}
	app := fiber.New()
	registerStatusRoute(app, NewMemoryStatusStore(statuses...))

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := requestStatus(t, app, tt.name, "nim-1")
			body, raw := decodeStatusResponse(t, resp)
			if resp.StatusCode != fiber.StatusOK {
				t.Fatalf("status code = %d, want %d", resp.StatusCode, fiber.StatusOK)
			}
			if !body.Success {
				t.Fatal("success = false, want true")
			}
			if body.Data == nil {
				t.Fatal("data = nil, want status")
			}
			if body.Data.ID != tt.name || body.Data.State != tt.state || body.Data.Reason != tt.reason {
				t.Errorf("data = %+v, want ID %q, state %q, reason %q", body.Data, tt.name, tt.state, tt.reason)
			}
			if strings.Contains(string(raw), "nim-1") {
				t.Error("response leaked NIM")
			}
		})
	}
}

func TestDummyStatusesSeedOnlyWhenEnabled(t *testing.T) {
	t.Setenv("SEED_DUMMY", "")
	store := newStatusStoreFromEnv()
	if _, err := store.GetStatus(context.Background(), "sub-001"); !errors.Is(err, ErrStatusNotFound) {
		t.Fatalf("default store error = %v, want %v", err, ErrStatusNotFound)
	}

	t.Setenv("SEED_DUMMY", "true")
	store = newStatusStoreFromEnv()
	tests := []struct {
		id     string
		nim    string
		state  StatusState
		reason string
	}{
		{id: "sub-001", nim: "434241001", state: StatusQueued},
		{id: "sub-002", nim: "434241001", state: StatusConfirmed},
		{id: "sub-003", nim: "434241002", state: StatusFailed, reason: "QUOTA_FULL"},
	}
	for _, tt := range tests {
		status, err := store.GetStatus(context.Background(), tt.id)
		if err != nil {
			t.Fatalf("GetStatus(%q) error = %v", tt.id, err)
		}
		if status.NIM != tt.nim || status.State != tt.state || status.Reason != tt.reason {
			t.Errorf("GetStatus(%q) = %+v, want NIM %q, state %q, reason %q", tt.id, status, tt.nim, tt.state, tt.reason)
		}
	}
}
