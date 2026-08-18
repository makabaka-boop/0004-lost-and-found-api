package model

import "time"

// NotificationType distinguishes the kinds of in-app notifications.
type NotificationType string

const (
	NotifyClaimSubmitted NotificationType = "CLAIM_SUBMITTED"
	NotifyClaimApproved  NotificationType = "CLAIM_APPROVED"
	NotifyClaimRejected  NotificationType = "CLAIM_REJECTED"
	NotifyClaimCancelled NotificationType = "CLAIM_CANCELLED"
	NotifyItemMatched    NotificationType = "ITEM_MATCHED"
	NotifyItemClosed     NotificationType = "ITEM_CLOSED"
)

// Notification is an in-app message pushed to a recipient user.
type Notification struct {
	ID        int64            `json:"id"`
	UserID    int64            `json:"user_id"`
	ItemID    *int64           `json:"item_id,omitempty"`
	Type      NotificationType `json:"type"`
	Title     string           `json:"title"`
	Body      string           `json:"body"`
	Read      bool             `json:"read"`
	CreatedAt time.Time        `json:"created_at"`
}

// OutboxStatus tracks the delivery state of an outbox message.
type OutboxStatus string

const (
	OutboxPending OutboxStatus = "PENDING"
	OutboxSent    OutboxStatus = "SENT"
	OutboxFailed  OutboxStatus = "FAILED"
)

// OutboxMessage is a durable event awaiting background delivery.
type OutboxMessage struct {
	ID        int64        `json:"id"`
	EventType string       `json:"event_type"`
	Payload   string       `json:"payload"`
	Status    OutboxStatus `json:"status"`
	Attempts  int          `json:"attempts"`
	CreatedAt time.Time    `json:"created_at"`
	SentAt    *time.Time   `json:"sent_at,omitempty"`
}

// ValidNotificationType reports whether t is a known notification type.
func ValidNotificationType(t NotificationType) bool {
	switch t {
	case NotifyClaimSubmitted, NotifyClaimApproved, NotifyClaimRejected,
		NotifyClaimCancelled, NotifyItemMatched, NotifyItemClosed:
		return true
	}
	return false
}

// ValidOutboxStatus reports whether s is a known outbox status.
func ValidOutboxStatus(s OutboxStatus) bool {
	switch s {
	case OutboxPending, OutboxSent, OutboxFailed:
		return true
	}
	return false
}
