// Package mailrule validates and evaluates user-defined inbound mail rules.
// Database lookups and mutations stay in the SMTP/API layers; this package is
// deliberately pure so the exact rule semantics can be tested independently.
package mailrule

import (
	"fmt"
	"net/mail"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/nodemail/backend/internal/models"
)

const (
	MaxConditions = 20
	MaxActions    = 20
)

type Message struct {
	From          string
	To            []string
	Cc            []string
	ReplyTo       string
	Subject       string
	BodyText      string
	BodyHTML      string
	HasAttachment bool
	SizeBytes     int64
}

var textFields = map[string]struct{}{
	"from": {}, "to": {}, "subject": {}, "body": {}, "cc": {}, "reply_to": {}, "header": {},
}

var textOperators = map[string]struct{}{
	"contains": {}, "not_contains": {}, "equals": {}, "starts_with": {}, "ends_with": {},
}

var noValueActions = map[string]struct{}{
	"mark_read": {}, "mark_flagged": {}, "delete": {}, "mark_spam": {}, "notify": {},
}

// NormalizeAndValidate accepts the current browser contract and the legacy
// AND/OR spelling, trims values and rejects rules that the delivery path cannot
// execute safely.
func NormalizeAndValidate(rule *models.Rule) error {
	if rule == nil {
		return fmt.Errorf("rule is required")
	}
	rule.Name = strings.TrimSpace(rule.Name)
	rule.Description = strings.TrimSpace(rule.Description)
	if rule.Name == "" || len([]rune(rule.Name)) > 64 {
		return fmt.Errorf("rule name must contain 1 to 64 characters")
	}
	if len([]rune(rule.Description)) > 500 {
		return fmt.Errorf("rule description must not exceed 500 characters")
	}
	if rule.Priority < -10000 || rule.Priority > 10000 {
		return fmt.Errorf("rule priority must be between -10000 and 10000")
	}

	switch strings.ToLower(strings.TrimSpace(rule.Conditions.Logic)) {
	case "all", "and", "":
		rule.Conditions.Logic = "all"
	case "any", "or":
		rule.Conditions.Logic = "any"
	default:
		return fmt.Errorf("condition match type must be all or any")
	}
	if len(rule.Conditions.Conditions) == 0 || len(rule.Conditions.Conditions) > MaxConditions {
		return fmt.Errorf("a rule must contain 1 to %d conditions", MaxConditions)
	}
	for i := range rule.Conditions.Conditions {
		condition := &rule.Conditions.Conditions[i]
		condition.Field = strings.ToLower(strings.TrimSpace(condition.Field))
		condition.Op = strings.ToLower(strings.TrimSpace(condition.Op))
		if _, ok := textFields[condition.Field]; ok {
			if _, ok := textOperators[condition.Op]; !ok {
				return fmt.Errorf("unsupported operator for condition %d", i+1)
			}
			value := strings.TrimSpace(stringValue(condition.Value))
			if value == "" || len([]rune(value)) > 1000 {
				return fmt.Errorf("condition %d must contain a value of at most 1000 characters", i+1)
			}
			condition.Value = value
			continue
		}
		switch condition.Field {
		case "has_attachment":
			if condition.Op != "is_true" && condition.Op != "is_false" {
				return fmt.Errorf("attachment condition must use is_true or is_false")
			}
			condition.Value = ""
		case "size_gt", "size_lt", "size_bytes":
			if condition.Op != "greater_than" && condition.Op != "less_than" && condition.Op != "equals" {
				return fmt.Errorf("size condition uses an unsupported operator")
			}
			size, err := numberValue(condition.Value)
			if err != nil || size < 0 || size > 1024*1024*1024 {
				return fmt.Errorf("size condition must be between 0 and 1073741824 bytes")
			}
			condition.Value = strconv.FormatInt(size, 10)
		default:
			return fmt.Errorf("unsupported condition field %q", condition.Field)
		}
	}

	if len(rule.Actions.Actions) == 0 || len(rule.Actions.Actions) > MaxActions {
		return fmt.Errorf("a rule must contain 1 to %d actions", MaxActions)
	}
	for i := range rule.Actions.Actions {
		action := &rule.Actions.Actions[i]
		action.Type = strings.ToLower(strings.TrimSpace(action.Type))
		action.Value = strings.TrimSpace(action.Value)
		if _, ok := noValueActions[action.Type]; ok {
			action.Value = ""
			continue
		}
		switch action.Type {
		case "add_tag":
			if _, err := uuid.Parse(action.Value); err != nil {
				return fmt.Errorf("label action %d has an invalid label", i+1)
			}
		case "move_to_folder":
			switch action.Value {
			case "system:inbox", "system:archived", "system:spam", "system:trash":
			default:
				return fmt.Errorf("folder action %d has an unsupported folder", i+1)
			}
		case "forward":
			address, err := mail.ParseAddress(action.Value)
			if err != nil || !strings.EqualFold(strings.TrimSpace(address.Address), action.Value) || len(action.Value) > 320 {
				return fmt.Errorf("forward action %d has an invalid address", i+1)
			}
			action.Value = strings.ToLower(address.Address)
		default:
			return fmt.Errorf("unsupported action %q", action.Type)
		}
	}
	return nil
}

func Matches(conditions models.RuleConditions, message Message) bool {
	if len(conditions.Conditions) == 0 {
		return false
	}
	matchAny := strings.EqualFold(conditions.Logic, "any") || strings.EqualFold(conditions.Logic, "or")
	for _, condition := range conditions.Conditions {
		matched := conditionMatches(condition, message)
		if matchAny && matched {
			return true
		}
		if !matchAny && !matched {
			return false
		}
	}
	return !matchAny
}

func conditionMatches(condition models.RuleCondition, message Message) bool {
	field := strings.ToLower(strings.TrimSpace(condition.Field))
	op := strings.ToLower(strings.TrimSpace(condition.Op))
	if field == "has_attachment" {
		return (op == "is_true" && message.HasAttachment) || (op == "is_false" && !message.HasAttachment)
	}
	if field == "size_gt" || field == "size_lt" || field == "size_bytes" {
		value, err := numberValue(condition.Value)
		if err != nil {
			return false
		}
		switch op {
		case "greater_than":
			return message.SizeBytes > value
		case "less_than":
			return message.SizeBytes < value
		case "equals":
			return message.SizeBytes == value
		default:
			return false
		}
	}

	var actual string
	switch field {
	case "from":
		actual = message.From
	case "to":
		actual = strings.Join(message.To, "\n")
	case "cc":
		actual = strings.Join(message.Cc, "\n")
	case "reply_to":
		actual = message.ReplyTo
	case "subject":
		actual = message.Subject
	case "body":
		actual = message.BodyText + "\n" + message.BodyHTML
	case "header":
		actual = strings.Join([]string{message.From, strings.Join(message.To, "\n"), strings.Join(message.Cc, "\n"), message.ReplyTo, message.Subject}, "\n")
	default:
		return false
	}
	actual = strings.ToLower(actual)
	wanted := strings.ToLower(strings.TrimSpace(stringValue(condition.Value)))
	switch op {
	case "contains":
		return strings.Contains(actual, wanted)
	case "not_contains":
		return !strings.Contains(actual, wanted)
	case "equals":
		return strings.TrimSpace(actual) == wanted
	case "starts_with":
		return strings.HasPrefix(strings.TrimSpace(actual), wanted)
	case "ends_with":
		return strings.HasSuffix(strings.TrimSpace(actual), wanted)
	default:
		return false
	}
}

func stringValue(value interface{}) string {
	switch typed := value.(type) {
	case string:
		return typed
	case jsonNumber:
		return string(typed)
	default:
		return fmt.Sprint(value)
	}
}

// jsonNumber keeps this package independent from a specific JSON decoder while
// still accepting number-like string aliases used in tests and older clients.
type jsonNumber string

func numberValue(value interface{}) (int64, error) {
	switch typed := value.(type) {
	case int:
		return int64(typed), nil
	case int32:
		return int64(typed), nil
	case int64:
		return typed, nil
	case float64:
		if typed != float64(int64(typed)) {
			return 0, fmt.Errorf("not an integer")
		}
		return int64(typed), nil
	default:
		return strconv.ParseInt(strings.TrimSpace(fmt.Sprint(value)), 10, 64)
	}
}
