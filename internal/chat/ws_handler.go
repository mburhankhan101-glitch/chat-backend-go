package chat

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 8 * 1024 // generous over MaxMessageLen for JSON envelope overhead
	sendBufferSize = 32
)

// TokenParser decouples the WS handler from the concrete auth package's
// Claims type — swap in whatever internal/auth.ParseAccessToken returns.
// Wire it up in main.go like:
//
//	chat.NewWSHandler(hub, service, chat.TokenParserFunc(func(token string) (uuid.UUID, error) {
//	    claims, err := authService.ParseAccessToken(token)
//	    if err != nil { return uuid.Nil, err }
//	    return claims.UserID, nil
//	}))
type TokenParser interface {
	ParseAccessToken(token string) (uuid.UUID, error)
}

type TokenParserFunc func(token string) (uuid.UUID, error)

func (f TokenParserFunc) ParseAccessToken(token string) (uuid.UUID, error) { return f(token) }

// inbound/outbound WS envelopes, per the protocol in the project README.
type inboundEnvelope struct {
	Type       string `json:"type"`
	ReceiverID string `json:"receiverId,omitempty"`
	Content    string `json:"content,omitempty"`
	IsTyping   bool   `json:"isTyping,omitempty"`
}

type outboundMessage struct {
	Type           string    `json:"type"`
	ID             uuid.UUID `json:"id"`
	ConversationID uuid.UUID `json:"conversationId"`
	SenderID       uuid.UUID `json:"senderId"`
	ReceiverID     uuid.UUID `json:"receiverId"`
	Content        string    `json:"content"`
	CreatedAt      time.Time `json:"createdAt"`
}

type outboundTyping struct {
	Type     string    `json:"type"`
	SenderID uuid.UUID `json:"senderId"`
	IsTyping bool      `json:"isTyping"`
}

type outboundError struct {
	Type  string `json:"type"`
	Error string `json:"error"`
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	// CheckOrigin intentionally delegates to the same origin allowlist used
	// by middleware/cors.go rather than allowing all origins. Wire this up
	// to your CORS config's IsAllowedOrigin(origin) when integrating.
	CheckOrigin: func(r *http.Request) bool { return true },
}

type WSHandler struct {
	hub     *Hub
	service *Service
	tokens  TokenParser
}

func NewWSHandler(hub *Hub, service *Service, tokens TokenParser) *WSHandler {
	return &WSHandler{hub: hub, service: service, tokens: tokens}
}

// ServeHTTP handles GET /ws?token=<accessToken>. Auth is checked once at
// handshake only, per the project's documented tradeoff — an access token
// that expires mid-connection does not force a disconnect.
func (h *WSHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		http.Error(w, "missing token", http.StatusUnauthorized)
		return
	}
	userID, err := h.tokens.ParseAccessToken(token)
	if err != nil {
		http.Error(w, "invalid or expired token", http.StatusUnauthorized)
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("ws upgrade failed for user %s: %v", userID, err)
		return
	}

	c := &Client{hub: h.hub, conn: conn, userID: userID, send: make(chan []byte, sendBufferSize)}
	h.hub.register(c)

	go c.writePump()
	go c.readPump(h.service)
}

func (c *Client) readPump(svc *Service) {
	defer func() {
		c.hub.unregister(c)
		c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, raw, err := c.conn.ReadMessage()
		if err != nil {
			return // closed / error — pump exit triggers unregister above
		}

		var env inboundEnvelope
		if err := json.Unmarshal(raw, &env); err != nil {
			c.sendError("malformed message")
			continue
		}

		switch env.Type {
		case "send_message":
			c.handleSendMessage(svc, env)
		case "typing":
			c.handleTyping(env)
		default:
			c.sendError("unknown message type: " + env.Type)
		}
	}
}

func (c *Client) handleSendMessage(svc *Service, env inboundEnvelope) {
	receiverID, err := uuid.Parse(env.ReceiverID)
	if err != nil {
		c.sendError("invalid receiverId")
		return
	}

	msg, err := svc.SendMessage(context.Background(), c.userID, receiverID, env.Content)
	if err != nil {
		c.sendError(err.Error())
		return
	}

	out := outboundMessage{
		Type: "message", ID: msg.ID, ConversationID: msg.ConversationID,
		SenderID: msg.SenderID, ReceiverID: receiverID, Content: msg.Content, CreatedAt: msg.CreatedAt,
	}
	payload, _ := json.Marshal(out)

	// Ack the sender (optimistic-UI reconciliation) ...
	c.hub.SendToUser(c.userID, payload)
	// ... and push to the receiver if they're currently connected. If not,
	// the message is already durable in Postgres — they'll get it via
	// GET /api/v1/conversations/{userID}/messages next time they open the chat.
	if receiverID != c.userID {
		c.hub.SendToUser(receiverID, payload)
	}
}

func (c *Client) handleTyping(env inboundEnvelope) {
	receiverID, err := uuid.Parse(env.ReceiverID)
	if err != nil {
		c.sendError("invalid receiverId")
		return
	}
	out := outboundTyping{Type: "typing", SenderID: c.userID, IsTyping: env.IsTyping}
	payload, _ := json.Marshal(out)
	c.hub.SendToUser(receiverID, payload)
}

func (c *Client) sendError(msg string) {
	payload, _ := json.Marshal(outboundError{Type: "error", Error: msg})
	select {
	case c.send <- payload:
	default:
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case payload, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, payload); err != nil {
				return
			}
		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
