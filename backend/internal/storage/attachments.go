package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/settingsecret"
)

const (
	DefaultAttachmentRetentionDays = 0
	defaultUploadDir               = "uploads"
	defaultS3Prefix                = "attachments"
)

type AttachmentConfig struct {
	Driver        string
	Endpoint      string
	Region        string
	Bucket        string
	AccessKeyID   string
	SecretKey     string
	Prefix        string
	RetentionDays int
}

type AttachmentObject struct {
	Key         string
	Body        io.ReadCloser
	ContentType string
	Size        int64
}

type AttachmentStore interface {
	Put(ctx context.Context, key string, body io.Reader, size int64, contentType string) error
	Get(ctx context.Context, key string) (*AttachmentObject, error)
	Delete(ctx context.Context, key string) error
	ConfigureLifecycle(ctx context.Context) error
	RetentionDays() int
}

func LoadAttachmentConfig(ctx context.Context, db *pgxpool.Pool) AttachmentConfig {
	cfg := AttachmentConfig{
		Driver:        firstNonEmptyEnv("ATTACHMENT_STORAGE_DRIVER", "local"),
		Endpoint:      strings.TrimSpace(os.Getenv("ATTACHMENT_S3_ENDPOINT")),
		Region:        strings.TrimSpace(os.Getenv("ATTACHMENT_S3_REGION")),
		Bucket:        strings.TrimSpace(os.Getenv("ATTACHMENT_S3_BUCKET")),
		AccessKeyID:   strings.TrimSpace(os.Getenv("ATTACHMENT_S3_ACCESS_KEY_ID")),
		SecretKey:     strings.TrimSpace(os.Getenv("ATTACHMENT_S3_SECRET_ACCESS_KEY")),
		Prefix:        strings.TrimSpace(os.Getenv("ATTACHMENT_S3_PREFIX")),
		RetentionDays: parsePositiveInt(os.Getenv("ATTACHMENT_RETENTION_DAYS"), DefaultAttachmentRetentionDays),
	}
	if cfg.Prefix == "" {
		cfg.Prefix = defaultS3Prefix
	}
	if db != nil {
		cfg.Driver = getSettingString(ctx, db, "attachment_storage_driver", cfg.Driver)
		cfg.Endpoint = getSettingString(ctx, db, "attachment_s3_endpoint", cfg.Endpoint)
		cfg.Region = getSettingString(ctx, db, "attachment_s3_region", cfg.Region)
		cfg.Bucket = getSettingString(ctx, db, "attachment_s3_bucket", cfg.Bucket)
		cfg.AccessKeyID = getSettingString(ctx, db, "attachment_s3_access_key_id", cfg.AccessKeyID)
		cfg.SecretKey = getSettingString(ctx, db, "attachment_s3_secret_access_key", cfg.SecretKey)
		cfg.Prefix = getSettingString(ctx, db, "attachment_s3_prefix", cfg.Prefix)
		cfg.RetentionDays = getSettingInt(ctx, db, "attachment_retention_days", cfg.RetentionDays)
	}
	cfg.Driver = strings.ToLower(strings.TrimSpace(cfg.Driver))
	if cfg.Driver == "" {
		cfg.Driver = "local"
	}
	cfg.Endpoint = strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	cfg.Region = strings.TrimSpace(cfg.Region)
	cfg.Bucket = strings.TrimSpace(cfg.Bucket)
	cfg.AccessKeyID = strings.TrimSpace(cfg.AccessKeyID)
	cfg.SecretKey = strings.TrimSpace(cfg.SecretKey)
	cfg.Prefix = cleanObjectPrefix(cfg.Prefix)
	if cfg.Prefix == "" {
		cfg.Prefix = defaultS3Prefix
	}
	if cfg.RetentionDays < 0 {
		cfg.RetentionDays = 0
	}
	return cfg
}

func NewAttachmentStore(ctx context.Context, db *pgxpool.Pool) (AttachmentStore, AttachmentConfig, error) {
	cfg := LoadAttachmentConfig(ctx, db)
	if cfg.Driver == "s3" || cfg.Driver == "b2" || cfg.Driver == "backblaze" {
		store, err := NewS3Store(cfg)
		return store, cfg, err
	}
	return LocalStore{BaseDir: defaultUploadDir, retentionDays: cfg.RetentionDays}, cfg, nil
}

func AttachmentRetentionDays(ctx context.Context, db *pgxpool.Pool) int {
	return LoadAttachmentConfig(ctx, db).RetentionDays
}

func PutAttachment(ctx context.Context, db *pgxpool.Pool, filename string, body io.Reader, size int64, contentType string) (string, int, error) {
	store, cfg, err := NewAttachmentStore(ctx, db)
	if err != nil {
		return "", cfg.RetentionDays, err
	}
	key := ObjectName(filename)
	if cfg.Driver == "s3" || cfg.Driver == "b2" || cfg.Driver == "backblaze" {
		key = JoinObjectKey(cfg.Prefix, key)
	}
	if err := store.Put(ctx, key, body, size, contentType); err != nil {
		return "", cfg.RetentionDays, err
	}
	return key, cfg.RetentionDays, nil
}

func ConfigureAttachmentLifecycle(ctx context.Context, db *pgxpool.Pool) error {
	store, _, err := NewAttachmentStore(ctx, db)
	if err != nil {
		return err
	}
	return store.ConfigureLifecycle(ctx)
}

func GetAttachment(ctx context.Context, db *pgxpool.Pool, key string) (*AttachmentObject, error) {
	store, cfg, err := NewAttachmentStore(ctx, db)
	if err != nil {
		return nil, err
	}
	object, err := store.Get(ctx, key)
	if err == nil {
		return object, nil
	}
	if cfg.Driver == "s3" || cfg.Driver == "b2" || cfg.Driver == "backblaze" {
		if localObject, localErr := (LocalStore{BaseDir: defaultUploadDir}).Get(ctx, key); localErr == nil {
			return localObject, nil
		}
	}
	return nil, err
}

func DeleteAttachment(ctx context.Context, db *pgxpool.Pool, key string) error {
	if strings.TrimSpace(key) == "" {
		return nil
	}
	store, cfg, err := NewAttachmentStore(ctx, db)
	if err != nil {
		return err
	}
	err = store.Delete(ctx, key)
	if cfg.Driver == "s3" || cfg.Driver == "b2" || cfg.Driver == "backblaze" {
		_ = (LocalStore{BaseDir: defaultUploadDir}).Delete(ctx, key)
	}
	return err
}

type LocalStore struct {
	BaseDir       string
	retentionDays int
}

func (s LocalStore) Put(ctx context.Context, key string, body io.Reader, size int64, contentType string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.BaseDir == "" {
		s.BaseDir = defaultUploadDir
	}
	if err := os.MkdirAll(s.BaseDir, 0o755); err != nil {
		return err
	}
	out, err := os.Create(filepath.Join(s.BaseDir, filepath.Base(key)))
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, body)
	return err
}

func (s LocalStore) Get(ctx context.Context, key string) (*AttachmentObject, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.BaseDir == "" {
		s.BaseDir = defaultUploadDir
	}
	filePath := filepath.Join(s.BaseDir, filepath.Base(key))
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	stat, _ := file.Stat()
	contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(key)))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	var size int64
	if stat != nil {
		size = stat.Size()
	}
	return &AttachmentObject{Key: key, Body: file, ContentType: contentType, Size: size}, nil
}

func (s LocalStore) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.BaseDir == "" {
		s.BaseDir = defaultUploadDir
	}
	err := os.Remove(filepath.Join(s.BaseDir, filepath.Base(key)))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (s LocalStore) ConfigureLifecycle(ctx context.Context) error {
	return ctx.Err()
}

func (s LocalStore) RetentionDays() int {
	return s.retentionDays
}

type S3Store struct {
	cfg    AttachmentConfig
	client *http.Client
}

func NewS3Store(cfg AttachmentConfig) (S3Store, error) {
	if cfg.Endpoint == "" || cfg.Region == "" || cfg.Bucket == "" || cfg.AccessKeyID == "" || cfg.SecretKey == "" {
		return S3Store{}, fmt.Errorf("s3 attachment storage is not fully configured")
	}
	if _, err := url.ParseRequestURI(cfg.Endpoint); err != nil {
		return S3Store{}, fmt.Errorf("invalid s3 endpoint: %w", err)
	}
	return S3Store{
		cfg: cfg,
		client: &http.Client{
			Timeout: 90 * time.Second,
		},
	}, nil
}

func (s S3Store) Put(ctx context.Context, key string, body io.Reader, size int64, contentType string) error {
	payload, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	objectURL := s.objectURL(key, "")
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, objectURL, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Content-Length", strconv.Itoa(len(payload)))
	s.sign(req, payload)
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("s3 put object failed: %s %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	return nil
}

func (s S3Store) Get(ctx context.Context, key string) (*AttachmentObject, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.objectURL(key, ""), nil)
	if err != nil {
		return nil, err
	}
	s.sign(req, nil)
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("s3 get object failed: %s %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	return &AttachmentObject{
		Key:         key,
		Body:        resp.Body,
		ContentType: resp.Header.Get("Content-Type"),
		Size:        resp.ContentLength,
	}, nil
}

func (s S3Store) Delete(ctx context.Context, key string) error {
	versions, err := s.objectVersions(ctx, key)
	if err != nil {
		return err
	}
	if len(versions) > 0 {
		var firstErr error
		for _, versionID := range versions {
			if deleteErr := s.deleteObjectVersion(ctx, key, versionID); deleteErr != nil && firstErr == nil {
				firstErr = deleteErr
			}
		}
		return firstErr
	}
	return s.deleteObjectVersion(ctx, key, "")
}

func (s S3Store) deleteObjectVersion(ctx context.Context, key string, versionID string) error {
	rawQuery := ""
	if versionID != "" {
		rawQuery = "versionId=" + url.QueryEscape(versionID)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, s.objectURL(key, rawQuery), nil)
	if err != nil {
		return err
	}
	s.sign(req, nil)
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("s3 delete object failed: %s %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	return nil
}

func (s S3Store) objectVersions(ctx context.Context, key string) ([]string, error) {
	query := "versions&prefix=" + url.QueryEscape(strings.TrimLeft(path.Clean("/"+key), "/")) + "&max-keys=1000"
	versions := []string{}
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.bucketURL(query), nil)
		if err != nil {
			return nil, err
		}
		s.sign(req, nil)
		resp, err := s.client.Do(req)
		if err != nil {
			return nil, err
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusNotImplemented {
			return nil, nil
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("s3 list object versions failed: %s %s", resp.Status, strings.TrimSpace(string(body)))
		}
		versions = append(versions, objectVersionIDsFromXML(body, key)...)
		nextVersionID, nextKeyMarker, truncated := objectVersionPaginationFromXML(body)
		if !truncated || nextKeyMarker == "" {
			break
		}
		query = "versions&prefix=" + url.QueryEscape(strings.TrimLeft(path.Clean("/"+key), "/")) +
			"&key-marker=" + url.QueryEscape(nextKeyMarker) +
			"&version-id-marker=" + url.QueryEscape(nextVersionID) +
			"&max-keys=1000"
	}
	return versions, nil
}

func objectVersionIDsFromXML(body []byte, key string) []string {
	type objectVersion struct {
		Key       string `xml:"Key"`
		VersionID string `xml:"VersionId"`
	}
	type listVersionsResult struct {
		Versions      []objectVersion `xml:"Version"`
		DeleteMarkers []objectVersion `xml:"DeleteMarker"`
	}
	var result listVersionsResult
	if err := xml.Unmarshal(body, &result); err != nil {
		return nil
	}
	versions := []string{}
	for _, item := range append(result.Versions, result.DeleteMarkers...) {
		if item.Key == key && item.VersionID != "" {
			versions = append(versions, item.VersionID)
		}
	}
	return versions
}

func objectVersionPaginationFromXML(body []byte) (string, string, bool) {
	type listVersionsResult struct {
		IsTruncated         bool   `xml:"IsTruncated"`
		NextKeyMarker       string `xml:"NextKeyMarker"`
		NextVersionIDMarker string `xml:"NextVersionIdMarker"`
	}
	var result listVersionsResult
	if err := xml.Unmarshal(body, &result); err != nil {
		return "", "", false
	}
	return result.NextVersionIDMarker, result.NextKeyMarker, result.IsTruncated
}

func (s S3Store) ConfigureLifecycle(ctx context.Context) error {
	existingRules, err := s.getLifecycleRuleXML(ctx)
	if err != nil {
		return err
	}
	rules := make([]string, 0, len(existingRules)+1)
	for _, item := range existingRules {
		ruleID := extractLifecycleRuleID(item)
		if ruleID == "nodemail-attachment-retention" ||
			ruleID == "nodemail-attachment-retention_marker" ||
			ruleID == "nodemail-attachment-retention-delete" {
			continue
		}
		rules = append(rules, item)
	}
	if s.cfg.RetentionDays > 0 {
		prefix := strings.TrimSuffix(s.cfg.Prefix, "/")
		if prefix != "" {
			prefix += "/"
		}
		ruleXML, err := attachmentLifecycleRuleXML(prefix, s.cfg.RetentionDays)
		if err != nil {
			return err
		}
		rules = append(rules, ruleXML...)
	}
	if len(rules) == 0 {
		return s.deleteBucketLifecycle(ctx)
	}
	return s.putLifecycleRules(ctx, rules)
}

func (s S3Store) putLifecycleRules(ctx context.Context, rules []string) error {
	body := []byte(xml.Header + `<LifecycleConfiguration xmlns="http://s3.amazonaws.com/doc/2006-03-01/">` + strings.Join(rules, "") + `</LifecycleConfiguration>`)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, s.bucketURL("lifecycle"), bytes.NewReader(body))
	if err != nil {
		return err
	}
	bodyMD5 := md5.Sum(body)
	req.Header.Set("Content-Type", "application/xml")
	req.Header.Set("Content-MD5", base64.StdEncoding.EncodeToString(bodyMD5[:]))
	req.Header.Set("Content-Length", strconv.Itoa(len(body)))
	s.sign(req, body)
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("s3 lifecycle update failed: %s %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	return nil
}

func (s S3Store) deleteBucketLifecycle(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, s.bucketURL("lifecycle"), nil)
	if err != nil {
		return err
	}
	s.sign(req, nil)
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("s3 lifecycle delete failed: %s %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	return nil
}

func (s S3Store) getLifecycleRuleXML(ctx context.Context) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.bucketURL("lifecycle"), nil)
	if err != nil {
		return nil, err
	}
	s.sign(req, nil)
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if resp.StatusCode == http.StatusNotFound || strings.Contains(string(body), "NoSuchLifecycleConfiguration") {
		return nil, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("s3 lifecycle read failed: %s %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return lifecycleRuleFragments(string(body)), nil
}

func attachmentLifecycleRuleXML(prefix string, days int) ([]string, error) {
	type expiration struct {
		Days                      *int  `xml:"Days,omitempty"`
		ExpiredObjectDeleteMarker *bool `xml:"ExpiredObjectDeleteMarker,omitempty"`
	}
	type noncurrentVersionExpiration struct {
		NoncurrentDays int `xml:"NoncurrentDays"`
	}
	type filter struct {
		Prefix string `xml:"Prefix,omitempty"`
	}
	type rule struct {
		XMLName                     xml.Name                     `xml:"Rule"`
		ID                          string                       `xml:"ID"`
		Filter                      filter                       `xml:"Filter"`
		Status                      string                       `xml:"Status"`
		Expiration                  *expiration                  `xml:"Expiration,omitempty"`
		NoncurrentVersionExpiration *noncurrentVersionExpiration `xml:"NoncurrentVersionExpiration,omitempty"`
	}
	expirationDays := days
	deleteMarker := true
	items := []rule{
		{
			ID:         "nodemail-attachment-retention",
			Filter:     filter{Prefix: prefix},
			Status:     "Enabled",
			Expiration: &expiration{Days: &expirationDays},
		},
		{
			ID:         "nodemail-attachment-retention_marker",
			Filter:     filter{Prefix: prefix},
			Status:     "Enabled",
			Expiration: &expiration{ExpiredObjectDeleteMarker: &deleteMarker},
		},
		{
			ID:                          "nodemail-attachment-retention-delete",
			Filter:                      filter{Prefix: prefix},
			Status:                      "Enabled",
			NoncurrentVersionExpiration: &noncurrentVersionExpiration{NoncurrentDays: 1},
		},
	}
	fragments := make([]string, 0, len(items))
	for _, item := range items {
		payload, err := xml.Marshal(item)
		if err != nil {
			return nil, err
		}
		fragments = append(fragments, string(payload))
	}
	return fragments, nil
}

func lifecycleRuleFragments(text string) []string {
	rules := []string{}
	offset := 0
	for {
		startRel := strings.Index(text[offset:], "<Rule")
		if startRel < 0 {
			break
		}
		start := offset + startRel
		endRel := strings.Index(text[start:], "</Rule>")
		if endRel < 0 {
			break
		}
		end := start + endRel + len("</Rule>")
		rules = append(rules, text[start:end])
		offset = end
	}
	return rules
}

func extractLifecycleRuleID(ruleXML string) string {
	type rule struct {
		ID string `xml:"ID"`
	}
	var item rule
	if err := xml.Unmarshal([]byte(ruleXML), &item); err != nil {
		return ""
	}
	return strings.TrimSpace(item.ID)
}

func (s S3Store) RetentionDays() int {
	return s.cfg.RetentionDays
}

func (s S3Store) objectURL(key string, rawQuery string) string {
	cleanKey := strings.TrimLeft(path.Clean("/"+key), "/")
	return strings.TrimRight(s.cfg.Endpoint, "/") + "/" + url.PathEscape(s.cfg.Bucket) + "/" + escapePath(cleanKey) + querySuffix(rawQuery)
}

func (s S3Store) bucketURL(rawQuery string) string {
	return strings.TrimRight(s.cfg.Endpoint, "/") + "/" + url.PathEscape(s.cfg.Bucket) + querySuffix(rawQuery)
}

func (s S3Store) sign(req *http.Request, payload []byte) {
	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	shortDate := now.Format("20060102")
	payloadHash := sha256Hex(payload)
	req.Header.Set("Host", req.URL.Host)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	req.Header.Set("X-Amz-Date", amzDate)

	signedHeaders := signedHeaderNames(req.Header)
	canonicalRequest := strings.Join([]string{
		req.Method,
		canonicalURI(req.URL.EscapedPath()),
		canonicalQuery(req.URL.RawQuery),
		canonicalHeaders(req.Header, signedHeaders),
		strings.Join(signedHeaders, ";"),
		payloadHash,
	}, "\n")
	scope := shortDate + "/" + s.cfg.Region + "/s3/aws4_request"
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")
	signingKey := awsSigningKey(s.cfg.SecretKey, shortDate, s.cfg.Region)
	signature := hex.EncodeToString(hmacSHA256(signingKey, []byte(stringToSign)))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+s.cfg.AccessKeyID+"/"+scope+", SignedHeaders="+strings.Join(signedHeaders, ";")+", Signature="+signature)
}

func JoinObjectKey(prefix string, key string) string {
	prefix = cleanObjectPrefix(prefix)
	key = strings.TrimLeft(path.Clean("/"+key), "/")
	if prefix == "" {
		return key
	}
	return prefix + "/" + key
}

func ObjectName(filename string) string {
	name := filepath.Base(strings.TrimSpace(filename))
	if name == "." || name == string(filepath.Separator) || name == "" {
		name = "attachment"
	}
	name = strings.ReplaceAll(name, "\x00", "")
	return uuid.New().String() + "-" + name
}

func firstNonEmptyEnv(key string, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func getSettingString(ctx context.Context, db *pgxpool.Pool, key string, fallback string) string {
	var raw []byte
	if err := db.QueryRow(ctx, `SELECT value FROM settings WHERE key=$1`, key).Scan(&raw); err != nil || len(raw) == 0 {
		return fallback
	}
	var value interface{}
	if err := xmlSafeJSONUnmarshal(raw, &value); err != nil {
		return fallback
	}
	text := strings.TrimSpace(fmt.Sprint(value))
	if text == "" {
		return fallback
	}
	if settingsecret.IsSensitive(key) {
		decrypted, err := settingsecret.Decrypt(key, text)
		if err != nil || strings.TrimSpace(decrypted) == "" {
			return fallback
		}
		return strings.TrimSpace(decrypted)
	}
	return text
}

func getSettingInt(ctx context.Context, db *pgxpool.Pool, key string, fallback int) int {
	var raw []byte
	if err := db.QueryRow(ctx, `SELECT value FROM settings WHERE key=$1`, key).Scan(&raw); err != nil || len(raw) == 0 {
		return fallback
	}
	var value interface{}
	if err := xmlSafeJSONUnmarshal(raw, &value); err != nil {
		return fallback
	}
	switch v := value.(type) {
	case float64:
		return int(v)
	case int:
		return v
	case string:
		return parsePositiveInt(v, fallback)
	default:
		return fallback
	}
}

func xmlSafeJSONUnmarshal(raw []byte, target interface{}) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	return decoder.Decode(target)
}

func parsePositiveInt(value string, fallback int) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < 0 {
		return fallback
	}
	return parsed
}

func cleanObjectPrefix(prefix string) string {
	prefix = strings.TrimSpace(strings.ReplaceAll(prefix, "\\", "/"))
	prefix = strings.Trim(prefix, "/")
	if prefix == "." {
		return ""
	}
	return strings.TrimLeft(path.Clean("/"+prefix), "/")
}

func querySuffix(rawQuery string) string {
	if rawQuery == "" {
		return ""
	}
	return "?" + rawQuery
}

func escapePath(value string) string {
	parts := strings.Split(value, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

func canonicalURI(escapedPath string) string {
	if escapedPath == "" {
		return "/"
	}
	return escapedPath
}

func canonicalQuery(rawQuery string) string {
	if rawQuery == "" {
		return ""
	}
	values, _ := url.ParseQuery(rawQuery)
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0)
	for _, key := range keys {
		items := append([]string(nil), values[key]...)
		sort.Strings(items)
		for _, value := range items {
			if value == "" && rawQuery == key {
				parts = append(parts, url.QueryEscape(key)+"=")
			} else {
				parts = append(parts, url.QueryEscape(key)+"="+url.QueryEscape(value))
			}
		}
	}
	if len(parts) == 0 && rawQuery != "" {
		return url.QueryEscape(rawQuery) + "="
	}
	return strings.Join(parts, "&")
}

func signedHeaderNames(headers http.Header) []string {
	seen := map[string]struct{}{}
	keys := make([]string, 0, len(headers))
	for key := range headers {
		lower := strings.ToLower(key)
		if _, ok := seen[lower]; ok {
			continue
		}
		seen[lower] = struct{}{}
		keys = append(keys, lower)
	}
	sort.Strings(keys)
	return keys
}

func canonicalHeaders(headers http.Header, signed []string) string {
	var b strings.Builder
	for _, key := range signed {
		values := headers.Values(key)
		if len(values) == 0 {
			values = headers.Values(http.CanonicalHeaderKey(key))
		}
		for i, value := range values {
			values[i] = strings.Join(strings.Fields(value), " ")
		}
		b.WriteString(key)
		b.WriteByte(':')
		b.WriteString(strings.Join(values, ","))
		b.WriteByte('\n')
	}
	return b.String()
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(data)
	return mac.Sum(nil)
}

func awsSigningKey(secret string, date string, region string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secret), []byte(date))
	kRegion := hmacSHA256(kDate, []byte(region))
	kService := hmacSHA256(kRegion, []byte("s3"))
	return hmacSHA256(kService, []byte("aws4_request"))
}
