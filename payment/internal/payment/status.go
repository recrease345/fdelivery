package payment

import (
	"fmt"
	"time"
)

type Status string

type InvalidTransition struct {
	From, To Status
}

func (e *InvalidTransition) Error() string {
	return fmt.Sprintf("invalid transition from '%s' to '%s'", e.From, e.To)
}

const (
	StatusPending   Status = "pending"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
)

func (c *Charge) transitTo(to Status, now time.Time) error {
	if !canTransitionTo(c.status, to) {
		return &InvalidTransition{From: c.status, To: to}
	}

	if now.IsZero() {
		return ErrInvalidTime
	}

	c.status = to
	c.updatedAt = now
	return nil
}

func canTransitionTo(from, to Status) bool {
	switch from {
	case StatusPending:
		return to == StatusSucceeded || to == StatusFailed
	default:
		return false
	}
}
