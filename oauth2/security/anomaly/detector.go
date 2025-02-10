package anomaly

import (
    "context"
    "encoding/json"
    "fmt"
    "math"
    "sync"
    "time"

    "github.com/company/oauth2-module/oauth2/storage"
)

// Feature represents a behavioral feature for anomaly detection
type Feature struct {
    Name  string      `json:"name"`
    Value interface{} `json:"value"`
    Type  string      `json:"type"`  // numeric, categorical, temporal
    Score float64     `json:"score"` // anomaly score for this feature
}

// Event represents an authentication event
type Event struct {
    UserID    string    `json:"user_id"`
    ClientID  string    `json:"client_id"`
    IP        string    `json:"ip"`
    UserAgent string    `json:"user_agent"`
    Success   bool      `json:"success"`
    Timestamp time.Time `json:"timestamp"`
    Features  []Feature `json:"features"`
}

// Profile represents a user's behavioral profile
type Profile struct {
    UserID           string                 `json:"user_id"`
    NumericStats     map[string]*Statistics `json:"numeric_stats"`
    CategoricalStats map[string]*FrequencyMap `json:"categorical_stats"`
    TemporalStats    map[string]*TimePattern `json:"temporal_stats"`
    LastUpdated      time.Time              `json:"last_updated"`
}

// Statistics holds numeric feature statistics
type Statistics struct {
    Mean     float64 `json:"mean"`
    StdDev   float64 `json:"std_dev"`
    Min      float64 `json:"min"`
    Max      float64 `json:"max"`
    Count    int     `json:"count"`
    SumX     float64 `json:"sum_x"`    // Sum of values
    SumX2    float64 `json:"sum_x2"`   // Sum of squared values
}

// FrequencyMap holds categorical feature statistics
type FrequencyMap struct {
    Frequencies map[string]int `json:"frequencies"`
    Total      int            `json:"total"`
}

// TimePattern holds temporal feature statistics
type TimePattern struct {
    HourlyDistribution   [24]int `json:"hourly_distribution"`
    WeeklyDistribution   [7]int  `json:"weekly_distribution"`
    TotalEvents         int     `json:"total_events"`
}

// Detector implements machine learning based anomaly detection
type Detector struct {
    store       storage.Storage
    profiles    map[string]*Profile
    mu          sync.RWMutex
    thresholds  Thresholds
}

// Thresholds defines anomaly detection thresholds
type Thresholds struct {
    ZScore         float64 `json:"z_score"`         // Standard deviations for numeric features
    FrequencyRatio float64 `json:"frequency_ratio"` // Minimum frequency ratio for categorical features
    TimeDeviation  float64 `json:"time_deviation"`  // Maximum time pattern deviation
}

// NewDetector creates a new anomaly detector
func NewDetector(store storage.Storage, thresholds Thresholds) *Detector {
    return &Detector{
        store:      store,
        profiles:   make(map[string]*Profile),
        thresholds: thresholds,
    }
}

// ProcessEvent processes an authentication event
func (d *Detector) ProcessEvent(ctx context.Context, event *Event) (bool, float64, error) {
    // Get or create user profile
    profile, err := d.getProfile(ctx, event.UserID)
    if err != nil {
        return false, 0, fmt.Errorf("failed to get profile: %w", err)
    }

    // Extract features
    features := d.extractFeatures(event)

    // Calculate anomaly scores
    totalScore := 0.0
    for _, feature := range features {
        score := d.calculateFeatureScore(profile, feature)
        feature.Score = score
        totalScore += score
    }
    avgScore := totalScore / float64(len(features))

    // Update profile with new event data
    d.updateProfile(profile, features)

    // Save updated profile
    if err := d.saveProfile(ctx, profile); err != nil {
        return false, avgScore, fmt.Errorf("failed to save profile: %w", err)
    }

    // Determine if event is anomalous
    isAnomalous := avgScore > d.thresholds.ZScore

    return isAnomalous, avgScore, nil
}

// extractFeatures extracts behavioral features from an event
func (d *Detector) extractFeatures(event *Event) []Feature {
    features := []Feature{
        {
            Name:  "login_hour",
            Value: event.Timestamp.Hour(),
            Type:  "temporal",
        },
        {
            Name:  "login_day",
            Value: event.Timestamp.Weekday(),
            Type:  "temporal",
        },
        {
            Name:  "ip_address",
            Value: event.IP,
            Type:  "categorical",
        },
        {
            Name:  "user_agent",
            Value: event.UserAgent,
            Type:  "categorical",
        },
        {
            Name:  "client_id",
            Value: event.ClientID,
            Type:  "categorical",
        },
    }

    return features
}

// calculateFeatureScore calculates anomaly score for a feature
func (d *Detector) calculateFeatureScore(profile *Profile, feature Feature) float64 {
    switch feature.Type {
    case "numeric":
        return d.calculateNumericScore(profile, feature)
    case "categorical":
        return d.calculateCategoricalScore(profile, feature)
    case "temporal":
        return d.calculateTemporalScore(profile, feature)
    default:
        return 0
    }
}

// calculateNumericScore calculates Z-score for numeric features
func (d *Detector) calculateNumericScore(profile *Profile, feature Feature) float64 {
    stats, ok := profile.NumericStats[feature.Name]
    if !ok || stats.Count < 2 {
        return 0
    }

    value := feature.Value.(float64)
    zscore := math.Abs(value - stats.Mean) / stats.StdDev
    return zscore
}

// calculateCategoricalScore calculates frequency-based score
func (d *Detector) calculateCategoricalScore(profile *Profile, feature Feature) float64 {
    stats, ok := profile.CategoricalStats[feature.Name]
    if !ok {
        return d.thresholds.FrequencyRatio
    }

    value := feature.Value.(string)
    freq := stats.Frequencies[value]
    ratio := float64(freq) / float64(stats.Total)
    
    if ratio == 0 {
        return d.thresholds.FrequencyRatio
    }
    return 1 - ratio
}

// calculateTemporalScore calculates time pattern deviation
func (d *Detector) calculateTemporalScore(profile *Profile, feature Feature) float64 {
    stats, ok := profile.TemporalStats[feature.Name]
    if !ok {
        return 0
    }

    var observed, expected float64
    switch feature.Name {
    case "login_hour":
        hour := feature.Value.(int)
        observed = float64(stats.HourlyDistribution[hour])
        expected = float64(stats.TotalEvents) / 24
    case "login_day":
        day := feature.Value.(time.Weekday)
        observed = float64(stats.WeeklyDistribution[day])
        expected = float64(stats.TotalEvents) / 7
    }

    if expected == 0 {
        return 0
    }

    deviation := math.Abs(observed-expected) / expected
    return math.Min(deviation, d.thresholds.TimeDeviation)
}

// updateProfile updates user profile with new event data
func (d *Detector) updateProfile(profile *Profile, features []Feature) {
    for _, feature := range features {
        switch feature.Type {
        case "numeric":
            d.updateNumericStats(profile, feature)
        case "categorical":
            d.updateCategoricalStats(profile, feature)
        case "temporal":
            d.updateTemporalStats(profile, feature)
        }
    }
    profile.LastUpdated = time.Now()
}

// Helper functions for profile updates and storage

func (d *Detector) getProfile(ctx context.Context, userID string) (*Profile, error) {
    d.mu.RLock()
    if profile, ok := d.profiles[userID]; ok {
        d.mu.RUnlock()
        return profile, nil
    }
    d.mu.RUnlock()

    // Load from storage
    data, err := d.store.GetUserData(ctx, userID, "anomaly_profile")
    if err != nil {
        if err == storage.ErrNotFound {
            return d.createProfile(userID), nil
        }
        return nil, err
    }

    var profile Profile
    if err := json.Unmarshal([]byte(data), &profile); err != nil {
        return nil, fmt.Errorf("failed to unmarshal profile: %w", err)
    }

    d.mu.Lock()
    d.profiles[userID] = &profile
    d.mu.Unlock()

    return &profile, nil
}

func (d *Detector) saveProfile(ctx context.Context, profile *Profile) error {
    data, err := json.Marshal(profile)
    if err != nil {
        return fmt.Errorf("failed to marshal profile: %w", err)
    }

    if err := d.store.SaveUserData(ctx, profile.UserID, "anomaly_profile", string(data)); err != nil {
        return err
    }

    d.mu.Lock()
    d.profiles[profile.UserID] = profile
    d.mu.Unlock()

    return nil
}

func (d *Detector) createProfile(userID string) *Profile {
    return &Profile{
        UserID:           userID,
        NumericStats:     make(map[string]*Statistics),
        CategoricalStats: make(map[string]*FrequencyMap),
        TemporalStats:    make(map[string]*TimePattern),
        LastUpdated:      time.Now(),
    }
}