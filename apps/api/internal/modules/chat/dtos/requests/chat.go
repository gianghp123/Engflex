package requests

type SendChatMessage struct {
	Body string `json:"body" binding:"required,min=1,max=2000"`
}

type ListChatMessages struct {
	// Before pages backwards from this RFC3339 timestamp. Empty means the
	// newest page.
	Before string `form:"before" binding:"omitempty"`
	Limit  int    `form:"limit" binding:"omitempty,min=1,max=100"`
}
