package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"

	"github.com/gofiber/fiber/v2"
)

type StatusState string

const (
	StatusQueued      StatusState = "QUEUED"
	StatusProcessing  StatusState = "PROCESSING"
	StatusConfirmed   StatusState = "CONFIRMED"
	StatusFailed      StatusState = "FAILED"
	StatusCompensated StatusState = "COMPENSATED"
)

var ErrStatusNotFound = errors.New("KRS status not found")

type KRSStatus struct {
	ID     string      `json:"id"`
	NIM    string      `json:"-"`
	State  StatusState `json:"state"`
	Reason string      `json:"reason,omitempty"`
}

type StatusStore interface {
	GetStatus(ctx context.Context, id string) (KRSStatus, error)
}

type MemoryStatusStore struct {
	mu       sync.RWMutex
	statuses map[string]KRSStatus
}

func NewMemoryStatusStore(statuses ...KRSStatus) *MemoryStatusStore {
	store := &MemoryStatusStore{statuses: make(map[string]KRSStatus, len(statuses))}
	for _, status := range statuses {
		store.statuses[status.ID] = status
	}
	return store
}

func newStatusStoreFromEnv() StatusStore {
	if os.Getenv("SEED_DUMMY") != "true" {
		return NewMemoryStatusStore()
	}

	return NewMemoryStatusStore(
		KRSStatus{ID: "sub-001", NIM: "434241001", State: StatusQueued},
		KRSStatus{ID: "sub-002", NIM: "434241001", State: StatusConfirmed},
		KRSStatus{ID: "sub-003", NIM: "434241002", State: StatusFailed, Reason: "QUOTA_FULL"},
	)
}

func (s *MemoryStatusStore) GetStatus(ctx context.Context, id string) (KRSStatus, error) {
	if err := ctx.Err(); err != nil {
		return KRSStatus{}, err
	}

	s.mu.RLock()
	status, ok := s.statuses[id]
	s.mu.RUnlock()
	if !ok {
		return KRSStatus{}, ErrStatusNotFound
	}
	return status, nil
}

// nimFromRequest reads the prototype header, which is insecure because anyone can supply it.
func nimFromRequest(c *fiber.Ctx) string {
	return strings.TrimSpace(c.Get("X-NIM"))
}

func registerStatusRoute(app *fiber.App, store StatusStore) {
	app.Get("/api/v1/krs/status/:id", func(c *fiber.Ctx) error {
		nim := nimFromRequest(c)
		if nim == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"success": false,
				"message": "NIM header is required",
				"data":    nil,
			})
		}

		status, err := store.GetStatus(c.UserContext(), c.Params("id"))
		if errors.Is(err, ErrStatusNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"success": false,
				"message": "KRS status not found",
				"data":    nil,
			})
		}
		if err != nil {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"success": false,
				"message": "KRS status service unavailable",
				"data":    nil,
			})
		}
		if status.NIM != nim {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"success": false,
				"message": "KRS status not found",
				"data":    nil,
			})
		}

		return c.Status(fiber.StatusOK).JSON(fiber.Map{
			"success": true,
			"message": "KRS status retrieved",
			"data":    status,
		})
	})
}
