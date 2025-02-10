package realtime

import (
    "context"
    "encoding/json"
    "sync"
    "time"

    "github.com/gorilla/websocket"
    "github.com/company/oauth2-module/oauth2/storage"
)

// RevocationEvent represents a token revocation event
type RevocationEvent struct {
    TokenID    string    `json:"token_id"`
    UserID     string    `json:"user_id"`
    ClientID   string    `json:"client_id"`
    RevokedAt  time.Time `json:"revoked_at"`
    Reason     string    `json:"reason"`
}

// RevocationHub manages WebSocket connections and broadcasts revocation events
type RevocationHub struct {
    // Registered clients
    clients map[*Client]bool

    // Channel for broadcasting messages
    broadcast chan *RevocationEvent

    // Channel for registering clients
    register chan *Client

    // Channel for unregistering clients
    unregister chan *Client

    // Storage interface
    store storage.Storage

    // Mutex for thread-safe operations
    mu sync.RWMutex
}

// Client represents a connected WebSocket client
type Client struct {
    hub  *RevocationHub
    conn *websocket.Conn
    send chan *RevocationEvent

    // Client filters
    userID   string
    clientID string
}

// NewRevocationHub creates a new RevocationHub
func NewRevocationHub(store storage.Storage) *RevocationHub {
    return &RevocationHub{
        clients:    make(map[*Client]bool),
        broadcast:  make(chan *RevocationEvent),
        register:   make(chan *Client),
        unregister: make(chan *Client),
        store:      store,
    }
}

// Run starts the RevocationHub
func (h *RevocationHub) Run(ctx context.Context) {
    for {
        select {
        case <-ctx.Done():
            return

        case client := <-h.register:
            h.mu.Lock()
            h.clients[client] = true
            h.mu.Unlock()

        case client := <-h.unregister:
            h.mu.Lock()
            if _, ok := h.clients[client]; ok {
                delete(h.clients, client)
                close(client.send)
            }
            h.mu.Unlock()

        case event := <-h.broadcast:
            h.mu.RLock()
            for client := range h.clients {
                if h.shouldSendToClient(client, event) {
                    select {
                    case client.send <- event:
                    default:
                        close(client.send)
                        delete(h.clients, client)
                    }
                }
            }
            h.mu.RUnlock()
        }
    }
}

// shouldSendToClient checks if the event should be sent to the client based on filters
func (h *RevocationHub) shouldSendToClient(client *Client, event *RevocationEvent) bool {
    if client.userID != "" && client.userID != event.UserID {
        return false
    }
    if client.clientID != "" && client.clientID != event.ClientID {
        return false
    }
    return true
}

// BroadcastRevocation broadcasts a revocation event
func (h *RevocationHub) BroadcastRevocation(event *RevocationEvent) {
    h.broadcast <- event
}

// ServeWS handles WebSocket connections
func (h *RevocationHub) ServeWS(w http.ResponseWriter, r *http.Request) {
    upgrader := websocket.Upgrader{
        ReadBufferSize:  1024,
        WriteBufferSize: 1024,
        CheckOrigin: func(r *http.Request) bool {
            // TODO: Implement proper origin checking
            return true
        },
    }

    conn, err := upgrader.Upgrade(w, r, nil)
    if err != nil {
        return
    }

    // Extract filters from query parameters
    userID := r.URL.Query().Get("user_id")
    clientID := r.URL.Query().Get("client_id")

    client := &Client{
        hub:      h,
        conn:     conn,
        send:     make(chan *RevocationEvent, 256),
        userID:   userID,
        clientID: clientID,
    }

    h.register <- client

    // Start client routines
    go client.writePump()
    go client.readPump()
}

// writePump pumps messages from the hub to the WebSocket connection
func (c *Client) writePump() {
    ticker := time.NewTicker(time.Second * 30)
    defer func() {
        ticker.Stop()
        c.conn.Close()
    }()

    for {
        select {
        case event, ok := <-c.send:
            if !ok {
                c.conn.WriteMessage(websocket.CloseMessage, []byte{})
                return
            }

            w, err := c.conn.NextWriter(websocket.TextMessage)
            if err != nil {
                return
            }

            json.NewEncoder(w).Encode(event)
            w.Close()

        case <-ticker.C:
            if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
                return
            }
        }
    }
}

// readPump pumps messages from the WebSocket connection to the hub
func (c *Client) readPump() {
    defer func() {
        c.hub.unregister <- c
        c.conn.Close()
    }()

    c.conn.SetReadLimit(512) // Small limit since we only expect pong messages
    c.conn.SetReadDeadline(time.Now().Add(time.Second * 60))
    c.conn.SetPongHandler(func(string) error {
        c.conn.SetReadDeadline(time.Now().Add(time.Second * 60))
        return nil
    })

    for {
        _, _, err := c.conn.ReadMessage()
        if err != nil {
            if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
                // Log unexpected close error
            }
            break
        }
    }
}

// Example usage in token revocation:
//
// func (s *Service) RevokeToken(ctx context.Context, tokenID string, reason string) error {
//     if err := s.store.RevokeToken(ctx, tokenID); err != nil {
//         return err
//     }
//
//     token, err := s.store.GetToken(ctx, tokenID)
//     if err != nil {
//         return err
//     }
//
//     s.hub.BroadcastRevocation(&RevocationEvent{
//         TokenID:    tokenID,
//         UserID:     token.UserID,
//         ClientID:   token.ClientID,
//         RevokedAt:  time.Now(),
//         Reason:     reason,
//     })
//
//     return nil
// }