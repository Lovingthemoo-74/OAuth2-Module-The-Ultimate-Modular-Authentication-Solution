package events

import (
	"context"
	"fmt"
	"sync"
)

// EventHandler is a function that processes events
type EventHandler func(context.Context, *Event) error

// EventPublisher manages event subscriptions and publishing
type EventPublisher struct {
	mu       sync.RWMutex
	handlers map[string][]EventHandler
	store    *EventStore
}

// NewEventPublisher creates a new event publisher
func NewEventPublisher(store *EventStore) *EventPublisher {
	return &EventPublisher{
		handlers: make(map[string][]EventHandler),
		store:    store,
	}
}

// Subscribe registers a handler for a specific event type
func (p *EventPublisher) Subscribe(eventType string, handler EventHandler) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.handlers[eventType] = append(p.handlers[eventType], handler)
}

// Publish publishes an event to all registered handlers
func (p *EventPublisher) Publish(ctx context.Context, event *Event) error {
	// Store the event first
	if err := p.store.AppendEvent(ctx, event); err != nil {
		return fmt.Errorf("failed to store event: %w", err)
	}

	// Get handlers for this event type
	p.mu.RLock()
	handlers := p.handlers[event.Type]
	p.mu.RUnlock()

	// Process event with all registered handlers
	var wg sync.WaitGroup
	errCh := make(chan error, len(handlers))

	for _, handler := range handlers {
		wg.Add(1)
		go func(h EventHandler) {
			defer wg.Done()
			if err := h(ctx, event); err != nil {
				errCh <- fmt.Errorf("handler error: %w", err)
			}
		}(handler)
	}

	// Wait for all handlers to complete
	wg.Wait()
	close(errCh)

	// Collect any errors
	var errors []error
	for err := range errCh {
		errors = append(errors, err)
	}

	if len(errors) > 0 {
		return fmt.Errorf("event handling errors: %v", errors)
	}

	return nil
}

// ReplayEvents replays events for an aggregate from a specific version
func (p *EventPublisher) ReplayEvents(ctx context.Context, aggregateID string, fromVersion int64) error {
	events, err := p.store.GetEvents(ctx, aggregateID, fromVersion)
	if err != nil {
		return fmt.Errorf("failed to get events: %w", err)
	}

	for _, event := range events {
		p.mu.RLock()
		handlers := p.handlers[event.Type]
		p.mu.RUnlock()

		for _, handler := range handlers {
			if err := handler(ctx, event); err != nil {
				return fmt.Errorf("failed to replay event: %w", err)
			}
		}
	}

	return nil
}

// GetHandlers returns all handlers for a specific event type
func (p *EventPublisher) GetHandlers(eventType string) []EventHandler {
	p.mu.RLock()
	defer p.mu.RUnlock()

	handlers := p.handlers[eventType]
	result := make([]EventHandler, len(handlers))
	copy(result, handlers)
	return result
}

// ClearHandlers removes all handlers for a specific event type
func (p *EventPublisher) ClearHandlers(eventType string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	delete(p.handlers, eventType)
}

// ClearAllHandlers removes all event handlers
func (p *EventPublisher) ClearAllHandlers() {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.handlers = make(map[string][]EventHandler)
}

// WithTransaction wraps event publishing in a transaction
func (p *EventPublisher) WithTransaction(ctx context.Context, fn func(context.Context) error) error {
	// Start transaction
	txCtx := context.WithValue(ctx, "tx_id", generateUUID())

	// Execute transaction function
	if err := fn(txCtx); err != nil {
		return fmt.Errorf("transaction failed: %w", err)
	}

	return nil
}

// generateUUID generates a UUID for transaction IDs
func generateUUID() string {
	// This is a placeholder - in a real implementation,
	// you would use a proper UUID library
	return "uuid"
}