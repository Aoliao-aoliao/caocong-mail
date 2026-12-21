package turnstile

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newProofRedis(t *testing.T) (*miniredis.Miniredis, *redis.Client) {
	t.Helper()
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return server, client
}

func TestOAuthProofConcurrentConsumeAllowsExactlyOne(t *testing.T) {
	_, client := newProofRedis(t)
	proof := OAuthProof{Stage: "launch", Purpose: "login", Provider: "nodeloc", State: "state", Client: "client", IP: "127.0.0.1"}
	token, err := IssueOAuthProof(context.Background(), client, proof, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	var successes atomic.Int32
	var group sync.WaitGroup
	for i := 0; i < 20; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			if ConsumeOAuthProof(context.Background(), client, token, proof) == nil {
				successes.Add(1)
			}
		}()
	}
	group.Wait()
	if got := successes.Load(); got != 1 {
		t.Fatalf("successful concurrent consumers = %d, want 1", got)
	}
}

func TestOAuthProofIsOneTimeAndBound(t *testing.T) {
	_, client := newProofRedis(t)
	proof := OAuthProof{Stage: "launch", Purpose: "login", Provider: "nodeloc", State: "state", Client: "client", IP: "127.0.0.1"}
	token, err := IssueOAuthProof(context.Background(), client, proof, time.Minute)
	if err != nil {
		t.Fatalf("IssueOAuthProof() error = %v", err)
	}
	if err := ConsumeOAuthProof(context.Background(), client, token, proof); err != nil {
		t.Fatalf("first ConsumeOAuthProof() error = %v", err)
	}
	if err := ConsumeOAuthProof(context.Background(), client, token, proof); !errors.Is(err, ErrProofRejected) {
		t.Fatalf("second ConsumeOAuthProof() = %v, want ErrProofRejected", err)
	}
}

func TestOAuthProofMismatchIsRejectedAndBurned(t *testing.T) {
	mutations := map[string]func(*OAuthProof){
		"stage":       func(p *OAuthProof) { p.Stage = "launch" },
		"purpose":     func(p *OAuthProof) { p.Purpose = "login" },
		"provider":    func(p *OAuthProof) { p.Provider = "github" },
		"state":       func(p *OAuthProof) { p.State = "other-state" },
		"client":      func(p *OAuthProof) { p.Client = "other-client" },
		"ip":          func(p *OAuthProof) { p.IP = "127.0.0.2" },
		"user":        func(p *OAuthProof) { p.UserID = "other-user" },
		"intent hash": func(p *OAuthProof) { p.IntentHash = "other-intent" },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			_, client := newProofRedis(t)
			proof := OAuthProof{Stage: "callback", Purpose: "bind", Provider: "nodeloc", State: "state", Client: "client", IP: "127.0.0.1", UserID: "user", IntentHash: "intent"}
			token, err := IssueOAuthProof(context.Background(), client, proof, time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			wrong := proof
			mutate(&wrong)
			if err := ConsumeOAuthProof(context.Background(), client, token, wrong); !errors.Is(err, ErrProofRejected) {
				t.Fatalf("mismatch = %v, want ErrProofRejected", err)
			}
			if err := ConsumeOAuthProof(context.Background(), client, token, proof); !errors.Is(err, ErrProofRejected) {
				t.Fatalf("mismatched proof was not burned: %v", err)
			}
		})
	}
}

func TestOAuthProofExpiresAndFailsClosedWithoutRedis(t *testing.T) {
	server, client := newProofRedis(t)
	proof := OAuthProof{Stage: "launch", Purpose: "login", Provider: "nodeloc", State: "state", Client: "client", IP: "127.0.0.1"}
	token, err := IssueOAuthProof(context.Background(), client, proof, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	server.FastForward(2 * time.Second)
	if err := ConsumeOAuthProof(context.Background(), client, token, proof); !errors.Is(err, ErrProofRejected) {
		t.Fatalf("expired proof = %v, want ErrProofRejected", err)
	}
	if _, err := IssueOAuthProof(context.Background(), nil, proof, time.Minute); !errors.Is(err, ErrProofUnavailable) {
		t.Fatalf("nil Redis issue = %v, want ErrProofUnavailable", err)
	}
	if err := ConsumeOAuthProof(context.Background(), nil, "token", proof); !errors.Is(err, ErrProofUnavailable) {
		t.Fatalf("nil Redis consume = %v, want ErrProofUnavailable", err)
	}
}
