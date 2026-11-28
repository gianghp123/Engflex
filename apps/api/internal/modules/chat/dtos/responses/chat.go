package responses

import "time"

// ChatMessage is one line in the room. The shape is shared with the SSE
// frames so the client renders history and live messages through one path.
type ChatMessage struct {
	ID        string      `json:"id"`
	UserID    string      `json:"userId"`
	Body      string      `json:"body"`
	Author    *ChatAuthor `json:"author,omitempty"`
	CreatedAt time.Time   `json:"createdAt"`
}

// ChatAuthor is display-only, resolved from Clerk at read time; nil when
// the lookup failed, which the client renders as a fallback.
type ChatAuthor struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatarUrl,omitempty"`
}
