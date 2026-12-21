package models

import (
	"time"

	"github.com/google/uuid"
)

// User represents a CaoCong Mail account
type User struct {
	ID                        uuid.UUID `json:"id" db:"id"`
	Username                  string    `json:"username" db:"username"`
	Email                     string    `json:"email,omitempty" db:"email"`
	EmailVerified             bool      `json:"email_verified" db:"email_verified"`
	CanUsePasswordRecovery    bool      `json:"can_use_password_recovery" db:"-"`
	ExternalID                string    `json:"external_id" db:"external_id"`
	Provider                  string    `json:"provider" db:"provider"`
	PasswordHash              string    `json:"-" db:"password_hash"`
	TOTPSecret                string    `json:"-" db:"totp_secret"`
	TOTPEnabled               bool      `json:"totp_enabled" db:"totp_enabled"`
	Timezone                  string    `json:"timezone" db:"timezone"`
	Level                     int       `json:"level" db:"level"`
	IsAdmin                   bool      `json:"is_admin" db:"is_admin"`
	IsActive                  bool      `json:"is_active" db:"is_active"`
	QuotaStorageMBOverride    *int      `json:"quota_storage_mb_override" db:"quota_storage_mb_override"`
	QuotaMailboxesOverride    *int      `json:"quota_mailboxes_override" db:"quota_mailboxes_override"`
	QuotaSendPerDayOverride   *int      `json:"quota_send_per_day_override" db:"quota_send_per_day_override"`
	PointsBalance             int       `json:"points_balance" db:"points_balance"`
	AvatarURL                 string    `json:"avatar_url,omitempty" db:"avatar_url"`
	ImageHostAPIKeyConfigured bool      `json:"imageHostApiKeyConfigured" db:"-"`
	TOTPEnabledAlias          bool      `json:"totpEnabled,omitempty" db:"-"`
	IsAdminAlias              bool      `json:"isAdmin,omitempty" db:"-"`
	// TokenValidAfter is the durable session-revocation boundary. It is never
	// exposed to clients; middleware compares it with the JWT issuance time.
	TokenValidAfter time.Time `json:"-" db:"token_valid_after"`
	CreatedAt       time.Time `json:"created_at" db:"created_at"`
	UpdatedAt       time.Time `json:"updated_at" db:"updated_at"`
}

// Mailbox represents an email address
type Mailbox struct {
	ID              uuid.UUID  `json:"id" db:"id"`
	UserID          uuid.UUID  `json:"user_id" db:"user_id"`
	DomainID        *uuid.UUID `json:"domain_id,omitempty" db:"domain_id"`
	LocalPart       string     `json:"local_part" db:"local_part"`
	Address         string     `json:"address" db:"address"`
	DisplayName     string     `json:"display_name" db:"display_name"`
	IsCatchall      bool       `json:"is_catchall" db:"is_catchall"`
	IsArchived      bool       `json:"is_archived" db:"is_archived"`
	QuotaMB         int        `json:"quota_mb" db:"quota_mb"`
	ForwardTo       string     `json:"forward_to,omitempty" db:"forward_to"`
	ProtocolEnabled bool       `json:"protocolEnabled" db:"protocol_enabled"`
	ReceiveEnabled  bool       `json:"receiveEnabled" db:"receive_enabled"`
	SortOrder       int        `json:"sort_order" db:"sort_order"`
	CreatedAt       time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at" db:"updated_at"`
	// Computed
	MailCount   int64 `json:"mail_count,omitempty"`
	UsedBytes   int64 `json:"used_bytes,omitempty"`
	UnreadCount int64 `json:"unread_count,omitempty"`
}

// Domain represents a mail domain
type Domain struct {
	ID                uuid.UUID `json:"id" db:"id"`
	Domain            string    `json:"domain" db:"domain"`
	MXHost            string    `json:"mx_host" db:"mx_host"`
	IsActive          bool      `json:"is_active" db:"is_active"`
	IsCatchall        bool      `json:"is_catchall" db:"is_catchall"`
	SendDisabled      bool      `json:"send_disabled" db:"send_disabled"`
	AllowRegistration bool      `json:"allow_registration" db:"allow_registration"`
	MinLevel          int       `json:"min_level" db:"min_level"`
	// EnergyFree exempts mailboxes on this domain from send energy charging.
	EnergyFree bool      `json:"energy_free" db:"energy_free"`
	CreatedAt  time.Time `json:"created_at" db:"created_at"`
	// IsDefault is computed from the default_domain setting, not stored on the row itself.
	IsDefault bool `json:"is_default,omitempty" db:"-"`
}

// Organization is an enterprise tenant that owns domains and member mailboxes.
type Organization struct {
	ID          uuid.UUID `json:"id" db:"id"`
	Name        string    `json:"name" db:"name"`
	OwnerUserID uuid.UUID `json:"owner_user_id" db:"owner_user_id"`
	Status      string    `json:"status" db:"status"` // active|grace|suspended|expired
	// Branding shown when the webmail is reached through one of the org's own domains.
	BrandName         string     `json:"brand_name" db:"brand_name"`
	BrandPrimaryColor string     `json:"brand_primary_color" db:"brand_primary_color"`
	LogoKey           string     `json:"-" db:"logo_key"`
	LogoContentType   string     `json:"-" db:"logo_content_type"`
	LogoUpdatedAt     *time.Time `json:"logo_updated_at,omitempty" db:"logo_updated_at"`
	CreatedAt         time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at" db:"updated_at"`
	// Computed
	Role         string `json:"role,omitempty"` // caller's role in this org
	MemberCount  int    `json:"member_count,omitempty"`
	DomainCount  int    `json:"domain_count,omitempty"`
	MailboxCount int    `json:"mailbox_count,omitempty"`
}

// OrgMember links a NodeLoc user to an organization with a role.
type OrgMember struct {
	ID              uuid.UUID  `json:"id" db:"id"`
	OrgID           uuid.UUID  `json:"org_id" db:"org_id"`
	UserID          *uuid.UUID `json:"user_id,omitempty" db:"user_id"`
	NodelocUsername string     `json:"nodeloc_username" db:"nodeloc_username"`
	Role            string     `json:"role" db:"role"`     // owner|admin|member
	Status          string     `json:"status" db:"status"` // invited|active|disabled
	InvitedAt       time.Time  `json:"invited_at" db:"invited_at"`
	ActivatedAt     *time.Time `json:"activated_at,omitempty" db:"activated_at"`
}

// Plan is an admin-managed package. Scope "personal" plans (the Pro tier) are
// bought by a single user; scope "business" plans are bought by an organization.
// Both prices are configured in the admin console: NodeLoc energy points and
// CNY (stored in cents). A zero price means that currency is not for sale.
type Plan struct {
	ID            uuid.UUID `json:"id" db:"id"`
	Name          string    `json:"name" db:"name"`
	Scope         string    `json:"scope" db:"scope"` // personal|business
	Description   string    `json:"description" db:"description"`
	PricePoints   int       `json:"price_points" db:"price_points"`
	PriceCNYCents int       `json:"price_cny_cents" db:"price_cny_cents"`
	PeriodDays    int       `json:"period_days" db:"period_days"`
	MaxDomains    int       `json:"max_domains" db:"max_domains"`
	MaxMailboxes  int       `json:"max_mailboxes" db:"max_mailboxes"`
	StorageMB     int       `json:"storage_mb" db:"storage_mb"`
	SendPerDay    int       `json:"send_per_day" db:"send_per_day"` // business: 0=unlimited; personal: 0 adds no quota
	IsActive      bool      `json:"is_active" db:"is_active"`
	SortOrder     int       `json:"sort_order" db:"sort_order"`
	CreatedAt     time.Time `json:"created_at" db:"created_at"`
}

// Subscription is an active plan with an expiry, owned by either an
// organization (business plans) or a user (personal Pro plans).
type Subscription struct {
	ID        uuid.UUID  `json:"id" db:"id"`
	OrgID     *uuid.UUID `json:"org_id,omitempty" db:"org_id"`
	UserID    *uuid.UUID `json:"user_id,omitempty" db:"user_id"`
	PlanID    uuid.UUID  `json:"plan_id" db:"plan_id"`
	Status    string     `json:"status" db:"status"` // active|grace|expired|cancelled
	StartedAt time.Time  `json:"started_at" db:"started_at"`
	ExpiresAt time.Time  `json:"expires_at" db:"expires_at"`
	AutoRenew bool       `json:"auto_renew" db:"auto_renew"`
	// Set when the buyer turns renewal off; the plan still runs until ExpiresAt.
	CancelledAt *time.Time `json:"cancelled_at,omitempty" db:"cancelled_at"`
	CreatedAt   time.Time  `json:"created_at" db:"created_at"`
	// Computed (joined plan)
	Plan *Plan `json:"plan,omitempty"`
}

// Order is a payment record for purchasing a plan, in energy points or CNY.
type Order struct {
	ID            uuid.UUID  `json:"id" db:"id"`
	OrgID         *uuid.UUID `json:"org_id,omitempty" db:"org_id"`
	UserID        *uuid.UUID `json:"user_id,omitempty" db:"user_id"`
	PlanID        uuid.UUID  `json:"plan_id" db:"plan_id"`
	OrderID       string     `json:"order_id" db:"order_id"`
	Currency      string     `json:"currency" db:"currency"` // points|cny
	Provider      string     `json:"provider" db:"provider"` // nodeloc|epay|bepusdt
	AmountPoints  int        `json:"amount_points" db:"amount_points"`
	AmountCents   int        `json:"amount_cents" db:"amount_cents"`
	TransactionID string     `json:"transaction_id,omitempty" db:"transaction_id"`
	Status        string     `json:"status" db:"status"` // pending|completed|failed|expired
	CreatedAt     time.Time  `json:"created_at" db:"created_at"`
	PaidAt        *time.Time `json:"paid_at,omitempty" db:"paid_at"`
}

// Voucher is an admin-generated redemption code good for a Pro subscription
// period, capped by a use count and an optional expiry date.
type Voucher struct {
	ID         uuid.UUID  `json:"id" db:"id"`
	Code       string     `json:"code" db:"code"`
	PlanID     uuid.UUID  `json:"plan_id" db:"plan_id"`
	PeriodDays int        `json:"period_days" db:"period_days"`
	MaxUses    int        `json:"max_uses" db:"max_uses"`
	UsedCount  int        `json:"used_count" db:"used_count"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty" db:"expires_at"`
	IsActive   bool       `json:"is_active" db:"is_active"`
	Note       string     `json:"note" db:"note"`
	CreatedBy  *uuid.UUID `json:"created_by,omitempty" db:"created_by"`
	CreatedAt  time.Time  `json:"created_at" db:"created_at"`
}

// VoucherRedemption records a user's use of a voucher code.
type VoucherRedemption struct {
	ID         uuid.UUID `json:"id" db:"id"`
	VoucherID  uuid.UUID `json:"voucher_id" db:"voucher_id"`
	UserID     uuid.UUID `json:"user_id" db:"user_id"`
	Code       string    `json:"code" db:"code"`
	PlanID     uuid.UUID `json:"plan_id" db:"plan_id"`
	PeriodDays int       `json:"period_days" db:"period_days"`
	RedeemedAt time.Time `json:"redeemed_at" db:"redeemed_at"`
}

// Mail represents an email message
type Mail struct {
	ID            uuid.UUID  `json:"id" db:"id"`
	MailboxID     uuid.UUID  `json:"mailbox_id" db:"mailbox_id"`
	FolderID      *uuid.UUID `json:"folder_id,omitempty" db:"folder_id"`
	UID           int64      `json:"uid" db:"uid"`
	MessageID     string     `json:"message_id" db:"message_id"`
	FromAddr      string     `json:"from_addr" db:"from_addr"`
	FromName      string     `json:"from_name" db:"from_name"`
	ToAddrs       []string   `json:"to_addrs" db:"to_addrs"`
	CcAddrs       []string   `json:"cc_addrs" db:"cc_addrs"`
	BccAddrs      []string   `json:"bcc_addrs" db:"bcc_addrs"`
	Subject       string     `json:"subject" db:"subject"`
	BodyText      string     `json:"body_text,omitempty" db:"body_text"`
	BodyHTML      string     `json:"body_html,omitempty" db:"body_html"`
	SizeBytes     int64      `json:"size_bytes" db:"size_bytes"`
	HasAttachment bool       `json:"has_attachment" db:"has_attachment"`
	IsRead        bool       `json:"is_read" db:"is_read"`
	IsStarred     bool       `json:"is_starred" db:"is_starred"`
	IsDeleted     bool       `json:"is_deleted" db:"is_deleted"`
	IsDraft       bool       `json:"is_draft" db:"is_draft"`
	IsSent        bool       `json:"is_sent" db:"is_sent"`
	IsJunk        bool       `json:"is_junk" db:"is_junk"`
	IsArchived    bool       `json:"is_archived" db:"is_archived"`
	SnoozedUntil  *time.Time `json:"snoozed_until,omitempty" db:"snoozed_until"`
	CleanupAt     *time.Time `json:"cleanup_at,omitempty" db:"cleanup_at"`
	KeepForever   bool       `json:"keep_forever" db:"keep_forever"`
	ThreadID      *uuid.UUID `json:"thread_id,omitempty" db:"thread_id"`
	ReceivedAt    time.Time  `json:"received_at" db:"received_at"`
	// Email authentication results (parsed from Authentication-Results header)
	SPFPass     *bool        `json:"spf_pass" db:"spf_pass"`
	DKIMPass    *bool        `json:"dkim_pass" db:"dkim_pass"`
	DMARCPass   *bool        `json:"dmarc_pass" db:"dmarc_pass"`
	AuthResults string       `json:"auth_results,omitempty" db:"auth_results"`
	SpamScore   float64      `json:"spam_score" db:"spam_score"`
	SpamAction  string       `json:"spam_action,omitempty" db:"spam_action"`
	SpamSymbols string       `json:"spam_symbols,omitempty" db:"spam_symbols"`
	SpamReport  string       `json:"spam_report,omitempty" db:"spam_report"`
	Attachments []Attachment `json:"attachments,omitempty"`
	Labels      []Label      `json:"labels,omitempty"`

	// ThreadCount is the number of messages in this conversation within the
	// current list scope. >1 means the row represents a collapsed thread.
	ThreadCount int `json:"thread_count,omitempty" db:"-"`
}

// Attachment represents an email attachment
type Attachment struct {
	ID          uuid.UUID `json:"id" db:"id"`
	MailID      uuid.UUID `json:"mail_id" db:"mail_id"`
	Filename    string    `json:"filename" db:"filename"`
	ContentType string    `json:"content_type" db:"content_type"`
	SizeBytes   int64     `json:"size_bytes" db:"size_bytes"`
	StoragePath string    `json:"-" db:"storage_path"`
	IsInline    bool      `json:"is_inline" db:"is_inline"`
	// ContentID lets the client resolve <img src="cid:..."> in the HTML body
	// to this attachment.
	ContentID string `json:"content_id" db:"content_id"`
}

// Label represents a user-defined tag
type Label struct {
	ID        uuid.UUID  `json:"id" db:"id"`
	UserID    uuid.UUID  `json:"user_id" db:"user_id"`
	MailboxID *uuid.UUID `json:"mailbox_id,omitempty" db:"mailbox_id"`
	Name      string     `json:"name" db:"name"`
	Color     string     `json:"color" db:"color"`
	CreatedAt time.Time  `json:"created_at" db:"created_at"`
}

// Rule represents a mail filtering rule
type Rule struct {
	ID          uuid.UUID      `json:"id" db:"id"`
	UserID      uuid.UUID      `json:"user_id" db:"user_id"`
	MailboxID   *uuid.UUID     `json:"mailbox_id,omitempty" db:"mailbox_id"`
	Name        string         `json:"name" db:"name"`
	Description string         `json:"description" db:"description"`
	Priority    int            `json:"priority" db:"priority"`
	Conditions  RuleConditions `json:"conditions" db:"conditions"`
	Actions     RuleActions    `json:"actions" db:"actions"`
	IsEnabled   bool           `json:"isActive" db:"is_enabled"`
	RunCount    int64          `json:"run_count" db:"run_count"`
	LastRunAt   *time.Time     `json:"last_run_at,omitempty" db:"last_run_at"`
	CreatedAt   time.Time      `json:"created_at" db:"created_at"`
}

type RuleConditions struct {
	Logic      string          `json:"matchType"` // "all" or "any"
	Conditions []RuleCondition `json:"rules"`
}

type RuleCondition struct {
	Field string      `json:"field"`    // from, to, subject, body, has_attachment, size_bytes, cc, reply_to
	Op    string      `json:"operator"` // contains, not_contains, equals, starts_with, ends_with, gt, lt, eq
	Value interface{} `json:"value"`
}

type RuleActions struct {
	Actions []RuleAction `json:"actions"`
}

type RuleAction struct {
	Type  string `json:"type"` // mark_read, add_label, move_to, delete, notify, add_star
	Value string `json:"value,omitempty"`
}

// Contact represents an address book entry
type Contact struct {
	ID        uuid.UUID  `json:"id" db:"id"`
	UserID    uuid.UUID  `json:"user_id" db:"user_id"`
	MailboxID *uuid.UUID `json:"mailbox_id,omitempty" db:"mailbox_id"`
	Name      string     `json:"name" db:"name"`
	Email     string     `json:"email" db:"email"`
	Type      string     `json:"type" db:"type"` // manual, auto, linked
	IsBlocked bool       `json:"is_blocked" db:"is_blocked"`
	CreatedAt time.Time  `json:"created_at" db:"created_at"`
}

// AppPassword for third-party clients
type AppPassword struct {
	ID         uuid.UUID  `json:"id" db:"id"`
	MailboxID  uuid.UUID  `json:"mailbox_id" db:"mailbox_id"`
	Name       string     `json:"name" db:"name"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty" db:"last_used_at"`
	CreatedAt  time.Time  `json:"created_at" db:"created_at"`
}

// APIKey for developer access
type APIKey struct {
	ID         uuid.UUID  `json:"id" db:"id"`
	UserID     uuid.UUID  `json:"user_id" db:"user_id"`
	Name       string     `json:"name" db:"name"`
	KeyPrefix  string     `json:"key_prefix" db:"key_prefix"`
	Scopes     []string   `json:"scopes" db:"-"`
	IsActive   bool       `json:"is_active" db:"is_active"`
	LastUsedIP string     `json:"last_used_ip,omitempty" db:"last_used_ip"`
	Requests   int64      `json:"total_requests" db:"total_requests"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty" db:"last_used_at"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty" db:"expires_at"`
	CreatedAt  time.Time  `json:"created_at" db:"created_at"`
}

// MailboxShare
type MailboxShare struct {
	ID               uuid.UUID `json:"id" db:"id"`
	MailboxID        uuid.UUID `json:"mailbox_id" db:"mailbox_id"`
	SharedWithUserID uuid.UUID `json:"shared_with_user_id" db:"shared_with_user_id"`
	Permission       string    `json:"permission" db:"permission"`
	LabelFilter      string    `json:"label_filter,omitempty" db:"label_filter"`
	CreatedAt        time.Time `json:"created_at" db:"created_at"`
	// Joined
	SharedWithUsername string `json:"shared_with_username,omitempty"`
}

// Transfer
type MailboxTransfer struct {
	ID          uuid.UUID  `json:"id" db:"id"`
	MailboxID   uuid.UUID  `json:"mailbox_id" db:"mailbox_id"`
	FromUserID  uuid.UUID  `json:"from_user_id" db:"from_user_id"`
	ToUserID    uuid.UUID  `json:"to_user_id" db:"to_user_id"`
	Status      string     `json:"status" db:"status"`
	Note        string     `json:"note" db:"note"`
	KeepMails   bool       `json:"keep_mails" db:"keep_mails"`
	CreatedAt   time.Time  `json:"created_at" db:"created_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty" db:"completed_at"`
}

// Ticket for feedback
type Ticket struct {
	ID         uuid.UUID `json:"id" db:"id"`
	UserID     uuid.UUID `json:"user_id" db:"user_id"`
	Type       string    `json:"type" db:"type"`
	Title      string    `json:"title" db:"title"`
	Content    string    `json:"content" db:"content"`
	Status     string    `json:"status" db:"status"`
	AdminReply string    `json:"admin_reply,omitempty" db:"admin_reply"`
	CreatedAt  time.Time `json:"created_at" db:"created_at"`
	UpdatedAt  time.Time `json:"updated_at" db:"updated_at"`
}

// BlockedMail
type BlockedMail struct {
	ID         uuid.UUID `json:"id" db:"id"`
	MailboxID  uuid.UUID `json:"mailbox_id" db:"mailbox_id"`
	FromAddr   string    `json:"from_addr" db:"from_addr"`
	Subject    string    `json:"subject" db:"subject"`
	Reason     string    `json:"reason" db:"reason"`
	RiskLevel  string    `json:"risk_level" db:"risk_level"`
	ReceivedAt time.Time `json:"received_at" db:"received_at"`
}

// NotificationSettings
type NotificationSettings struct {
	UserID              uuid.UUID `json:"user_id" db:"user_id"`
	TelegramChatID      string    `json:"telegram_chat_id" db:"telegram_chat_id"`
	TelegramEnabled     bool      `json:"telegram_enabled" db:"telegram_enabled"`
	WebpushEnabled      bool      `json:"webpush_enabled" db:"webpush_enabled"`
	AggregationEnabled  bool      `json:"aggregation_enabled" db:"aggregation_enabled"`
	AggregationMinutes  int       `json:"aggregation_minutes" db:"aggregation_minutes"`
	AIAnalysisEnabled   bool      `json:"ai_analysis_enabled" db:"ai_analysis_enabled"`
	DNDEnabled          bool      `json:"dnd_enabled" db:"dnd_enabled"`
	RemoteContentPolicy int       `json:"remoteContentPolicy" db:"remote_content_policy"`
	SendPreview         bool      `json:"sendPreview" db:"send_preview"`
	DigestMode          string    `json:"digestMode" db:"digest_mode"`
	AISecurityEnabled   bool      `json:"aiSecurityEnabled" db:"-"`
	DndEnabledAlias     bool      `json:"dndEnabled" db:"-"`
}

// Signature
type Signature struct {
	ID        uuid.UUID  `json:"id" db:"id"`
	UserID    uuid.UUID  `json:"user_id" db:"user_id"`
	MailboxID *uuid.UUID `json:"mailbox_id,omitempty" db:"mailbox_id"`
	Name      string     `json:"name" db:"name"`
	Content   string     `json:"content" db:"content"`
	IsHTML    bool       `json:"is_html" db:"is_html"`
	IsDefault bool       `json:"is_default" db:"is_default"`
	CreatedAt time.Time  `json:"created_at" db:"created_at"`
}

// OAuthProvider config
type OAuthProvider struct {
	ID           uuid.UUID `json:"id" db:"id"`
	Name         string    `json:"name" db:"name"`
	DisplayName  string    `json:"display_name" db:"display_name"`
	ClientID     string    `json:"client_id" db:"client_id"`
	ClientSecret string    `json:"-" db:"client_secret"`
	AuthURL      string    `json:"auth_url" db:"auth_url"`
	TokenURL     string    `json:"token_url" db:"token_url"`
	UserinfoURL  string    `json:"userinfo_url" db:"userinfo_url"`
	Scopes       string    `json:"scopes" db:"scopes"`
	IsEnabled    bool      `json:"is_enabled" db:"is_enabled"`
}

type OAuthAccountBinding struct {
	ID                  uuid.UUID  `json:"id" db:"id"`
	UserID              uuid.UUID  `json:"user_id" db:"user_id"`
	Provider            string     `json:"provider" db:"provider"`
	ExternalID          string     `json:"external_id" db:"external_id"`
	ExternalAccountName string     `json:"external_account_name" db:"external_account_name"`
	ExternalDisplayName string     `json:"external_display_name" db:"external_display_name"`
	ExternalLevelCode   string     `json:"external_level_code" db:"external_level_code"`
	PreviousLevel       *int       `json:"previous_level,omitempty" db:"previous_level"`
	AccessToken         string     `json:"-" db:"access_token"`
	RefreshToken        string     `json:"-" db:"refresh_token"`
	TokenExpiresAt      *time.Time `json:"-" db:"token_expires_at"`
	LastSyncedAt        *time.Time `json:"last_synced_at,omitempty" db:"last_synced_at"`
	SyncError           string     `json:"-" db:"sync_error"`
	SyncDisabledUntil   *time.Time `json:"-" db:"sync_disabled_until"`
	SyncDisabledReason  string     `json:"-" db:"sync_disabled_reason"`
	Status              string     `json:"status" db:"-"`
	NeedsReauth         bool       `json:"needs_reauth" db:"-"`
	CreatedAt           time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at" db:"updated_at"`
}

// Quota represents user quota status
type Quota struct {
	StorageMB                int   `json:"storage_mb"`
	UsedBytes                int64 `json:"used_bytes"`
	MailboxLimit             int   `json:"mailbox_limit"`
	MailboxCount             int   `json:"mailbox_count"`
	MailboxWeekCreated       int   `json:"mailbox_week_created"`
	MailboxWeekLimit         int   `json:"mailbox_week_limit"`
	SendPerDay               int   `json:"send_per_day"`
	SentToday                int   `json:"sent_today"`
	AppPasswords             int   `json:"app_passwords"`
	ImapRateLimit            int   `json:"imap_rate_limit"`
	Pop3RateLimit            int   `json:"pop3_rate_limit"`
	MailboxCooldownThreshold int   `json:"mailbox_cooldown_threshold"`
}

// Stats
type Stats struct {
	TotalReceived int64         `json:"total_received"`
	TotalSent     int64         `json:"total_sent"`
	TotalUnread   int64         `json:"total_unread"`
	UsedBytes     int64         `json:"used_bytes"`
	QuotaBytes    int64         `json:"quota_bytes"`
	TodayReceived int64         `json:"today_received"`
	TodaySent     int64         `json:"today_sent"`
	FolderStats   []FolderStat  `json:"folder_stats"`
	DailyTrend    []DailyStat   `json:"daily_trend"`
	TopContacts   []ContactStat `json:"top_contacts"`
}

type FolderStat struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

type DailyStat struct {
	Date     string `json:"date"`
	Received int64  `json:"received"`
	Sent     int64  `json:"sent"`
}

type ContactStat struct {
	Email string `json:"email"`
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

// SendMail request
type SendMailRequest struct {
	MailboxID   string   `json:"mailbox_id"`
	To          []string `json:"to"`
	Cc          []string `json:"cc,omitempty"`
	Bcc         []string `json:"bcc,omitempty"`
	Subject     string   `json:"subject"`
	BodyText    string   `json:"body_text,omitempty"`
	BodyHTML    string   `json:"body_html,omitempty"`
	ReplyTo     string   `json:"reply_to,omitempty"`
	SignatureID string   `json:"signature_id,omitempty"`
	InReplyTo   string   `json:"in_reply_to,omitempty"`
	IsDraft     bool     `json:"is_draft"`
}
