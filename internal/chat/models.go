package chat

import (
	"time"

	"github.com/google/uuid"
)

// Message mirrors the `messages` table (0002_chat.sql).
type Message struct {
	ID             uuid.UUID `json:"id"`
	ConversationID uuid.UUID `json:"conversationId"`
	SenderID       uuid.UUID `json:"senderId"`
	ReceiverID     uuid.UUID `json:"receiverId"`
	Content        string    `json:"content"`
	CreatedAt      time.Time `json:"createdAt"`
}

// ConversationSummary is what GET /api/v1/conversations returns: the other
// participant's public info plus a preview of the most recent message.
type ConversationSummary struct {
	ConversationID   uuid.UUID  `json:"conversationId"`
	OtherUserID      uuid.UUID  `json:"otherUserId"`
	OtherEmail       string     `json:"otherEmail"`
	OtherDisplayName *string    `json:"otherDisplayName"`
	LastMessage      *string    `json:"lastMessage"`
	LastMessageAt    *time.Time `json:"lastMessageAt"`
}

// PublicUser is the shape returned by GET /api/v1/users (contact list).
type PublicUser struct {
	ID          uuid.UUID `json:"id"`
	Email       string    `json:"email"`
	DisplayName *string   `json:"displayName"`
}

const (
	MinMessageLen = 1
	MaxMessageLen = 4000

	DefaultHistoryLimit = 50
	MaxHistoryLimit     = 100
)
