package storage

import (
	"strings"
	"testing"
)

func TestJoinObjectKeyCleansPrefix(t *testing.T) {
	got := JoinObjectKey("/attachments//", "../file.txt")
	if got != "attachments/file.txt" {
		t.Fatalf("JoinObjectKey() = %q, want %q", got, "attachments/file.txt")
	}
}

func TestAttachmentLifecycleRuleXML(t *testing.T) {
	rules, err := attachmentLifecycleRuleXML("attachments/", 7)
	if err != nil {
		t.Fatalf("attachmentLifecycleRuleXML returned error: %v", err)
	}
	joined := strings.Join(rules, "")
	for _, want := range []string{
		"<ID>nodemail-attachment-retention</ID>",
		"<Days>7</Days>",
		"<ID>nodemail-attachment-retention_marker</ID>",
		"<ExpiredObjectDeleteMarker>true</ExpiredObjectDeleteMarker>",
		"<ID>nodemail-attachment-retention-delete</ID>",
		"<NoncurrentDays>1</NoncurrentDays>",
		"<Prefix>attachments/</Prefix>",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("lifecycle rules missing %q in %s", want, joined)
		}
	}
}

func TestLifecycleRuleFragmentsAndID(t *testing.T) {
	xmlText := `<LifecycleConfiguration><Rule><ID>keep-me</ID><Status>Enabled</Status></Rule><Rule><ID>nodemail-attachment-retention</ID><Status>Enabled</Status></Rule></LifecycleConfiguration>`
	rules := lifecycleRuleFragments(xmlText)
	if len(rules) != 2 {
		t.Fatalf("lifecycleRuleFragments returned %d rules, want 2", len(rules))
	}
	if id := extractLifecycleRuleID(rules[0]); id != "keep-me" {
		t.Fatalf("extractLifecycleRuleID() = %q, want keep-me", id)
	}
}

func TestObjectVersionsDecode(t *testing.T) {
	xmlText := `<ListVersionsResult><IsTruncated>true</IsTruncated><NextKeyMarker>attachments/a.txt</NextKeyMarker><NextVersionIdMarker>two</NextVersionIdMarker><Version><Key>attachments/a.txt</Key><VersionId>one</VersionId></Version><DeleteMarker><Key>attachments/a.txt</Key><VersionId>two</VersionId></DeleteMarker><Version><Key>attachments/b.txt</Key><VersionId>other</VersionId></Version></ListVersionsResult>`
	versions := objectVersionIDsFromXML([]byte(xmlText), "attachments/a.txt")
	if len(versions) != 2 || versions[0] != "one" || versions[1] != "two" {
		t.Fatalf("objectVersionIDsFromXML() = %#v, want [one two]", versions)
	}
	nextVersionID, nextKeyMarker, truncated := objectVersionPaginationFromXML([]byte(xmlText))
	if !truncated || nextVersionID != "two" || nextKeyMarker != "attachments/a.txt" {
		t.Fatalf("objectVersionPaginationFromXML() = %q, %q, %v", nextVersionID, nextKeyMarker, truncated)
	}
}
