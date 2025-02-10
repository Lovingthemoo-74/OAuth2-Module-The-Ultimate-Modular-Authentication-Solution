package realtime

import (
    "context"
    "encoding/json"
    "fmt"
    "net/url"
    "sync"
    "time"

    "github.com/gorilla/websocket"
)

// RevocationClient handles WebSocket connection to the revocation service
type RevocationClient struct {
    // Connection URL
    url string

    // Optional filters
    userID   string
    clientID string

    // WebSocket connection
    conn *websocket.Conn

    // Channel for receiving revocation events
    Events chan *RevocationEvent

    // Channel for receiving errors
    Errors chan error

    // Connection state
    connected bool
    mu        sync.RWMutex

    // Reconnection settings
    reconnectDelay  time.Duration
    maxRetries      int
    currentRetries  int
    reconnectPaused bool

    // Close signal
    done chan struct{}
}

// ClientOption represents a configuration option for RevocationClient
type ClientOption func(*RevocationClient)

// WithUserFilter adds a user ID filter
func WithUserFilter(userID string) ClientOption {
    return func(c *RevocationClient) {
        c.userID = userID
    }
}

// WithClientFilter adds a client ID filter
func WithClientFilter(clientID string) ClientOption {
    return func(c *RevocationClient) {
        c.clientID = clientID
    }
}

// WithReconnectDelay sets the delay between reconnection attempts
func WithReconnectDelay(delay time.Duration) ClientOption {
    return func(c *RevocationClient) {
        c.reconnectDelay = delay
    }
}

// WithMaxRetries sets the maximum number of reconnection attempts
func WithMaxRetries(retries int) ClientOption {
    return func(c *RevocationClient) {
        c.maxRetries = retries
    }
}

// NewRevocationClient creates a new revocation client
func NewRevocationClient(baseURL string, opts ...ClientOption) *RevocationClient {
    client := &RevocationClient{
        url:            baseURL,
        Events:         make(chan *RevocationEvent, 100),
        Errors:         make(chan error, 100),
        done:           make(chan struct{}),
        reconnectDelay: 5 * time.Second,
        maxRetries:     5,
    }

    for _, opt := range opts {
        opt(client)
    }

    return client
}

// Connect establishes a WebSocket connection
func (c *RevocationClient) Connect(ctx context.Context) error {
    c.mu.Lock()
    if c.connected {
        c.mu.Unlock()
        return nil
    }
    c.mu.Unlock()

    u, err := url.Parse(c.url)
    if err != nil {
        return fmt.Errorf("invalid URL: %w", err)
    }

    // Add filters to URL if present
    q := u.Query()
    if c.userID != "" {
        q.Set("user_id", c.userID)
    }
    if c.clientID != "" {
        q.Set("client_id", c.clientID)
    }
    u.RawQuery = q.Encode()

    conn, _, err := websocket.DefaultDialer.DialContext(ctx, u.String(), nil)
    if err != nil {
        return fmt.Errorf("websocket connection failed: %w", err)
    }

    c.mu.Lock()
    c.conn = conn
    c.connected = true
    c.currentRetries = 0
    c.mu.Unlock()

    // Start message handling
    go c.handleMessages()

    return nil
}

// handleMessages processes incoming WebSocket messages
func (c *RevocationClient) handleMessages() {
    defer func() {
        c.mu.Lock()
        c.connected = false
        if c.conn != nil {
            c.conn.Close()
        }
        c.mu.Unlock()

        // Attempt reconnection if not explicitly closed
        select {
        case <-c.done:
            return
        default:
            c.reconnect()
        }
    }()

    for {
        _, message, err := c.conn.ReadMessage()
        if err != nil {
            select {
            case <-c.done:
                return
            default:
                c.Errors <- fmt.Errorf("read error: %w", err)
                return
            }
        }

        var event RevocationEvent
        if err := json.Unmarshal(message, &event); err != nil {
            c.Errors <- fmt.Errorf("invalid message format: %w", err)
            continue
        }

        select {
        case c.Events <- &event:
        default:
            c.Errors <- fmt.Errorf("event buffer full, dropping event")
        }
    }
}

// reconnect attempts to reestablish the WebSocket connection
func (c *RevocationClient) reconnect() {
    c.mu.Lock()
    if c.reconnectPaused || c.currentRetries >= c.maxRetries {
        c.mu.Unlock()
        return
    }
    c.currentRetries++
    c.mu.Unlock()

    time.Sleep(c.reconnectDelay)

    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()

    if err := c.Connect(ctx); err != nil {
        c.Errors <- fmt.Errorf("reconnection failed: %w", err)
    }
}

// Close closes the WebSocket connection
func (c *RevocationClient) Close() error {
    c.mu.Lock()
    defer c.mu.Unlock()

    select {
    case <-c.done:
        return nil
    default:
        close(c.done)
    }

    if c.conn != nil {
        return c.conn.Close()
    }

    return nil
}

// Example usage:
//
// func main() {
//     client := NewRevocationClient("wss://api.example.com/revocations",
//         WithUserFilter("user123"),
//         WithReconnectDelay(3 * time.Second),
//         WithMaxRetries(3),
//     )
//
//     ctx := context.Background()
//     if err := client.Connect(ctx); err != nil {
//         log.Fatal(err)
//     }
//     defer client.Close()
//
//     for {
//         select {
//         case event := <-client.Events:
//             fmt.Printf("Token revoked: %s\n", event.TokenID)
//         case err := <-client.Errors:
//             fmt.Printf("Error: %v\n", err)
//         case <-ctx.Done():
//             return
//         }
//     }
// }