package mailrule

import (
	"testing"

	"github.com/nodemail/backend/internal/models"
)

func TestNormalizeAndValidateAndMatch(t *testing.T) {
	rule := models.Rule{
		Name: " Important mail ",
		Conditions: models.RuleConditions{
			Logic: "AND",
			Conditions: []models.RuleCondition{
				{Field: "from", Op: "contains", Value: "@example.com"},
				{Field: "has_attachment", Op: "is_true"},
				{Field: "size_gt", Op: "greater_than", Value: float64(100)},
			},
		},
		Actions: models.RuleActions{Actions: []models.RuleAction{{Type: "mark_flagged"}}},
	}
	if err := NormalizeAndValidate(&rule); err != nil {
		t.Fatalf("NormalizeAndValidate() error = %v", err)
	}
	if rule.Name != "Important mail" || rule.Conditions.Logic != "all" {
		t.Fatalf("rule not normalized: %#v", rule)
	}
	message := Message{From: "Sender@Example.com", HasAttachment: true, SizeBytes: 101}
	if !Matches(rule.Conditions, message) {
		t.Fatal("expected message to match all conditions")
	}
	message.HasAttachment = false
	if Matches(rule.Conditions, message) {
		t.Fatal("message unexpectedly matched a failed all condition")
	}
}

func TestMatchAnyAndTextOperators(t *testing.T) {
	conditions := models.RuleConditions{
		Logic: "any",
		Conditions: []models.RuleCondition{
			{Field: "subject", Op: "equals", Value: "Monthly Report"},
			{Field: "body", Op: "contains", Value: "urgent"},
		},
	}
	if !Matches(conditions, Message{BodyHTML: "<strong>URGENT</strong>"}) {
		t.Fatal("expected case-insensitive body match")
	}
	if Matches(conditions, Message{Subject: "Something else"}) {
		t.Fatal("message unexpectedly matched any condition")
	}
}

func TestNormalizeAndValidateRejectsUnsafeRules(t *testing.T) {
	tests := []struct {
		name string
		rule models.Rule
	}{
		{
			name: "empty conditions",
			rule: models.Rule{Name: "x", Conditions: models.RuleConditions{Logic: "all"},
				Actions: models.RuleActions{Actions: []models.RuleAction{{Type: "mark_read"}}}},
		},
		{
			name: "unknown action",
			rule: models.Rule{Name: "x", Conditions: models.RuleConditions{Logic: "all", Conditions: []models.RuleCondition{{Field: "from", Op: "contains", Value: "x"}}},
				Actions: models.RuleActions{Actions: []models.RuleAction{{Type: "run_command", Value: "rm"}}}},
		},
		{
			name: "invalid forward",
			rule: models.Rule{Name: "x", Conditions: models.RuleConditions{Logic: "all", Conditions: []models.RuleCondition{{Field: "from", Op: "contains", Value: "x"}}},
				Actions: models.RuleActions{Actions: []models.RuleAction{{Type: "forward", Value: "Name <person@example.com>"}}}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := NormalizeAndValidate(&test.rule); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}
