package chat

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrConversationNotFound = errors.New("conversation not found")

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// orderedPair returns (a, b) with the lexicographically smaller UUID string
// first. This MUST be the only place conversation participant order is
// decided — every query below relies on it, per the app-level ordering
// decision in migrations/0002_chat.sql (no DB CHECK constraint).
func orderedPair(x, y uuid.UUID) (uuid.UUID, uuid.UUID) {
	if x.String() <= y.String() {
		return x, y
	}
	return y, x
}

// GetOrCreateConversation returns the conversation id for (userA, userB),
// creating the row if it doesn't exist yet. Safe under concurrent calls via
// ON CONFLICT DO NOTHING + a follow-up SELECT.
func (r *Repository) GetOrCreateConversation(ctx context.Context, userA, userB uuid.UUID) (uuid.UUID, error) {
	a, b := orderedPair(userA, userB)

	var id uuid.UUID
	err := r.pool.QueryRow(ctx, `
		INSERT INTO conversations (user_a_id, user_b_id)
		VALUES ($1, $2)
		ON CONFLICT (user_a_id, user_b_id) DO NOTHING
		RETURNING id
	`, a, b).Scan(&id)

	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("insert conversation: %w", err)
	}

	// Row already existed (ON CONFLICT hit) — fetch it.
	err = r.pool.QueryRow(ctx, `
		SELECT id FROM conversations WHERE user_a_id = $1 AND user_b_id = $2
	`, a, b).Scan(&id)
	if err != nil {
		return uuid.Nil, fmt.Errorf("select conversation: %w", err)
	}
	return id, nil
}

// InsertMessage persists a message and returns it with server-assigned
// id/createdAt.
func (r *Repository) InsertMessage(ctx context.Context, conversationID, senderID uuid.UUID, content string) (Message, error) {
	var m Message
	m.ConversationID = conversationID
	m.SenderID = senderID
	m.Content = content

	err := r.pool.QueryRow(ctx, `
		INSERT INTO messages (conversation_id, sender_id, content)
		VALUES ($1, $2, $3)
		RETURNING id, created_at
	`, conversationID, senderID, content).Scan(&m.ID, &m.CreatedAt)
	if err != nil {
		return Message{}, fmt.Errorf("insert message: %w", err)
	}
	return m, nil
}

// GetMessages returns up to `limit` messages in conversationID older than
// `before` (or the newest ones if before is nil), newest-first. The caller
// (service layer) is responsible for verifying the requester is a
// participant of the conversation before calling this.
func (r *Repository) GetMessages(ctx context.Context, conversationID uuid.UUID, before *time.Time, limit int) ([]Message, error) {
	var rows pgx.Rows
	var err error

	if before != nil {
		rows, err = r.pool.Query(ctx, `
			SELECT id, conversation_id, sender_id, content, created_at
			FROM messages
			WHERE conversation_id = $1 AND created_at < $2
			ORDER BY created_at DESC
			LIMIT $3
		`, conversationID, *before, limit)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT id, conversation_id, sender_id, content, created_at
			FROM messages
			WHERE conversation_id = $1
			ORDER BY created_at DESC
			LIMIT $2
		`, conversationID, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("query messages: %w", err)
	}
	defer rows.Close()

	var out []Message
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.ID, &m.ConversationID, &m.SenderID, &m.Content, &m.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan message: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetConversationParticipants returns the two user ids for a conversation,
// used by the service layer to authorize access and to figure out
// receiverId for WS routing.
func (r *Repository) GetConversationParticipants(ctx context.Context, conversationID uuid.UUID) (uuid.UUID, uuid.UUID, error) {
	var a, b uuid.UUID
	err := r.pool.QueryRow(ctx, `
		SELECT user_a_id, user_b_id FROM conversations WHERE id = $1
	`, conversationID).Scan(&a, &b)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, uuid.Nil, ErrConversationNotFound
	}
	if err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("select conversation participants: %w", err)
	}
	return a, b, nil
}

// GetConversationsForUser lists every conversation userID participates in,
// with the other user's public info and a preview of the latest message,
// newest conversation activity first. Conversations with no messages yet
// are still included (LastMessage/LastMessageAt will be nil).
func (r *Repository) GetConversationsForUser(ctx context.Context, userID uuid.UUID) ([]ConversationSummary, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT
			c.id,
			u.id,
			u.email,
			u.display_name,
			lm.content,
			lm.created_at
		FROM conversations c
		JOIN users u
			ON u.id = CASE WHEN c.user_a_id = $1 THEN c.user_b_id ELSE c.user_a_id END
		LEFT JOIN LATERAL (
			SELECT content, created_at
			FROM messages m
			WHERE m.conversation_id = c.id
			ORDER BY m.created_at DESC
			LIMIT 1
		) lm ON TRUE
		WHERE c.user_a_id = $1 OR c.user_b_id = $1
		ORDER BY lm.created_at DESC NULLS LAST, c.created_at DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("query conversations: %w", err)
	}
	defer rows.Close()

	var out []ConversationSummary
	for rows.Next() {
		var s ConversationSummary
		if err := rows.Scan(
			&s.ConversationID, &s.OtherUserID, &s.OtherEmail, &s.OtherDisplayName,
			&s.LastMessage, &s.LastMessageAt,
		); err != nil {
			return nil, fmt.Errorf("scan conversation summary: %w", err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
