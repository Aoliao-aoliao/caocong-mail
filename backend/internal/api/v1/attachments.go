package v1

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/settingsecret"
	"github.com/nodemail/backend/internal/storage"
	"github.com/nodemail/backend/internal/userquota"
	"github.com/nodemail/backend/internal/usersecret"
	"github.com/rs/zerolog/log"
)

type AttachmentHandler struct {
	db *pgxpool.Pool
}

func NewAttachmentHandler(db *pgxpool.Pool) *AttachmentHandler {
	return &AttachmentHandler{db: db}
}

// Typical image host response structure.
type ImageUploadResponse struct {
	Status json.RawMessage `json:"status"`
	Data   json.RawMessage `json:"data"`
}

const (
	maxImageUploadBytes       = int64(10 * 1024 * 1024)
	maxImageHostResponseBytes = int64(1024 * 1024)
)

type imageHostConfig struct {
	APIURL     string
	APIKey     string
	StrategyID string
}

func (h *AttachmentHandler) UploadImage(c *fiber.Ctx) error {
	userID, ok := c.Locals("user_id").(string)
	if !ok || strings.TrimSpace(userID) == "" {
		return fiber.NewError(fiber.StatusUnauthorized, "authentication required")
	}
	// Credentials are selected exclusively by the backend. Reject legacy
	// client-supplied credential channels instead of silently accepting them.
	if strings.TrimSpace(c.Get("X-Image-Host-Key")) != "" {
		return fiber.NewError(400, "图床密钥只能在账号设置中配置")
	}
	fileHeader, err := c.FormFile("file")
	if err != nil {
		return fiber.NewError(400, "请选择要上传的图片")
	}
	if strings.TrimSpace(c.FormValue("image_host_api_key")) != "" || strings.TrimSpace(c.FormValue("imageHostApiKey")) != "" {
		return fiber.NewError(400, "图床密钥只能在账号设置中配置")
	}
	if fileHeader.Size <= 0 {
		return fiber.NewError(400, "图片内容为空")
	}
	if fileHeader.Size > maxImageUploadBytes {
		return fiber.NewError(fiber.StatusRequestEntityTooLarge, "图片不能超过 10MB")
	}

	file, err := fileHeader.Open()
	if err != nil {
		return fiber.NewError(400, "无法读取上传图片")
	}
	defer file.Close()
	image, err := io.ReadAll(io.LimitReader(file, maxImageUploadBytes+1))
	if err != nil {
		return fiber.NewError(400, "无法读取上传图片")
	}
	if int64(len(image)) > maxImageUploadBytes {
		return fiber.NewError(fiber.StatusRequestEntityTooLarge, "图片不能超过 10MB")
	}
	contentType, ok := allowedImageContentType(image)
	if !ok {
		return fiber.NewError(400, "仅支持 JPEG、PNG、GIF 或 WebP 图片")
	}

	ctx := c.Context()
	cfg, err := h.loadImageHostConfig(ctx, userID)
	if err != nil {
		log.Warn().Err(err).Str("user_id", userID).Msg("image host configuration unavailable")
		return fiber.NewError(503, "图床服务尚未正确配置")
	}
	client := &http.Client{Timeout: 60 * time.Second}
	imageURL, err := uploadImageToHost(ctx, client, cfg, imageUploadFilename(contentType), contentType, image)
	if err != nil {
		log.Warn().Err(err).Str("user_id", userID).Msg("image host upload failed")
		return fiber.NewError(502, "图床上传失败，请稍后重试")
	}
	return c.JSON(fiber.Map{"success": true, "url": imageURL})
}

func (h *AttachmentHandler) loadImageHostConfig(ctx context.Context, userID string) (imageHostConfig, error) {
	var storedUserKey string
	if err := h.db.QueryRow(ctx, `SELECT COALESCE(image_host_api_key, '') FROM users WHERE id=$1`, userID).Scan(&storedUserKey); err != nil {
		return imageHostConfig{}, err
	}
	userKey := ""
	if strings.TrimSpace(storedUserKey) != "" {
		decrypted, err := usersecret.DecryptImageHostAPIKey(storedUserKey)
		if err != nil {
			return imageHostConfig{}, errors.New("personal image-host key could not be decrypted")
		}
		userKey = decrypted
	}
	adminURL, err := loadAdminImageHostSetting(ctx, h.db, "default_image_host_api_url")
	if err != nil {
		return imageHostConfig{}, err
	}
	adminKey := ""
	if userKey == "" {
		adminKey, err = loadAdminImageHostSetting(ctx, h.db, "default_image_host_api_key")
		if err != nil {
			return imageHostConfig{}, err
		}
	}
	adminStrategy, err := loadAdminImageHostSetting(ctx, h.db, "default_image_host_strategy_id")
	if err != nil {
		return imageHostConfig{}, err
	}
	cfg := imageHostConfig{
		APIURL: firstNonEmpty(
			adminURL,
			os.Getenv("DEFAULT_IMAGE_HOST_API_URL"),
			os.Getenv("NODEIMAGE_API_URL"),
			"https://image.adbog.com/api/v2/upload",
		),
		APIKey: firstNonEmpty(
			userKey,
			adminKey,
			os.Getenv("DEFAULT_IMAGE_HOST_API_KEY"),
			os.Getenv("NODEIMAGE_API_KEY"),
		),
		StrategyID: firstNonEmpty(
			adminStrategy,
			os.Getenv("DEFAULT_IMAGE_HOST_STRATEGY_ID"),
			os.Getenv("NODEIMAGE_STRATEGY_ID"),
			"2",
		),
	}
	if cfg.APIKey == "" {
		return imageHostConfig{}, errors.New("image-host key is not configured")
	}
	normalizedURL, err := validateHTTPURL(cfg.APIURL)
	if err != nil {
		return imageHostConfig{}, errors.New("image-host endpoint is invalid")
	}
	cfg.APIURL = normalizedURL
	return cfg, nil
}

func loadAdminImageHostSetting(ctx context.Context, db *pgxpool.Pool, key string) (string, error) {
	var raw []byte
	if err := db.QueryRow(ctx, `SELECT value FROM settings WHERE key=$1`, key).Scan(&raw); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		value = unwrapJSONString(string(raw))
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if settingsecret.IsSensitive(key) {
		decrypted, err := settingsecret.Decrypt(key, value)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(decrypted), nil
	}
	return value, nil
}

func allowedImageContentType(image []byte) (string, bool) {
	if len(image) == 0 {
		return "", false
	}
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(http.DetectContentType(image), ";")[0]))
	switch contentType {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return contentType, true
	default:
		return "", false
	}
}

func imageUploadFilename(contentType string) string {
	switch contentType {
	case "image/jpeg":
		return "image.jpg"
	case "image/gif":
		return "image.gif"
	case "image/webp":
		return "image.webp"
	default:
		return "image.png"
	}
}

func validateHTTPURL(raw string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.Fragment != "" {
		return "", errors.New("invalid HTTP URL")
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", errors.New("invalid HTTP URL scheme")
	}
	return parsed.String(), nil
}

func uploadImageToHost(ctx context.Context, client *http.Client, cfg imageHostConfig, filename, contentType string, image []byte) (string, error) {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	partHeader := make(textproto.MIMEHeader)
	partHeader.Set("Content-Disposition", `form-data; name="file"; filename="`+filename+`"`)
	partHeader.Set("Content-Type", contentType)
	part, err := writer.CreatePart(partHeader)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(image); err != nil {
		return "", err
	}
	if cfg.StrategyID != "" {
		if err := writer.WriteField("storage_id", cfg.StrategyID); err != nil {
			return "", err
		}
	}
	if err := writer.Close(); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.APIURL, body)
	if err != nil {
		return "", err
	}
	req.Header.Add("Authorization", "Bearer "+cfg.APIKey)
	req.Header.Add("Accept", "application/json")
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return "", errors.New("image host returned a non-success status")
	}
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxImageHostResponseBytes+1))
	if err != nil {
		return "", err
	}
	if int64(len(respBody)) > maxImageHostResponseBytes {
		return "", errors.New("image host response is too large")
	}
	var uploadRes ImageUploadResponse
	if err := json.Unmarshal(respBody, &uploadRes); err != nil {
		return "", errors.New("image host returned invalid JSON")
	}
	if !imageUploadSucceeded(uploadRes.Status) {
		return "", errors.New("image host rejected the upload")
	}
	var data struct {
		Links struct {
			URL string `json:"url"`
		} `json:"links"`
		URL       string `json:"url"`
		PublicURL string `json:"public_url"`
	}
	if err := json.Unmarshal(uploadRes.Data, &data); err != nil {
		return "", errors.New("image host returned invalid data")
	}
	imageURL := firstNonEmpty(
		strings.TrimSpace(data.Links.URL),
		strings.TrimSpace(data.PublicURL),
		strings.TrimSpace(data.URL),
	)
	if imageURL == "" {
		return "", errors.New("image host response is missing a URL")
	}
	return validateHTTPURL(imageURL)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func imageUploadSucceeded(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}

	var boolStatus bool
	if err := json.Unmarshal(raw, &boolStatus); err == nil {
		return boolStatus
	}

	var stringStatus string
	if err := json.Unmarshal(raw, &stringStatus); err == nil {
		switch strings.ToLower(strings.TrimSpace(stringStatus)) {
		case "success", "ok", "true", "1":
			return true
		}
	}

	return false
}

func (h *AttachmentHandler) UploadAttachment(c *fiber.Ctx) error {
	userID, _ := c.Locals("user_id").(string)
	fileHeader, err := c.FormFile("file")
	if err != nil {
		return fiber.NewError(400, "Missing file upload")
	}

	if fileHeader.Size > 50*1024*1024 {
		return fiber.NewError(400, "File too large (limit 50MB)")
	}

	file, err := fileHeader.Open()
	if err != nil {
		return fiber.NewError(500, "Error reading uploaded file")
	}
	defer file.Close()

	contentType := fileHeader.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	storagePath, retentionDays, err := storage.PutAttachment(c.Context(), h.db, fileHeader.Filename, file, fileHeader.Size, contentType)
	if err != nil {
		log.Error().Err(err).Str("user_id", userID).Msg("failed to save attachment content")
		return fiber.NewError(500, "Error saving attachment")
	}

	attachmentID := uuid.New()
	tx, err := h.db.Begin(c.Context())
	if err != nil {
		_ = storage.DeleteAttachment(context.Background(), h.db, storagePath)
		return fiber.NewError(500, "Error starting attachment record")
	}
	defer tx.Rollback(c.Context())
	if err := userquota.LockAndCheckAdditional(c.Context(), tx, userID, fileHeader.Size); err != nil {
		_ = storage.DeleteAttachment(context.Background(), h.db, storagePath)
		if errors.Is(err, userquota.ErrStorageQuotaExceeded) {
			return fiber.NewError(413, "存储空间不足，请删除邮件或附件后重试")
		}
		return fiber.NewError(500, "Error checking storage quota")
	}

	_, err = tx.Exec(c.Context(),
		`INSERT INTO attachments (id, mail_id, filename, content_type, size_bytes, storage_path, is_inline, uploaded_by_user_id)
		VALUES ($1, NULL, $2, $3, $4, $5, $6, $7)`,
		attachmentID, fileHeader.Filename, contentType, fileHeader.Size, storagePath, false, userID,
	)

	if err != nil {
		_ = storage.DeleteAttachment(context.Background(), h.db, storagePath)
		return fiber.NewError(500, "Error saving attachment record")
	}
	if err := tx.Commit(c.Context()); err != nil {
		_ = storage.DeleteAttachment(context.Background(), h.db, storagePath)
		return fiber.NewError(500, "Error committing attachment record")
	}

	return c.JSON(fiber.Map{
		"contentType":   contentType,
		"filename":      fileHeader.Filename,
		"id":            attachmentID,
		"retentionDays": retentionDays,
		"size":          fileHeader.Size,
	})
}
func (h *AttachmentHandler) DeleteAttachment(c *fiber.Ctx) error {
	userID, _ := c.Locals("user_id").(string)
	attID := c.Params("attId")
	if attID == "" {
		return fiber.NewError(400, "Missing attachment ID")
	}

	var storagePath string
	var mailID *string
	var uploadedByUserID *string
	err := h.db.QueryRow(context.Background(), `
		SELECT storage_path, mail_id, uploaded_by_user_id FROM attachments WHERE id=$1
	`, attID).Scan(&storagePath, &mailID, &uploadedByUserID)
	if err != nil {
		return fiber.NewError(404, "Attachment not found")
	}

	// Only the uploader can delete a pending (mail_id=NULL) attachment
	// Attachments already linked to a mail cannot be deleted this way
	if mailID != nil {
		return fiber.NewError(403, "Cannot delete attachment already linked to a mail")
	}
	if uploadedByUserID == nil || *uploadedByUserID != userID {
		return fiber.NewError(403, "forbidden")
	}

	_, err = h.db.Exec(context.Background(), `DELETE FROM attachments WHERE id=$1`, attID)
	if err != nil {
		return fiber.NewError(500, "Error deleting attachment record")
	}

	_ = storage.DeleteAttachment(context.Background(), h.db, storagePath)

	return c.JSON(fiber.Map{"success": true})
}

func (h *AttachmentHandler) DownloadAttachment(c *fiber.Ctx) error {
	userID, _ := c.Locals("user_id").(string)
	isAdmin, _ := c.Locals("is_admin").(bool)
	attID := c.Params("attId")
	if attID == "" {
		return fiber.NewError(400, "Missing attachment ID")
	}

	var storagePath string
	var contentType string
	var filename string
	var mailID *string
	var uploadedByUserID *string
	err := h.db.QueryRow(context.Background(), `
		SELECT a.storage_path, a.content_type, a.filename, a.mail_id::text, a.uploaded_by_user_id::text
		FROM attachments a
		LEFT JOIN mails m ON m.id = a.mail_id
		LEFT JOIN mailboxes mb ON mb.id = m.mailbox_id
		WHERE a.id=$1
	`, attID).Scan(&storagePath, &contentType, &filename, &mailID, &uploadedByUserID)
	if err != nil {
		return fiber.NewError(404, "Attachment not found")
	}
	allowed := uploadedByUserID != nil && *uploadedByUserID == userID
	if mailID != nil {
		allowed = canReadMail(h.db, *mailID, userID, isAdmin)
	}
	if !allowed {
		return fiber.NewError(403, "forbidden")
	}

	safeName := sanitizeAttachmentName(filename)
	object, err := storage.GetAttachment(c.Context(), h.db, storagePath)
	if err != nil {
		return fiber.NewError(404, "Attachment file not found")
	}
	// Read the object fully before responding. c.SendStream() reads the body
	// lazily after this handler returns, but a store body backed by a network
	// stream (e.g. an S3 HTTP response) gets closed/cancelled once the handler
	// returns, which truncated the download to 0 bytes. Attachments are size
	// bounded, so buffering is safe.
	data, readErr := io.ReadAll(object.Body)
	object.Body.Close()
	if readErr != nil {
		return fiber.NewError(500, "Failed to read attachment")
	}
	if contentType == "" {
		contentType = object.ContentType
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	c.Set("Content-Type", contentType)
	disposition := "attachment"
	// SVG and other active image formats can execute script when rendered in a
	// browser. Only render inert raster formats inline; force every other
	// attachment to download.
	if safeInlineImageType(contentType) {
		disposition = "inline"
		c.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	}
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Content-Disposition",
		disposition+"; filename=\""+safeName+"\"; filename*=UTF-8''"+url.PathEscape(filename))
	return c.Send(data)
}

func safeInlineImageType(contentType string) bool {
	mediaType := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	switch mediaType {
	case "image/jpeg", "image/png", "image/gif", "image/webp", "image/avif", "image/bmp":
		return true
	default:
		return false
	}
}

func sanitizeAttachmentName(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\n", "")
	s = strings.ReplaceAll(s, "\"", "")
	s = strings.ReplaceAll(s, "\\", "")
	if s == "" {
		return "attachment"
	}
	return s
}
