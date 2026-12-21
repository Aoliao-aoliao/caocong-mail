package v1

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/nodemail/backend/internal/models"
)

func TestOrganizationSubscriptionResponseKeepsPlanAndAddsSendUsage(t *testing.T) {
	response := organizationSubscriptionResponse{
		Subscription: &models.Subscription{
			ID: uuid.New(), Plan: &models.Plan{Name: "Business", Scope: "business", SendPerDay: 500},
		},
		SendUsage: organizationSendUsage{SentToday: 125, Limit: 500, Active: true},
	}
	raw, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded["plan"]) == 0 {
		t.Fatalf("response lost the existing top-level plan shape: %s", raw)
	}
	var usage organizationSendUsage
	if err := json.Unmarshal(decoded["send_usage"], &usage); err != nil {
		t.Fatalf("decode send_usage: %v; body=%s", err, raw)
	}
	if usage.SentToday != 125 || usage.Limit != 500 || usage.Unlimited || !usage.Active {
		t.Fatalf("send_usage = %+v", usage)
	}
}
