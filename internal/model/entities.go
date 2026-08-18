package model

import "time"

// User is a platform participant (administrator or regular user).
type User struct {
	ID           int64     `json:"id"`
	Phone        *string   `json:"phone,omitempty"`
	Email        *string   `json:"email,omitempty"`
	Role         UserRole  `json:"role"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

// Item is a lost (寻物) or found (招领) record.
type Item struct {
	ID          int64      `json:"id"`
	RecordNo    string     `json:"record_no"`
	Type        ItemType   `json:"type"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Category    string     `json:"category"`
	Location    string     `json:"location"`
	EventTime   time.Time  `json:"event_time"`
	Contact     string     `json:"contact"`
	Status      ItemStatus `json:"status"`
	PublisherID int64      `json:"publisher_id"`
	ImageURL    *string    `json:"image_url,omitempty"`
	Version     int32      `json:"version"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// ClaimApplication is a request to claim an item.
type ClaimApplication struct {
	ID            int64       `json:"id"`
	ItemID        int64       `json:"item_id"`
	ApplicantID   int64       `json:"applicant_id"`
	Contact       string      `json:"contact"`
	Description   string      `json:"description"`
	Status        ClaimStatus `json:"status"`
	ReviewComment *string     `json:"review_comment,omitempty"`
	ReviewedBy    *int64      `json:"reviewed_by,omitempty"`
	ReviewedAt    *time.Time  `json:"reviewed_at,omitempty"`
	CreatedAt     time.Time   `json:"created_at"`
	UpdatedAt     time.Time   `json:"updated_at"`
}

// StatusChangeLog records every attempted item status transition.
type StatusChangeLog struct {
	ID           int64      `json:"id"`
	ItemID       int64      `json:"item_id"`
	FromStatus   ItemStatus `json:"from_status"`
	ToStatus     ItemStatus `json:"to_status"`
	OperatorID   int64      `json:"operator_id"`
	OperatorRole UserRole   `json:"operator_role"`
	Reason       *string    `json:"reason,omitempty"`
	Result       LogResult  `json:"result"`
	CreatedAt    time.Time  `json:"created_at"`
}
