package events

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/company/oauth2-module/oauth2/storage/redis"
)

type mockRedisStorage struct {
	data map[string]string
	streams map[string][]map[string]string
}

func newMockRedisStorage() *mockRedisStorage {
	return &mockRedisStorage{
		data: make(map[string]string),
		streams: make(map[string][]map[string]string),
	}
}

func (m *mockRedisStorage) Set(ctx context.Context, key string, value string) error {
	m.data[key] = value
	return nil
}

func (m *mockRedisStorage) Get(ctx context.Context, key string) (string, error) {
	if value, ok := m.data[key]; ok {
		return value, nil
	}
	return "", redis.ErrKeyNotFound
}

func (m *mockRedisStorage) XAdd(ctx context.Context, key string, values map[string]interface{}) error {
	strValues := make(map[string]string)
	for k, v := range values {
		strValues[k] = v.(string)
	}
	m.streams[key] = append(m.streams[key], strValues)
	return nil
}

func (m *mockRedisStorage) XRange(ctx context.Context, key string, start string, end string) ([]map[string]string, error) {
	return m.streams[key], nil
}

func TestEventStore(t *testing.T) {
	ctx := context.Background()
	storage := newMockRedisStorage()
	store := NewEventStore(storage)

	t.Run("AppendEvent", func(t *testing.T) {
		event := &Event{
			ID:          "evt1",
			Type:        "test.created",
			AggregateID: "agg1",
			Version:     1,
			Data:        json.RawMessage(`{"test": "data"}`),
			Metadata: EventMetadata{
				UserID: "user1",
				Source: "test",
			},
			Timestamp: time.Now(),
		}

		err := store.AppendEvent(ctx, event)
		if err != nil {
			t.Fatalf("Failed to append event: %v", err)
		}

		events, err := store.GetEvents(ctx, "agg1", 0)
		if err != nil {
			t.Fatalf("Failed to get events: %v", err)
		}

		if len(events) != 1 {
			t.Errorf("Expected 1 event, got %d", len(events))
		}
	})

	t.Run("GetEvents", func(t *testing.T) {
		// Add multiple events
		for i := 1; i <= 3; i++ {
			event := &Event{
				ID:          fmt.Sprintf("evt%d", i),
				Type:        "test.created",
				AggregateID: "agg2",
				Version:     int64(i),
				Data:        json.RawMessage(`{"test": "data"}`),
				Timestamp:   time.Now(),
			}
			store.AppendEvent(ctx, event)
		}

		events, err := store.GetEvents(ctx, "agg2", 2)
		if err != nil {
			t.Fatalf("Failed to get events: %v", err)
		}

		if len(events) != 2 {
			t.Errorf("Expected 2 events, got %d", len(events))
		}
	})
}

func TestEventPublisher(t *testing.T) {
	ctx := context.Background()
	storage := newMockRedisStorage()
	store := NewEventStore(storage)
	publisher := NewEventPublisher(store)

	t.Run("Subscribe and Publish", func(t *testing.T) {
		handlerCalled := false
		publisher.Subscribe("test.event", func(ctx context.Context, e *Event) error {
			handlerCalled = true
			if e.Type != "test.event" {
				t.Errorf("Expected event type 'test.event', got '%s'", e.Type)
			}
			return nil
		})

		event := &Event{
			ID:          "evt1",
			Type:        "test.event",
			AggregateID: "agg1",
			Version:     1,
			Data:        json.RawMessage(`{"test": "data"}`),
			Timestamp:   time.Now(),
		}

		err := publisher.Publish(ctx, event)
		if err != nil {
			t.Fatalf("Failed to publish event: %v", err)
		}

		if !handlerCalled {
			t.Error("Event handler was not called")
		}
	})

	t.Run("Multiple Handlers", func(t *testing.T) {
		handlerCount := 0
		for i := 0; i < 3; i++ {
			publisher.Subscribe("test.multi", func(ctx context.Context, e *Event) error {
				handlerCount++
				return nil
			})
		}

		event := &Event{
			ID:          "evt2",
			Type:        "test.multi",
			AggregateID: "agg1",
			Version:     2,
			Data:        json.RawMessage(`{"test": "data"}`),
			Timestamp:   time.Now(),
		}

		err := publisher.Publish(ctx, event)
		if err != nil {
			t.Fatalf("Failed to publish event: %v", err)
		}

		if handlerCount != 3 {
			t.Errorf("Expected 3 handlers to be called, got %d", handlerCount)
		}
	})
}

func TestEventMigrator(t *testing.T) {
	ctx := context.Background()
	storage := newMockRedisStorage()
	store := NewEventStore(storage)
	migrator := NewEventMigrator(store)

	t.Run("Register and Apply Migration", func(t *testing.T) {
		migration := EventMigration{
			FromVersion: 1,
			ToVersion:   2,
			EventType:   "test.event",
			Migrate: func(data json.RawMessage) (json.RawMessage, error) {
				var v1 struct {
					Name string `json:"name"`
				}
				if err := json.Unmarshal(data, &v1); err != nil {
					return nil, err
				}

				v2 := struct {
					Name    string `json:"name"`
					Version int    `json:"version"`
				}{
					Name:    v1.Name,
					Version: 2,
				}

				return json.Marshal(v2)
			},
		}

		err := migrator.RegisterMigration(migration)
		if err != nil {
			t.Fatalf("Failed to register migration: %v", err)
		}

		event := &Event{
			ID:          "evt1",
			Type:        "test.event",
			AggregateID: "agg1",
			Version:     1,
			Data:        json.RawMessage(`{"name": "test", "version": 1}`),
			Timestamp:   time.Now(),
		}

		err = migrator.MigrateEvent(event)
		if err != nil {
			t.Fatalf("Failed to migrate event: %v", err)
		}

		var data struct {
			Name    string `json:"name"`
			Version int    `json:"version"`
		}
		if err := json.Unmarshal(event.Data, &data); err != nil {
			t.Fatalf("Failed to unmarshal migrated data: %v", err)
		}

		if data.Version != 2 {
			t.Errorf("Expected version 2, got %d", data.Version)
		}
	})
}