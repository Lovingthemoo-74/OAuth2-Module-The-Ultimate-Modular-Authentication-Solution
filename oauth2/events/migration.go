package events

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

// EventMigration represents a migration for an event type
type EventMigration struct {
	FromVersion int
	ToVersion   int
	EventType   string
	Migrate     func(json.RawMessage) (json.RawMessage, error)
}

// EventMigrator handles event schema migrations
type EventMigrator struct {
	migrations map[string][]EventMigration
	store     *EventStore
}

// NewEventMigrator creates a new event migrator
func NewEventMigrator(store *EventStore) *EventMigrator {
	return &EventMigrator{
		migrations: make(map[string][]EventMigration),
		store:     store,
	}
}

// RegisterMigration registers a new event migration
func (m *EventMigrator) RegisterMigration(migration EventMigration) error {
	if migration.FromVersion >= migration.ToVersion {
		return fmt.Errorf("invalid migration versions: from %d to %d", 
			migration.FromVersion, migration.ToVersion)
	}

	m.migrations[migration.EventType] = append(
		m.migrations[migration.EventType],
		migration,
	)

	// Sort migrations by FromVersion
	sort.Slice(m.migrations[migration.EventType], func(i, j int) bool {
		return m.migrations[migration.EventType][i].FromVersion < 
			m.migrations[migration.EventType][j].FromVersion
	})

	return nil
}

// MigrateEvent migrates an event to the latest version
func (m *EventMigrator) MigrateEvent(event *Event) error {
	migrations := m.migrations[event.Type]
	if len(migrations) == 0 {
		return nil // No migrations registered for this event type
	}

	// Determine current version from event data
	var eventData map[string]interface{}
	if err := json.Unmarshal(event.Data, &eventData); err != nil {
		return fmt.Errorf("failed to unmarshal event data: %w", err)
	}

	version, ok := eventData["version"].(float64)
	if !ok {
		version = 1 // Assume version 1 if not specified
	}

	currentVersion := int(version)
	latestVersion := migrations[len(migrations)-1].ToVersion

	if currentVersion >= latestVersion {
		return nil // Already at latest version
	}

	// Apply migrations sequentially
	data := event.Data
	for _, migration := range migrations {
		if currentVersion < migration.FromVersion {
			continue
		}
		if currentVersion >= migration.ToVersion {
			continue
		}

		var err error
		data, err = migration.Migrate(data)
		if err != nil {
			return fmt.Errorf("migration failed from v%d to v%d: %w",
				migration.FromVersion, migration.ToVersion, err)
		}

		currentVersion = migration.ToVersion
	}

	event.Data = data
	return nil
}

// MigrateAggregate migrates all events for an aggregate
func (m *EventMigrator) MigrateAggregate(ctx context.Context, aggregateID string) error {
	events, err := m.store.GetEvents(ctx, aggregateID, 0)
	if err != nil {
		return fmt.Errorf("failed to get events: %w", err)
	}

	for _, event := range events {
		if err := m.MigrateEvent(event); err != nil {
			return fmt.Errorf("failed to migrate event %s: %w", event.ID, err)
		}

		// Store migrated event
		if err := m.store.AppendEvent(ctx, event); err != nil {
			return fmt.Errorf("failed to store migrated event: %w", err)
		}
	}

	return nil
}

// Example migrations for token events
var (
	TokenCreatedV1ToV2 = EventMigration{
		FromVersion: 1,
		ToVersion:   2,
		EventType:   "token.created",
		Migrate: func(data json.RawMessage) (json.RawMessage, error) {
			var v1 struct {
				TokenID string    `json:"token_id"`
				UserID  string    `json:"user_id"`
				Created time.Time `json:"created"`
			}
			if err := json.Unmarshal(data, &v1); err != nil {
				return nil, err
			}

			v2 := struct {
				TokenID     string    `json:"token_id"`
				UserID      string    `json:"user_id"`
				Created     time.Time `json:"created"`
				TokenType   string    `json:"token_type"`
				Expiration  time.Time `json:"expiration"`
				Version     int       `json:"version"`
			}{
				TokenID:    v1.TokenID,
				UserID:     v1.UserID,
				Created:    v1.Created,
				TokenType:  "access_token", // Default for v1 tokens
				Expiration: v1.Created.Add(24 * time.Hour), // Default 24h expiry
				Version:    2,
			}

			return json.Marshal(v2)
		},
	}

	TokenCreatedV2ToV3 = EventMigration{
		FromVersion: 2,
		ToVersion:   3,
		EventType:   "token.created",
		Migrate: func(data json.RawMessage) (json.RawMessage, error) {
			var v2 struct {
				TokenID    string    `json:"token_id"`
				UserID     string    `json:"user_id"`
				Created    time.Time `json:"created"`
				TokenType  string    `json:"token_type"`
				Expiration time.Time `json:"expiration"`
				Version    int       `json:"version"`
			}
			if err := json.Unmarshal(data, &v2); err != nil {
				return nil, err
			}

			v3 := struct {
				TokenID    string    `json:"token_id"`
				UserID     string    `json:"user_id"`
				Created    time.Time `json:"created"`
				TokenType  string    `json:"token_type"`
				Expiration time.Time `json:"expiration"`
				Scopes     []string  `json:"scopes"`
				DeviceInfo string    `json:"device_info"`
				Version    int       `json:"version"`
			}{
				TokenID:    v2.TokenID,
				UserID:     v2.UserID,
				Created:    v2.Created,
				TokenType:  v2.TokenType,
				Expiration: v2.Expiration,
				Scopes:     []string{"default"}, // Default scope for v2 tokens
				DeviceInfo: "unknown",           // Default device info
				Version:    3,
			}

			return json.Marshal(v3)
		},
	}
)