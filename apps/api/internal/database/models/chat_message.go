package models

import (
	"time"

	"gorm.io/gorm"
)

// GlobalChatRoom is the only room that exists today. The column is there so
// adding more later is a code change rather than a migration.
const GlobalChatRoom = "global"

// ChatMessage is one line in a community room, stored before it is
// broadcast so every delivered message carries a durable id.
type ChatMessage struct {
	ID        string         `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Room      string         `gorm:"type:text;not null;default:global" json:"room"`
	UserID    string         `gorm:"type:text;not null" json:"userId"`
	Body      string         `gorm:"type:text;not null" json:"body"`
	CreatedAt time.Time      `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt time.Time      `gorm:"autoUpdateTime" json:"updatedAt"`
	DeletedAt gorm.DeletedAt `json:"-"`
}

func (ChatMessage) TableName() string { return "chat_messages" }
