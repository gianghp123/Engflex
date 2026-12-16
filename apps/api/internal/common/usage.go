package common

// UsageItem is one dependent-row count shown to an admin before a delete —
// "3 bookmarks", "12 comments" — so a destructive action is never a
// surprise. A zero count is still included: its absence would read as "not
// checked" rather than "checked, none found".
type UsageItem struct {
	Label string `json:"label"`
	Count int64  `json:"count"`
}
