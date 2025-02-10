package events

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/company/oauth2-module/oauth2/storage/redis"
)

const (
	eventStreamPrefix = "event_stream:"
	snapshotPrefix   = "snapshot:"
)

// Event represents a domain event
type Event struct {
	ID          string          `json:"id"`
	Type        string          `json:"type"`
	AggregateID string          `json:"aggregate_id"`
	Version     int64           `json:"version"`
	Data        json.RawMessage `json:"data"`
	Metadata    EventMetadata   `json:"metadata"`
	Timestamp   time.Time       `json:"timestamp"`
}

// EventMetadata contains additional event information
type EventMetadata struct {
	UserID    string            `json:"user_id,omitempty"`
	Source    string            `json:"source"`
	Causation map[string]string `json:"causation,omitempty"`
}

// EventStore handles event persistence and retrieval
type EventStore struct {
	storage *redis.RedisStorage
}

// NewEventStore creates a new event store instance
func NewEventStore(storage *redis.RedisStorage) *EventStore {
	return &EventStore{
		storage: storage,
	}
}

// AppendEvent appends a new event to the stream
func (s *EventStore) AppendEvent(ctx context.Context, event *Event) error {
	// Validate event
	if err := s.validateEvent(event); err != nil {
		return fmt.Errorf("invalid event: %w", err)
	}

	// Get current version for aggregate
	currentVersion, err := s.getCurrentVersion(ctx, event.AggregateID)
	if err != nil {
		return fmt.Errorf("failed to get current version: %w", err)
	}

	// Check for version conflicts
	if event.Version != currentVersion+1 {
		return fmt.Errorf("version conflict: expected %d, got %d", currentVersion+1, event.Version)
	}

	// Serialize event
	eventData, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %w", err)
	}

	// Store event in Redis
	streamKey := fmt.Sprintf("%s%s", eventStreamPrefix, event.AggregateID)
	err = s.storage.XAdd(ctx, streamKey, map[string]interface{}{
		"event": string(eventData),
	})
	if err != nil {
		return fmt.Errorf("failed to store event: %w", err)
	}

	return nil
}

// GetEvents retrieves events for an aggregate
func (s *EventStore) GetEvents(ctx context.Context, aggregateID string, fromVersion int64) ([]*Event, error) {
	streamKey := fmt.Sprintf("%s%s", eventStreamPrefix, aggregateID)
	
	// Get events from Redis stream
	entries, err := s.storage.XRange(ctx, streamKey, "-", "+")
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve events: %w", err)
	}

	var events []*Event
	for _, entry := range entries {
		var event Event
		if err := json.Unmarshal([]byte(entry["event"]), &event); err != nil {
			return nil, fmt.Errorf("failed to unmarshal event: %w", err)
		}

		if event.Version >= fromVersion {
			events = append(events, &event)
		}
	}

	return events, nil
}

// SaveSnapshot saves a snapshot of an aggregate
func (s *EventStore) SaveSnapshot(ctx context.Context, aggregateID string, snapshot interface{}, version int64) error {
	snapshotData, err := json.Marshal(struct {
		Version   int64       `json:"version"`
		Data     interface{} `json:"data"`
		Timestamp time.Time   `json:"timestamp"`
	}{
		Version:   version,
		Data:     snapshot,
		Timestamp: time.Now(),
	})
	if err != nil {
		return fmt.Errorf("failed to marshal snapshot: %w", err)
	}

	snapshotKey := fmt.Sprintf("%s%s", snapshotPrefix, aggregateID)
	err = s.storage.Set(ctx, snapshotKey, string(snapshotData))
	if err != nil {
		return fmt.Errorf("failed to store snapshot: %w", err)
	}

	return nil
}

// GetSnapshot retrieves the latest snapshot for an aggregate
func (s *EventStore) GetSnapshot(ctx context.Context, aggregateID string) (interface{}, int64, error) {
	snapshotKey := fmt.Sprintf("%s%s", snapshotPrefix, aggregateID)
	
	snapshotStr, err := s.storage.Get(ctx, snapshotKey)
	if err != nil {
		if err == redis.ErrKeyNotFound {
			return nil, 0, nil
		}
		return nil, 0, fmt.Errorf("failed to retrieve snapshot: %w", err)
	}

	var snapshot struct {
		Version   int64       `json:"version"`
		Data     interface{} `json:"data"`
		Timestamp time.Time   `json:"timestamp"`
	}
	if err := json.Unmarshal([]byte(snapshotStr), &snapshot); err != nil {
		return nil, 0, fmt.Errorf("failed to unmarshal snapshot: %w", err)
	}

	return snapshot.Data, snapshot.Version, nil
}

// getCurrentVersion gets the current version for an aggregate
func (s *EventStore) getCurrentVersion(ctx context.Context, aggregateID string) (int64, error) {
	events, err := s.GetEvents(ctx, aggregateID, 0)
	if err != nil {
		return 0, err
	}

	if len(events) == 0 {
		return 0, nil
	}

	return events[len(events)-1].Version, nil
}

// validateEvent validates event data
func (s *EventStore) validateEvent(event *Event) error {
	if event.ID == "" {
		return fmt.Errorf("event ID is required")
	}
	if event.Type == "" {
		return fmt.Errorf("event type is required")
	}
	if event.AggregateID == "" {
		return fmt.Errorf("aggregate ID is required")
	}
	if event.Version < 1 {
		return fmt.Errorf("invalid event version")
	}
	if event.Timestamp.IsZero() {
		return fmt.Errorf("event timestamp is required")
	}
	return nil
}