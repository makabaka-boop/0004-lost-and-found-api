package model

// StatsBucket is a single aggregation group for statistics outputs.
type StatsBucket struct {
	Key   string `json:"key"`
	Count int64  `json:"count"`
}

// ItemStats aggregates item counts across several dimensions.
type ItemStats struct {
	Total      int64         `json:"total"`
	ByType     []StatsBucket `json:"by_type"`
	ByCategory []StatsBucket `json:"by_category"`
	ByStatus   []StatsBucket `json:"by_status"`
	ByDay      []DayBucket   `json:"by_day"`
}

// DayBucket is a daily time-series count.
type DayBucket struct {
	Day   string `json:"day"`
	Count int64  `json:"count"`
}
