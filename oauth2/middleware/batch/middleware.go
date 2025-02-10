package batch

import (
    "bytes"
    "context"
    "encoding/json"
    "io"
    "net/http"
    "sync/atomic"
)

// BatchMiddleware provides HTTP middleware for request batching
type BatchMiddleware struct {
    batcher     *Batcher
    stats       *middlewareStats
    nextHandler http.Handler
}

type middlewareStats struct {
    totalRequests   int64
    batchedRequests int64
    failedRequests  int64
}

// NewBatchMiddleware creates a new batch middleware
func NewBatchMiddleware(config BatchConfig) *BatchMiddleware {
    m := &BatchMiddleware{
        stats: &middlewareStats{},
    }

    // Create batcher with handler that processes HTTP requests
    m.batcher = NewBatcher(config, m.handleBatchRequest)

    return m
}

// Middleware returns the HTTP middleware handler
func (m *BatchMiddleware) Middleware(next http.Handler) http.Handler {
    m.nextHandler = next
    return http.HandlerFunc(m.handleRequest)
}

// handleRequest processes incoming HTTP requests
func (m *BatchMiddleware) handleRequest(w http.ResponseWriter, r *http.Request) {
    atomic.AddInt64(&m.stats.totalRequests, 1)

    // Check if this is a batch request
    if r.Header.Get("X-Batch-Request") == "true" {
        m.handleBatchEndpoint(w, r)
        return
    }

    // Process regular request
    m.nextHandler.ServeHTTP(w, r)
}

// handleBatchEndpoint processes batch request endpoint
func (m *BatchMiddleware) handleBatchEndpoint(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodPost {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }

    // Parse batch requests
    var requests []*BatchRequest
    if err := json.NewDecoder(r.Body).Decode(&requests); err != nil {
        http.Error(w, "Invalid request format", http.StatusBadRequest)
        return
    }

    if len(requests) == 0 {
        http.Error(w, "Empty batch request", http.StatusBadRequest)
        return
    }

    atomic.AddInt64(&m.stats.batchedRequests, int64(len(requests)))

    // Process each request in the batch
    responses := make([]*BatchResponse, len(requests))
    for i, req := range requests {
        resp, err := m.batcher.Submit(r.Context(), req)
        if err != nil {
            atomic.AddInt64(&m.stats.failedRequests, 1)
            responses[i] = &BatchResponse{
                ID:     req.ID,
                Status: http.StatusInternalServerError,
                Error:  err.Error(),
            }
            continue
        }
        responses[i] = resp
    }

    // Return batch response
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(responses)
}

// handleBatchRequest processes a single request in a batch
func (m *BatchMiddleware) handleBatchRequest(ctx context.Context, req *BatchRequest) (*BatchResponse, error) {
    // Create HTTP request
    httpReq, err := http.NewRequestWithContext(ctx, req.Method, req.Path, bytes.NewReader(req.Body))
    if err != nil {
        return nil, err
    }

    // Add headers
    for k, v := range req.Headers {
        httpReq.Header.Set(k, v)
    }

    // Create response recorder
    rr := newResponseRecorder()

    // Process request
    m.nextHandler.ServeHTTP(rr, httpReq)

    // Create batch response
    body, err := io.ReadAll(rr.Body)
    if err != nil {
        return nil, err
    }

    headers := make(map[string]string)
    for k, v := range rr.Header() {
        if len(v) > 0 {
            headers[k] = v[0]
        }
    }

    return &BatchResponse{
        ID:      req.ID,
        Status:  rr.Code,
        Body:    body,
        Headers: headers,
    }, nil
}

// GetStats returns middleware statistics
func (m *BatchMiddleware) GetStats() map[string]int64 {
    return map[string]int64{
        "total_requests":    atomic.LoadInt64(&m.stats.totalRequests),
        "batched_requests": atomic.LoadInt64(&m.stats.batchedRequests),
        "failed_requests":  atomic.LoadInt64(&m.stats.failedRequests),
    }
}

// responseRecorder is a custom ResponseWriter that records the response
type responseRecorder struct {
    Code   int
    header http.Header
    Body   *bytes.Buffer
}

func newResponseRecorder() *responseRecorder {
    return &responseRecorder{
        Code:   http.StatusOK,
        header: make(http.Header),
        Body:   new(bytes.Buffer),
    }
}

func (r *responseRecorder) Header() http.Header {
    return r.header
}

func (r *responseRecorder) Write(b []byte) (int, error) {
    return r.Body.Write(b)
}

func (r *responseRecorder) WriteHeader(code int) {
    r.Code = code
}