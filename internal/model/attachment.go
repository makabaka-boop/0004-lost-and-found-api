package model

import "time"

// Attachment is a stored image (or general file) reference tied to an item.
type Attachment struct {
	ID        int64     `json:"id"`
	ItemID    int64     `json:"item_id"`
	ObjectKey string    `json:"object_key"`
	URL       string    `json:"url"`
	MimeType  string    `json:"mime_type"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
}

// ClaimMaterial is a supplementary piece of evidence attached to a claim.
type ClaimMaterial struct {
	ID        int64     `json:"id"`
	ClaimID   int64     `json:"claim_id"`
	Content   string    `json:"content"`
	ObjectKey string    `json:"object_key,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}
