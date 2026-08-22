package chat

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

var (
	ErrInvalidContent    = errors.New("message content must be 1-4000 characters")
	ErrCannotMessageSelf = errors.New("cannot send a message to yourself")
	ErrNotParticipant    = errors.New("not a participant in this conversation")
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// SendMessage validates content, resolves/creates the conversation, and
// persists the message. Returns the fully-populated Message (with server
// id/createdAt) so the caller can both ack the sender and push to the
// receiver.
func (s *Service) SendMessage(ctx context.Context, senderID, receiverID uuid.UUID, content string) (Message, error) {
	trimmed := strings.TrimSpace(content)
	if utf8.RuneCountInString(trimmed) < MinMessageLen || utf8.RuneCountInString(trimmed) > MaxMessageLen {
		return Message{}, ErrInvalidContent
	}
	if senderID == receiverID {
		return Message{}, ErrCannotMessageSelf
	}

	convID, err := s.repo.GetOrCreateConversation(ctx, senderID, receiverID)
	if err != nil {
		return Message{}, fmt.Errorf("get or create conversation: %w", err)
	}

	m, err := s.repo.InsertMessage(ctx, convID, senderID, trimmed)
	if err != nil {
		return Message{}, fmt.Errorf("insert message: %w", err)
	}
	m.ReceiverID = receiverID
	return m, nil
}

// GetHistory returns paginated message history between userID and
// otherUserID. It looks up the conversation by the ordered pair rather than
// trusting a client-supplied conversation id, so there's no separate
// "is this my conversation" check needed — if it doesn't exist yet, history
// is simply empty.
func (s *Service) GetHistory(ctx context.Context, userID, otherUserID uuid.UUID, before *time.Time, limit int) ([]Message, error) {
	if limit <= 0 {
		limit = DefaultHistoryLimit
	}
	if limit > MaxHistoryLimit {
		limit = MaxHistoryLimit
	}

	convID, err := s.repo.GetOrCreateConversation(ctx, userID, otherUserID)
	if err != nil {
		return nil, fmt.Errorf("resolve conversation: %w", err)
	}

	msgs, err := s.repo.GetMessages(ctx, convID, before, limit)
	if err != nil {
		return nil, fmt.Errorf("get messages: %w", err)
	}
	return msgs, nil
}

func (s *Service) ListConversations(ctx context.Context, userID uuid.UUID) ([]ConversationSummary, error) {
	return s.repo.GetConversationsForUser(ctx, userID)
}

// VerifyParticipant is used by the WS handler when routing a delivered
// message: confirms userID actually belongs to conversationID before
// trusting client-supplied ids for anything sensitive.
func (s *Service) VerifyParticipant(ctx context.Context, conversationID, userID uuid.UUID) error {
	a, b, err := s.repo.GetConversationParticipants(ctx, conversationID)
	if err != nil {
		return err
	}
	if userID != a && userID != b {
		return ErrNotParticipant
	}
	return nil
}
