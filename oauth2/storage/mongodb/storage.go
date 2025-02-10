package mongodb

import (
    "context"
    "time"

    "go.mongodb.org/mongo-driver/bson"
    "go.mongodb.org/mongo-driver/mongo"
    "go.mongodb.org/mongo-driver/mongo/options"
    "go.mongodb.org/mongo-driver/mongo/readpref"

    "github.com/company/oauth2-module/oauth2/storage"
)

const (
    tokensCollection    = "tokens"
    clientsCollection   = "clients"
    usersCollection     = "users"
    sessionsCollection  = "sessions"
    auditLogsCollection = "audit_logs"
)

// MongoStorage implements the Storage interface using MongoDB
type MongoStorage struct {
    client   *mongo.Client
    database string
    timeout  time.Duration
}

// MongoConfig represents MongoDB configuration
type MongoConfig struct {
    URI      string        `json:"uri"`
    Database string        `json:"database"`
    Timeout  time.Duration `json:"timeout"`
}

// NewMongoStorage creates a new MongoDB storage instance
func NewMongoStorage(config *MongoConfig) (*MongoStorage, error) {
    ctx, cancel := context.WithTimeout(context.Background(), config.Timeout)
    defer cancel()

    client, err := mongo.Connect(ctx, options.Client().ApplyURI(config.URI))
    if err != nil {
        return nil, storage.StorageError{
            Code:    "connection_failed",
            Message: "Failed to connect to MongoDB",
            Cause:   err,
        }
    }

    // Verify connection
    if err := client.Ping(ctx, readpref.Primary()); err != nil {
        return nil, storage.StorageError{
            Code:    "connection_failed",
            Message: "Failed to ping MongoDB",
            Cause:   err,
        }
    }

    return &MongoStorage{
        client:   client,
        database: config.Database,
        timeout:  config.Timeout,
    }, nil
}

// SaveToken saves a token
func (s *MongoStorage) SaveToken(ctx context.Context, token *storage.Token) error {
    collection := s.client.Database(s.database).Collection(tokensCollection)
    
    ctx, cancel := context.WithTimeout(ctx, s.timeout)
    defer cancel()

    _, err := collection.UpdateOne(
        ctx,
        bson.M{"id": token.ID},
        bson.M{"$set": token},
        options.Update().SetUpsert(true),
    )
    if err != nil {
        return storage.StorageError{
            Code:    "operation_failed",
            Message: "Failed to save token",
            Cause:   err,
        }
    }

    return nil
}

// GetToken retrieves a token
func (s *MongoStorage) GetToken(ctx context.Context, tokenID string) (*storage.Token, error) {
    collection := s.client.Database(s.database).Collection(tokensCollection)
    
    ctx, cancel := context.WithTimeout(ctx, s.timeout)
    defer cancel()

    var token storage.Token
    err := collection.FindOne(ctx, bson.M{"id": tokenID}).Decode(&token)
    if err == mongo.ErrNoDocuments {
        return nil, storage.ErrNotFound
    }
    if err != nil {
        return nil, storage.StorageError{
            Code:    "operation_failed",
            Message: "Failed to get token",
            Cause:   err,
        }
    }

    return &token, nil
}

// RevokeToken revokes a token
func (s *MongoStorage) RevokeToken(ctx context.Context, tokenID string) error {
    collection := s.client.Database(s.database).Collection(tokensCollection)
    
    ctx, cancel := context.WithTimeout(ctx, s.timeout)
    defer cancel()

    now := time.Now()
    _, err := collection.UpdateOne(
        ctx,
        bson.M{"id": tokenID},
        bson.M{"$set": bson.M{"revoked_at": now}},
    )
    if err != nil {
        return storage.StorageError{
            Code:    "operation_failed",
            Message: "Failed to revoke token",
            Cause:   err,
        }
    }

    return nil
}

// ListTokens lists tokens for a user
func (s *MongoStorage) ListTokens(ctx context.Context, userID string) ([]*storage.Token, error) {
    collection := s.client.Database(s.database).Collection(tokensCollection)
    
    ctx, cancel := context.WithTimeout(ctx, s.timeout)
    defer cancel()

    cursor, err := collection.Find(ctx, bson.M{"user_id": userID})
    if err != nil {
        return nil, storage.StorageError{
            Code:    "operation_failed",
            Message: "Failed to list tokens",
            Cause:   err,
        }
    }
    defer cursor.Close(ctx)

    var tokens []*storage.Token
    if err := cursor.All(ctx, &tokens); err != nil {
        return nil, storage.StorageError{
            Code:    "operation_failed",
            Message: "Failed to decode tokens",
            Cause:   err,
        }
    }

    return tokens, nil
}

// SaveClient saves a client
func (s *MongoStorage) SaveClient(ctx context.Context, client *storage.Client) error {
    collection := s.client.Database(s.database).Collection(clientsCollection)
    
    ctx, cancel := context.WithTimeout(ctx, s.timeout)
    defer cancel()

    _, err := collection.UpdateOne(
        ctx,
        bson.M{"id": client.ID},
        bson.M{"$set": client},
        options.Update().SetUpsert(true),
    )
    if err != nil {
        return storage.StorageError{
            Code:    "operation_failed",
            Message: "Failed to save client",
            Cause:   err,
        }
    }

    return nil
}

// GetClient retrieves a client
func (s *MongoStorage) GetClient(ctx context.Context, clientID string) (*storage.Client, error) {
    collection := s.client.Database(s.database).Collection(clientsCollection)
    
    ctx, cancel := context.WithTimeout(ctx, s.timeout)
    defer cancel()

    var client storage.Client
    err := collection.FindOne(ctx, bson.M{"id": clientID}).Decode(&client)
    if err == mongo.ErrNoDocuments {
        return nil, storage.ErrNotFound
    }
    if err != nil {
        return nil, storage.StorageError{
            Code:    "operation_failed",
            Message: "Failed to get client",
            Cause:   err,
        }
    }

    return &client, nil
}

// DeleteClient deletes a client
func (s *MongoStorage) DeleteClient(ctx context.Context, clientID string) error {
    collection := s.client.Database(s.database).Collection(clientsCollection)
    
    ctx, cancel := context.WithTimeout(ctx, s.timeout)
    defer cancel()

    result, err := collection.DeleteOne(ctx, bson.M{"id": clientID})
    if err != nil {
        return storage.StorageError{
            Code:    "operation_failed",
            Message: "Failed to delete client",
            Cause:   err,
        }
    }
    if result.DeletedCount == 0 {
        return storage.ErrNotFound
    }

    return nil
}

// ListClients lists all clients
func (s *MongoStorage) ListClients(ctx context.Context) ([]*storage.Client, error) {
    collection := s.client.Database(s.database).Collection(clientsCollection)
    
    ctx, cancel := context.WithTimeout(ctx, s.timeout)
    defer cancel()

    cursor, err := collection.Find(ctx, bson.M{})
    if err != nil {
        return nil, storage.StorageError{
            Code:    "operation_failed",
            Message: "Failed to list clients",
            Cause:   err,
        }
    }
    defer cursor.Close(ctx)

    var clients []*storage.Client
    if err := cursor.All(ctx, &clients); err != nil {
        return nil, storage.StorageError{
            Code:    "operation_failed",
            Message: "Failed to decode clients",
            Cause:   err,
        }
    }

    return clients, nil
}

// Ping checks the connection
func (s *MongoStorage) Ping(ctx context.Context) error {
    ctx, cancel := context.WithTimeout(ctx, s.timeout)
    defer cancel()

    return s.client.Ping(ctx, readpref.Primary())
}

// Close closes the connection
func (s *MongoStorage) Close() error {
    ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
    defer cancel()

    return s.client.Disconnect(ctx)
}

// Factory creates MongoDB storage instances
type Factory struct{}

// Create implements storage.Factory
func (f *Factory) Create(config *storage.Config) (storage.Storage, error) {
    var mongoConfig MongoConfig
    if err := mapConfig(config.Options, &mongoConfig); err != nil {
        return nil, err
    }
    return NewMongoStorage(&mongoConfig)
}

func init() {
    storage.RegisterFactory("mongodb", &Factory{})
}

// Helper function to map configuration
func mapConfig(src map[string]interface{}, dst interface{}) error {
    data, err := bson.Marshal(src)
    if err != nil {
        return err
    }
    return bson.Unmarshal(data, dst)
}