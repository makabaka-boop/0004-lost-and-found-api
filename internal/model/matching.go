package model

// MatchSuggestion pairs an item with a similar opposite-type item found nearby.
type MatchSuggestion struct {
	MatchedID int64    `json:"matched_id"`
	RecordNo  string   `json:"record_no"`
	Type      ItemType `json:"type"`
	Title     string   `json:"title"`
	Category  string   `json:"category"`
	Location  string   `json:"location"`
	Score     float64  `json:"score"`
}
