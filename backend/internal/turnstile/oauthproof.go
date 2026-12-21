package turnstile

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	OAuthLaunchProofTTL   = 5 * time.Minute
	OAuthCallbackProofTTL = 12 * time.Minute
)

var (
	ErrProofUnavailable = errors.New("turnstile oauth proof store unavailable")
	ErrProofRejected    = errors.New("turnstile oauth proof rejected")
)

// OAuthProof is kept only on the server. The browser receives an opaque random
// handle, so neither the Turnstile verdict nor any account identity can be
// altered client-side.
type OAuthProof struct {
	Stage      string `json:"stage"`
	Purpose    string `json:"purpose"`
	Provider   string `json:"provider"`
	State      string `json:"state"`
	Client     string `json:"client"`
	IP         string `json:"ip"`
	UserID     string `json:"user_id,omitempty"`
	IntentHash string `json:"intent_hash,omitempty"`
}

var consumeOAuthProofScript = redis.NewScript(`
local value = redis.call('GET', KEYS[1])
if not value then
  return nil
end
redis.call('DEL', KEYS[1])
return value
`)

func oauthProofKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return "turnstile:oauth-proof:" + hex.EncodeToString(sum[:])
}

// IssueOAuthProof stores a short-lived server-side proof and returns its
// unguessable handle. Redis is required while Turnstile is active: silently
// falling back would make one-time consumption unreliable across instances.
func IssueOAuthProof(ctx context.Context, rdb *redis.Client, proof OAuthProof, ttl time.Duration) (string, error) {
	if rdb == nil {
		return "", ErrProofUnavailable
	}
	if ttl <= 0 || strings.TrimSpace(proof.Stage) == "" || strings.TrimSpace(proof.Purpose) == "" ||
		strings.TrimSpace(proof.Provider) == "" || strings.TrimSpace(proof.State) == "" ||
		strings.TrimSpace(proof.Client) == "" || strings.TrimSpace(proof.IP) == "" {
		return "", fmt.Errorf("%w: incomplete proof", ErrProofRejected)
	}
	payload, err := json.Marshal(proof)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrProofUnavailable, err)
	}
	for attempts := 0; attempts < 3; attempts++ {
		random := make([]byte, 32)
		if _, err := rand.Read(random); err != nil {
			return "", fmt.Errorf("%w: %v", ErrProofUnavailable, err)
		}
		token := base64.RawURLEncoding.EncodeToString(random)
		stored, err := rdb.SetNX(ctx, oauthProofKey(token), payload, ttl).Result()
		if err != nil {
			return "", fmt.Errorf("%w: %v", ErrProofUnavailable, err)
		}
		if stored {
			return token, nil
		}
	}
	return "", fmt.Errorf("%w: random token collision", ErrProofUnavailable)
}

// ConsumeOAuthProof atomically reads and deletes a proof before comparing its
// binding data. A mismatched or malformed proof is deliberately burned.
func ConsumeOAuthProof(ctx context.Context, rdb *redis.Client, token string, expected OAuthProof) error {
	if rdb == nil {
		return ErrProofUnavailable
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return fmt.Errorf("%w: missing proof", ErrProofRejected)
	}
	raw, err := consumeOAuthProofScript.Run(ctx, rdb, []string{oauthProofKey(token)}).Text()
	if errors.Is(err, redis.Nil) {
		return fmt.Errorf("%w: expired or already used", ErrProofRejected)
	}
	if err != nil {
		return fmt.Errorf("%w: %v", ErrProofUnavailable, err)
	}
	var actual OAuthProof
	if err := json.Unmarshal([]byte(raw), &actual); err != nil {
		return fmt.Errorf("%w: invalid stored proof", ErrProofRejected)
	}
	if actual != expected {
		return fmt.Errorf("%w: proof binding mismatch", ErrProofRejected)
	}
	return nil
}

func HashOAuthIntent(intent string) string {
	sum := sha256.Sum256([]byte(intent))
	return hex.EncodeToString(sum[:])
}
