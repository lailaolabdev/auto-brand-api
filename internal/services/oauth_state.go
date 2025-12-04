package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
)

// OAuthStateData holds the data stored with an OAuth state token
type OAuthStateData struct {
	BrandID  uuid.UUID `json:"brand_id"`
	UserID   uuid.UUID `json:"user_id"`
	Platform string    `json:"platform"`
	Created  time.Time `json:"created"`
}

const (
	// OAuthStatePrefix is the Redis key prefix for OAuth states
	OAuthStatePrefix = "oauth_state:"
	// OAuthStateTTL is how long OAuth states are valid (10 minutes)
	OAuthStateTTL = 10 * time.Minute
)

// GenerateOAuthState creates a new OAuth state token and stores it in Redis
func GenerateOAuthState(brandID, userID uuid.UUID, platform string) (string, error) {
	// Generate unique state token
	state := uuid.New().String()

	// Create state data
	data := OAuthStateData{
		BrandID:  brandID,
		UserID:   userID,
		Platform: platform,
		Created:  time.Now().UTC(),
	}

	// Serialize to JSON
	jsonData, err := json.Marshal(data)
	if err != nil {
		return "", fmt.Errorf("failed to marshal state data: %w", err)
	}

	// Store in Redis with TTL
	key := OAuthStatePrefix + state
	ctx := context.Background()

	err = RedisClient.Set(ctx, key, jsonData, OAuthStateTTL).Err()
	if err != nil {
		return "", fmt.Errorf("failed to store OAuth state in Redis: %w", err)
	}

	log.Printf("✅ [OAUTH] Generated state for brand %s, platform %s: %s", brandID, platform, state[:8]+"...")
	return state, nil
}

// ValidateOAuthState validates an OAuth state token and returns the associated data
// The state is deleted after validation (one-time use) to prevent CSRF replay attacks
func ValidateOAuthState(state string) (*OAuthStateData, error) {
	if state == "" {
		return nil, fmt.Errorf("empty state token")
	}

	key := OAuthStatePrefix + state
	ctx := context.Background()

	// Get and delete atomically (GETDEL)
	jsonData, err := RedisClient.GetDel(ctx, key).Bytes()
	if err != nil {
		log.Printf("⚠️ [OAUTH] State validation failed for state %s: %v", state[:8]+"...", err)
		return nil, fmt.Errorf("invalid or expired state token")
	}

	// Parse the state data
	var data OAuthStateData
	if err := json.Unmarshal(jsonData, &data); err != nil {
		return nil, fmt.Errorf("failed to parse state data: %w", err)
	}

	log.Printf("✅ [OAUTH] State validated for brand %s, platform %s", data.BrandID, data.Platform)
	return &data, nil
}

// PeekOAuthState checks if state exists without deleting it (for debugging)
func PeekOAuthState(state string) (*OAuthStateData, error) {
	key := OAuthStatePrefix + state
	ctx := context.Background()

	jsonData, err := RedisClient.Get(ctx, key).Bytes()
	if err != nil {
		return nil, fmt.Errorf("state not found")
	}

	var data OAuthStateData
	if err := json.Unmarshal(jsonData, &data); err != nil {
		return nil, fmt.Errorf("failed to parse state data: %w", err)
	}

	return &data, nil
}
