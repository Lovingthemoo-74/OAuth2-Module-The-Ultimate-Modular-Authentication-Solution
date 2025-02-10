package batch

import (
    "context"
    "encoding/json"
    "fmt"
    "sync"
    "time"
)

// BatchRequest represents a single request in a batch
type BatchRequest struct {
    ID      string          `json:"id"`
    Method  string          `json:"method"`
    Path    string          `json:"path"`
    Body    json.RawMessage `json:"body,omitempty"`
    Headers map[string]string `json:"headers,omitempty"`
}

// BatchResponse represents a single response in a batch
type BatchResponse struct {
    ID      string          `json:"id"`
    Status  int             `json:"status"`
    Body    json.RawMessage `json:"body,omitempty"`
    Headers map[string]string `json:"headers,omitempty"`
    Error   string          `json:"error,omitempty"`
}

// RequestHandler processes a single request
type RequestHandler func(context.Context, *BatchRequest) (*BatchResponse, error)

// BatchConfig holds configuration for the batcher
type BatchConfig struct {
    MaxBatchSize    int
    BatchTimeout    time.Duration
    MaxConcurrent   int
    RequestTimeout  time.Duration
}

// DefaultConfig returns default batch configuration
func DefaultConfig() BatchConfig {
    return BatchConfig{
        MaxBatchSize:    100,
        BatchTimeout:    100 * time.Millisecond,
        MaxConcurrent:   10,
        RequestTimeout:  5 * time.Second,
    }
}

// Batcher handles request batching
type Batcher struct {
    config     BatchConfig
    handler    RequestHandler
    queue      chan *batchItem
    batches    sync.Map
    shutdown   chan struct{}
    wg         sync.WaitGroup
}

type batchItem struct {
    request  *BatchRequest
    response chan *BatchResponse
    err      chan error
}

// NewBatcher creates a new request batcher
func NewBatcher(config BatchConfig, handler RequestHandler) *Batcher {
    b := &Batcher{
        config:   config,
        handler:  handler,
        queue:    make(chan *batchItem, config.MaxBatchSize),
        shutdown: make(chan struct{}),
    }

    // Start batch processors
    for i := 0; i < config.MaxConcurrent; i++ {
        b.wg.Add(1)
        go b.processBatches()
    }

    return b
}

// Submit adds a request to the batch queue
func (b *Batcher) Submit(ctx context.Context, req *BatchRequest) (*BatchResponse, error) {
    item := &batchItem{
        request:  req,
        response: make(chan *BatchResponse, 1),
        err:      make(chan error, 1),
    }

    // Try to submit to queue with timeout
    select {
    case b.queue <- item:
    case <-ctx.Done():
        return nil, ctx.Err()
    case <-b.shutdown:
        return nil, fmt.Errorf("batcher is shutting down")
    }

    // Wait for response with timeout
    select {
    case resp := <-item.response:
        return resp, nil
    case err := <-item.err:
        return nil, err
    case <-ctx.Done():
        return nil, ctx.Err()
    }
}

// processBatches processes batches of requests
func (b *Batcher) processBatches() {
    defer b.wg.Done()

    for {
        select {
        case <-b.shutdown:
            return
        default:
            b.processBatch()
        }
    }
}

// processBatch processes a single batch of requests
func (b *Batcher) processBatch() {
    batch := make([]*batchItem, 0, b.config.MaxBatchSize)
    timer := time.NewTimer(b.config.BatchTimeout)
    defer timer.Stop()

    // Collect requests for the batch
    for {
        select {
        case item := <-b.queue:
            batch = append(batch, item)
            if len(batch) >= b.config.MaxBatchSize {
                b.executeBatch(batch)
                return
            }
        case <-timer.C:
            if len(batch) > 0 {
                b.executeBatch(batch)
            }
            return
        case <-b.shutdown:
            if len(batch) > 0 {
                b.executeBatch(batch)
            }
            return
        }
    }
}

// executeBatch executes a batch of requests
func (b *Batcher) executeBatch(batch []*batchItem) {
    ctx, cancel := context.WithTimeout(context.Background(), b.config.RequestTimeout)
    defer cancel()

    // Process requests concurrently
    var wg sync.WaitGroup
    for _, item := range batch {
        wg.Add(1)
        go func(item *batchItem) {
            defer wg.Done()
            resp, err := b.handler(ctx, item.request)
            if err != nil {
                item.err <- err
                return
            }
            item.response <- resp
        }(item)
    }

    wg.Wait()
}

// Shutdown gracefully shuts down the batcher
func (b *Batcher) Shutdown(ctx context.Context) error {
    close(b.shutdown)

    // Wait for processors to finish with timeout
    done := make(chan struct{})
    go func() {
        b.wg.Wait()
        close(done)
    }()

    select {
    case <-done:
        return nil
    case <-ctx.Done():
        return ctx.Err()
    }
}

// Stats returns current batcher statistics
type Stats struct {
    QueueLength    int
    ActiveBatches  int
    ProcessedTotal int64
}

// GetStats returns current batcher statistics
func (b *Batcher) GetStats() Stats {
    return Stats{
        QueueLength:   len(b.queue),
        ActiveBatches: int(b.wg.Counter()),
    }
}