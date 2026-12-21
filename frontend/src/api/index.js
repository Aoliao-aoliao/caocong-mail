import axios from "axios";
import { appPath } from "@/utils/appUrl";

const api = axios.create({
  baseURL: "/api/v1",
  withCredentials: true,
  timeout: 60000,
});

let refreshPromise = null;

function clearSessionAndRedirect() {
  localStorage.removeItem("access_token");
  localStorage.removeItem("user");
	const loginPath = appPath("/login");
  if (window.location.pathname !== loginPath) {
	window.location.href = loginPath;
  }
}

// Response interceptor - handle 401 & Vite HTML fallback
api.interceptors.response.use(
  (res) => {
    if (typeof res.data === "string" && res.data.trim().startsWith("<")) {
      return Promise.reject({
        config: res.config,
        message: "Vite SPA fallback",
      });
    }
    return res;
  },
  async (err) => {
    const originalRequest = err.config || {};
    const url = originalRequest.url || "";
    if (
      err.response?.status === 401 &&
      !originalRequest._retry &&
      !url.includes("/auth/login") &&
      !url.includes("/auth/register") &&
      !url.includes("/auth/refresh") &&
      !url.includes("/auth/oauth/")
    ) {
      originalRequest._retry = true;
      try {
        if (!refreshPromise) {
          refreshPromise = api.post("/auth/refresh").finally(() => {
            refreshPromise = null;
          });
        }
        await refreshPromise;
        return api(originalRequest);
      } catch {
        clearSessionAndRedirect();
      }
    } else if (
      err.response?.status === 401 &&
      (url.includes("/auth/refresh") || url.includes("/auth/me"))
    ) {
      clearSessionAndRedirect();
    }
    return Promise.reject(err);
  },
);

const pick = (...values) =>
  values.find((value) => value !== undefined && value !== null);

// ── Auth ──────────────────────────────────────────────────────────────
export const authAPI = {
  login: (username, password, totpCode, turnstileToken) =>
    api.post("/auth/login", {
      username,
      password,
      totp_code: totpCode || "",
      turnstile_token: turnstileToken || "",
    }),
  register: (username, password, email, turnstileToken) =>
    api.post("/auth/register", {
      username,
      password,
      email,
      turnstile_token: turnstileToken || "",
    }),
  verifyRegistration: (email, code) =>
    api.post("/auth/register/verify", { email, code }),
  resendRegistrationCode: (email, turnstileToken) =>
    api.post("/auth/register/resend", {
      email,
      turnstile_token: turnstileToken || "",
    }),
  forgotPassword: (username, email, turnstileToken) =>
    api.post("/auth/password/forgot", {
      username,
      email,
      turnstile_token: turnstileToken || "",
    }),
  resetPassword: (email, code, password) =>
    api.post("/auth/password/reset", { email, code, password }),
  bindEmail: (email, verification = {}) =>
    api.post("/auth/email/bind", {
      email,
      current_password: verification.currentPassword || "",
      totp_code: verification.totpCode || "",
    }),
  verifyEmailBind: (email, code, verification = {}) =>
    api.post("/auth/email/bind/verify", {
      email,
      code,
      current_password: verification.currentPassword || "",
      totp_code: verification.totpCode || "",
    }),
  logout: () => api.post("/auth/logout"),
  refresh: () => api.post("/auth/refresh"),
  me: () => api.get("/auth/me"),
  oauthChallenge: (provider, state, turnstileToken) =>
    api.post(`/auth/oauth/${provider}/challenge`, {
      state,
      turnstile_token: turnstileToken || "",
    }),
  oauthURL: (provider, redirectURI, state, turnstileProof) =>
    api.post(`/auth/oauth/${provider}/url`, {
      redirect_uri: redirectURI,
      state,
      turnstile_proof: turnstileProof || "",
    }),
  oauthExchange: (provider, code, redirectURI, state) =>
    api.post(`/auth/oauth/${provider}/exchange`, {
      code,
      redirect_uri: redirectURI,
      state,
    }),
  oauthVerifyTOTP: (code) => api.post("/auth/oauth/totp/verify", { code }),
  oauthBindChallenge: (provider, state, turnstileToken) =>
    api.post(`/auth/oauth/${provider}/bind/challenge`, {
      state,
      turnstile_token: turnstileToken || "",
    }),
  oauthBindURL: (provider, redirectURI, state, verification = {}, turnstileProof = "") =>
    api.post(`/auth/oauth/${provider}/bind/url`, {
      redirect_uri: redirectURI,
      state,
      current_password: verification.currentPassword || "",
      totp_code: verification.totpCode || "",
      turnstile_proof: turnstileProof || "",
    }),
  oauthBindExchange: (provider, code, redirectURI, state) =>
    api.post(`/auth/oauth/${provider}/bind/exchange`, {
      code,
      redirect_uri: redirectURI,
      state,
    }),
  oauthBindings: () => api.get("/auth/oauth-bindings"),
  oauthUnbind: (provider) => api.delete(`/auth/oauth-bindings/${provider}`),
  listProviders: () => api.get("/oauth-providers"),
  enableTOTP: () => api.post("/auth/totp/enable"),
  verifyTOTP: (code) => api.post("/auth/totp/verify", { code }),
  disableTOTP: (code) => api.delete("/auth/totp", { data: { code } }),
  changePassword: (oldPassword, newPassword) =>
    api.post("/auth/password/refresh", { old_password: oldPassword, new_password: newPassword }),
};

// ── Mailboxes ─────────────────────────────────────────────────────────
export const mailboxAPI = {
  list: () => api.get("/mailboxes"),
  check: (address) => api.get("/mailboxes/check", { params: { address } }),
  create: (data) => api.post("/mailboxes", data),
  get: (id) => api.get(`/mailboxes/${id}`),
  update: (id, data) => api.put(`/mailboxes/${id}`, data),
  reorder: (ids) => api.put("/mailboxes/reorder", { ids }),
  delete: (id) => api.delete(`/mailboxes/${id}`),
  archive: (id) => api.post(`/mailboxes/${id}/archive`),
  getStorage: (id) => api.get(`/mailboxes/${id}/storage`),
  // App passwords
  listAppPasswords: (id) => api.get(`/mailboxes/${id}/app-passwords`),
  createAppPassword: (id, name) =>
    api.post(`/mailboxes/${id}/app-passwords`, { name }),
  deleteAppPassword: (id, pwid) =>
    api.delete(`/mailboxes/${id}/app-passwords/${pwid}`),
  // Auto reply
  getAutoReply: (id) => api.get(`/mailboxes/${id}/auto-reply`),
  updateAutoReply: (id, data) => api.put(`/mailboxes/${id}/auto-reply`, data),
  deleteAutoReply: (id) => api.delete(`/mailboxes/${id}/auto-reply`),
  // Sharing
  listShares: (id) => api.get(`/mailboxes/${id}/shares`),
  addShare: (id, data) => api.post(`/mailboxes/${id}/shares`, data),
  updateShare: (id, shareId, data) =>
    api.put(`/mailboxes/${id}/shares/${shareId}`, data),
  removeShare: (id, shareId) =>
    api.delete(`/mailboxes/${id}/shares/${shareId}`),
};

// ── Mails ──────────────────────────────────────────────────────────────
const mapSingleMail = (m) => {
  if (!m) return m;
  return {
    ...m,
    mailboxId: pick(m.mailbox_id, m.mailboxId),
    toAddress:
      Array.isArray(m.to_addrs) && m.to_addrs.length > 0
        ? m.to_addrs[0]
        : m.toAddress,
    fromAddress: pick(m.from_addr, m.fromAddress),
    fromName: pick(m.from_name, m.fromName, ""),
    bodyHtml: pick(m.body_html, m.bodyHtml),
    bodyText: pick(m.body_text, m.bodyText),
    toAddrs: pick(m.to_addrs, m.toAddrs, []),
    ccAddrs: pick(m.cc_addrs, m.ccAddrs, []),
    bccAddrs: pick(m.bcc_addrs, m.bccAddrs, []),
    hasAttachments: pick(m.has_attachment, m.hasAttachments, false),
    attachments: (m.attachments || []).map((a) => ({
      ...a,
      size: a.size_bytes !== undefined ? a.size_bytes : a.size,
      contentType: pick(a.content_type, a.contentType, ""),
      contentId: pick(a.content_id, a.contentId, ""),
      isInline: pick(a.is_inline, a.isInline, false),
    })),
    isRead: pick(m.is_read, m.isRead, false),
    isStarred: pick(m.is_starred, m.isStarred, false),
    isFlagged: pick(m.is_starred, m.isStarred, m.isFlagged, false),
    isDeleted: pick(m.is_deleted, m.isDeleted, false),
    isDraft: pick(m.is_draft, m.isDraft, false),
    isSent: pick(m.is_sent, m.isSent, false),
    isJunk: pick(m.is_junk, m.isJunk, false),
    isArchived: pick(m.is_archived, m.isArchived, false),
    receivedAt: pick(m.received_at, m.receivedAt),
    sentAt: pick(m.sent_at, m.sentAt),
    createdAt: pick(m.created_at, m.createdAt),
    authScore: pick(m.auth_score, m.authScore),
    ruleScore: pick(m.rule_score, m.ruleScore),
    spamScore: pick(m.spam_score, m.spamScore),
    spamAction: pick(m.spam_action, m.spamAction, ""),
    spamReport: pick(m.spam_report, m.spamReport, ""),
    spamSymbols: pick(m.spam_symbols, m.spamSymbols, {}),
    tags: pick(m.tags, m.labels, []),
    spfPass: pick(m.spf_pass, m.spfPass),
    dkimPass: pick(m.dkim_pass, m.dkimPass),
    dmarcPass: pick(m.dmarc_pass, m.dmarcPass),
    authResults: pick(m.auth_results, m.authResults, ""),
    threadCount: pick(m.thread_count, m.threadCount, 1),
    threadId: pick(m.thread_id, m.threadId),
  };
};

export const mailAPI = {
  list: (mbId, params) => {
    if (!mbId || mbId === "all") {
      const p = api.get("/mails", { params });
      return p.then((res) => {
        if (res.data && Array.isArray(res.data)) {
          res.data = res.data.map(mapSingleMail);
        } else if (res.data?.mails && Array.isArray(res.data.mails)) {
          res.data.mails = res.data.mails.map(mapSingleMail);
        }
        return res;
      });
    }
    const p = api.get(`/mailboxes/${mbId}/mails`, { params });
    return p.then((res) => {
      if (res.data && Array.isArray(res.data)) {
        res.data = res.data.map(mapSingleMail);
      } else if (res.data?.mails && Array.isArray(res.data.mails)) {
        res.data.mails = res.data.mails.map(mapSingleMail);
      }
      return res;
    });
  },
  get: (id) =>
    api.get(`/mails/${id}`).then((res) => {
      if (res.data) res.data = mapSingleMail(res.data);
      return res;
    }),
  getThread: (id) => api.get(`/mails/${id}/thread`),
  send: (data) => api.post("/mails/send", data),
  saveDraft: (data) => api.post("/mails/draft", data),
  update: (id, data) => api.patch(`/mails/${id}`, data),
  delete: (id) => api.delete(`/mails/${id}`),
  hardDelete: (id) => api.delete(`/mails/${id}/hard`),
  batchHardDelete: (ids) => api.delete('/mails/batch/hard', { data: { ids } }),
  purgeMailbox: (mailboxId) => api.post(`/cleanup/purge/${mailboxId}`),
  search: (q) => api.get("/mails/search", { params: { q } }),
  // Attachments
  uploadImage: (formData) =>
    api.post("/attachments/upload-image", formData, {
      timeout: 120000,
    }),
  downloadAttachment: (mailId, attId) =>
    api.get(`/mails/${mailId}/attachments/${attId}/download`, {
      responseType: "blob",
    }),
  // Batch operations
  batchUpdate: (ids, data) => api.patch("/mails/batch", { ids, ...data }),
  batchDelete: (ids) => api.delete("/mails/batch", { data: { ids } }),
  batchDeleteSent: (ids) => api.post("/sent/batch/delete", { ids }),
  batchMarkRead: (ids, isRead) =>
    api.patch("/mails/batch/read", { ids, isRead }),
  batchArchive: (ids) => api.patch("/mails/batch/archive", { ids }),
  // Labels (backend uses /labels/:labelId, not /tags)
  addTag: (mailId, tagId) => api.post(`/mails/${mailId}/labels/${tagId}`),
  removeTag: (mailId, tagId) => api.delete(`/mails/${mailId}/labels/${tagId}`),
  // Export / Import
	export: (mailboxId) =>
	api.get(`/mailboxes/${mailboxId}/export`, {
      responseType: "blob",
    }),
  import: (mailboxId, file) => {
    const form = new FormData();
    form.append("file", file);
    return api.post(`/mailboxes/${mailboxId}/import`, form);
  },
  // Raw EML
  getRaw: (id) => api.get(`/mails/${id}/raw`),
  // Blocked (quarantine)
  listBlocked: () => api.get("/blocked-mails"),
  releaseBlocked: (id) => api.post(`/blocked-mails/${id}/release`),
  deleteBlocked: (id) => api.delete(`/blocked-mails/${id}`),
};

// ── Quarantine ────────────────────────────────────────────────────────
export const quarantineAPI = {
  list: (params) => api.get("/blocked-mails", { params }),
  get: (id) => api.get(`/blocked-mails/${id}`),
  release: (id) => api.post(`/blocked-mails/${id}/release`),
  delete: (id) => api.delete(`/blocked-mails/${id}`),
};

// ── Labels ────────────────────────────────────────────────────────────
export const labelAPI = {
  list: () => api.get("/labels"),
  create: (data) => api.post("/labels", data),
  update: (id, data) => api.put(`/labels/${id}`, data),
  delete: (id) => api.delete(`/labels/${id}`),
  addToMail: (mailId, labelId) =>
    api.post(`/mails/${mailId}/labels/${labelId}`),
  removeFromMail: (mailId, labelId) =>
    api.delete(`/mails/${mailId}/labels/${labelId}`),
};

// ── Contacts ──────────────────────────────────────────────────────────
export const contactAPI = {
  list: (params) => api.get("/contacts", { params }),
  create: (data) => api.post("/contacts", data),
  update: (id, data) => api.put(`/contacts/${id}`, data),
  delete: (id) => api.delete(`/contacts/${id}`),
  getACL: () => api.get("/contacts/acl"),
  addACL: (type, pattern) => api.post("/contacts/acl", { type, pattern }),
  deleteACL: (id) => api.delete(`/contacts/acl/${id}`),
};

// ── Whitelist ─────────────────────────────────────────────────────────────
export const whitelistAPI = {
  list: () =>
    contactAPI.getACL().then((res) => ({
      ...res,
      data: (res.data || [])
        .filter((item) => item.type === "allow")
        .map((item) => ({ ...item, emailPattern: item.pattern })),
    })),
  add: (emailPattern) =>
    contactAPI.addACL("allow", emailPattern).then((res) => ({
      ...res,
      data: { ...(res.data || {}), emailPattern },
    })),
  delete: (id) => contactAPI.deleteACL(id),
};

// ── Rules ─────────────────────────────────────────────────────────────
export const ruleAPI = {
  list: () => api.get("/rules"),
  create: (data) => api.post("/rules", data),
  update: (id, data) => api.put(`/rules/${id}`, data),
  delete: (id) => api.delete(`/rules/${id}`),
  toggle: (id) => api.patch(`/rules/${id}/toggle`),
};

// ── Settings ──────────────────────────────────────────────────────────
export const settingsAPI = {
  get: () => api.get("/settings"),
  update: (data) => api.put("/settings", data),
  getNotifications: () => api.get("/settings/notifications"),
  updateNotifications: (data) => api.put("/settings/notifications", data),
  startTelegramBind: () => api.post("/settings/notifications/telegram/bind"),
  completeTelegramLoginBind: (data) =>
    api.post("/settings/notifications/telegram/login-bind", data),
  unbindTelegram: () => api.delete("/settings/notifications/telegram/bind"),
  testTelegram: () => api.post("/settings/notifications/telegram/test"),
  getSignatures: () => api.get("/settings/signatures"),
  createSignature: (data) => api.post("/settings/signatures", data),
  updateSignature: (id, data) => api.put(`/settings/signatures/${id}`, data),
  deleteSignature: (id) => api.delete(`/settings/signatures/${id}`),
  getQuota: () => api.get("/quota"),
  getAuditLogs: (params) => api.get("/audit", { params }),
  refreshPassword: (data = {}) => api.post("/auth/password/refresh", data),
};

// ── Stats ─────────────────────────────────────────────────────────────
export const statsAPI = {
  get: () => api.get("/stats"),
  getOverview: () => api.get("/stats/overview"),
  getTrend: (days) => api.get("/stats/trend", { params: { days } }),
  getTrends: (days) => api.get("/stats/trends", { params: { days } }),
  getTopContacts: (limit = 10) =>
    api.get("/stats/top-contacts", { params: { limit } }),
};

// ── Notifications ─────────────────────────────────────────────────────
// One merged feed of system announcements and personal events. Items carry a
// "kind" because the two live in different tables and are marked read
// differently.
export const notificationAPI = {
  list: (params) => api.get("/notifications", { params }),
  unreadCount: () => api.get("/notifications/unread-count"),
  markRead: (id, kind) =>
    api.post(`/notifications/${id}/read`, null, { params: { kind } }),
  markAllRead: () => api.post("/notifications/read-all"),
};

// ── Announcements (admin) ─────────────────────────────────────────────
export const announcementAPI = {
  list: () => api.get("/admin/announcements"),
  create: (data) => api.post("/admin/announcements", data),
  update: (id, data) => api.put(`/admin/announcements/${id}`, data),
  remove: (id) => api.delete(`/admin/announcements/${id}`),
};

// ── Transfers ─────────────────────────────────────────────────────────
export const transferAPI = {
  // Used by TransferView
  getPendingRequests: () => api.get("/transfers/pending"),
  getMyRequests: (params) => api.get("/transfers", { params }),
  createRequest: (data) => api.post("/transfers", data),
  acceptRequest: (id) => api.post(`/transfers/${id}/accept`),
  rejectRequest: (id, reason) =>
    api.post(`/transfers/${id}/reject`, { reason }),
  cancelRequest: (id, reason) =>
    api.post(`/transfers/${id}/cancel`, { reason }),
  // Aliases
  list: () => api.get("/transfers"),
  create: (data) => api.post("/transfers", data),
  accept: (id) => api.post(`/transfers/${id}/accept`),
  cancel: (id) => api.post(`/transfers/${id}/cancel`),
};

// ── Cleanup ───────────────────────────────────────────────────────────
export const cleanupAPI = {
  getStats: () => api.get("/cleanup/stats"),
  getPending: () => api.get("/cleanup/pending"),
  schedule: (mailIds, days) =>
    api.post("/cleanup/schedule", { mail_ids: mailIds, days }),
  cancel: (id) => api.post(`/cleanup/cancel/${id}`),
  keepForever: (id) => api.post(`/cleanup/keep-forever/${id}`),
};

// ── API Keys ──────────────────────────────────────────────────────────
export const apiKeyAPI = {
  list: () => api.get("/api-keys"),
  create: (data) => api.post("/api-keys", data),
  delete: (id) => api.delete(`/api-keys/${id}`),
};

// ── Tickets ───────────────────────────────────────────────────────────
const mapTicket = (ticket, { withMessages = false } = {}) => {
  if (!ticket) return ticket;
  const mapped = {
    ...ticket,
    createdAt: pick(ticket.created_at, ticket.createdAt),
    updatedAt: pick(ticket.updated_at, ticket.updatedAt),
    adminReply: pick(ticket.admin_reply, ticket.adminReply, ""),
    messageCount: pick(ticket.message_count, ticket.messageCount, 0),
  };
  if (!withMessages || Array.isArray(ticket.messages)) {
    if (Array.isArray(ticket.messages)) mapped.messages = ticket.messages;
    return mapped;
  }

  // The current ticket endpoint stores the initial text and subsequent user
  // replies in `content`, while the latest staff reply is `admin_reply`.
  // Adapt that wire format to the conversation shape used by the detail page.
  const userParts = String(ticket.content || "")
    .split(/\n\n--- 用户追加 ---\n/g)
    .map((content) => content.trim())
    .filter(Boolean);
  mapped.messages = userParts.map((content, index) => ({
    id: `user-${index}`,
    content,
    isAdmin: false,
    createdAt: index === 0 ? mapped.createdAt : mapped.updatedAt,
  }));
  if (mapped.adminReply) {
    mapped.messages.push({
      id: "admin-reply",
      content: mapped.adminReply,
      isAdmin: true,
      createdAt: mapped.updatedAt,
    });
  }
  mapped.messageCount = mapped.messages.length;
  return mapped;
};

export const ticketAPI = {
  list: (params) => api.get("/tickets", { params }).then((res) => {
    if (Array.isArray(res.data)) res.data = res.data.map((ticket) => mapTicket(ticket));
    else if (Array.isArray(res.data?.tickets)) res.data.tickets = res.data.tickets.map((ticket) => mapTicket(ticket));
    return res;
  }),
  create: (data) => api.post("/tickets", data).then((res) => {
    if (res.data) res.data = mapTicket(res.data, { withMessages: true });
    return res;
  }),
  get: (id) => api.get(`/tickets/${id}`).then((res) => {
    if (res.data) res.data = mapTicket(res.data, { withMessages: true });
    return res;
  }),
  reply: (id, data) => api.post(`/tickets/${id}/replies`, data),
  close: (id) => api.post(`/tickets/${id}/close`),
  reopen: (id) => api.post(`/tickets/${id}/reopen`),
};

// ── Folders ───────────────────────────────────────────────────────────
export const folderAPI = {
  list: (mailboxId) => api.get(`/mailboxes/${mailboxId}/folders`),
  create: (mailboxId, data) =>
    api.post(`/mailboxes/${mailboxId}/folders`, data),
  update: (id, data) => api.put(`/folders/${id}`, data),
  delete: (id) => api.delete(`/folders/${id}`),
};

// ── Domains ───────────────────────────────────────────────────────────
export const domainAPI = {
  list: () => api.get("/domains"),
  listVerifiedEmails: () => api.get("/verified-emails"),
};

export const sendPermissionAPI = {
  listMine: () => api.get("/send-permissions"),
  create: (data) => api.post("/send-permissions", data),
};

// ── Sharing ────────────────────────────────────────────────────────────
export const sharingAPI = {
  listGranted: () => api.get("/sharing/granted"),
  listReceived: () => api.get("/sharing/received"),
  getPendingCount: () => api.get("/sharing/received/pending-count"),
  createInvitation: (data) => api.post("/sharing", data),
  revoke: (id) => api.post(`/sharing/${id}/revoke`),
  revokeAll: (mailboxId) => api.post(`/sharing/revoke-all`, { mailboxId }),
  accept: (id) => api.post(`/sharing/${id}/accept`),
  reject: (id) => api.post(`/sharing/${id}/reject`),
  updateScope: (id, data) => api.put(`/sharing/${id}/scope`, data),
  getActivity: (id) => api.get(`/sharing/${id}/activity`),
};

export const adminAPI = {
  getDashboard: () => api.get("/admin/dashboard"),
  getMailboxes: (params) => api.get("/admin/mailboxes", { params }),
  updateMailbox: (id, data) => api.put(`/admin/mailboxes/${id}`, data),
  getUsers: (params) => api.get("/admin/users", { params }),
  updateUser: (id, data) => api.put(`/admin/users/${id}`, data),
  resetPassword: (id, password) =>
    api.post(`/admin/users/${id}/reset-password`, { password }),
  reset2FA: (id) => api.post(`/admin/users/${id}/reset-2fa`),
  forceLogout: (id) => api.post(`/admin/users/${id}/force-logout`),
  deleteUser: (id) => api.delete(`/admin/users/${id}`),
  getUserStats: (id) => api.get(`/admin/users/${id}/stats`),
  impersonate: (id) => api.post(`/admin/users/${id}/impersonate`),
  getSettings: () => api.get("/admin/settings"),
  updateSettings: (data) => api.put("/admin/settings", data),
  testSystemSMTP: (data) => api.post("/admin/settings/system-smtp/test", data),
  getReservedMailboxPrefixes: () => api.get("/admin/reserved-mailbox-prefixes"),
  getDomains: () => api.get("/admin/domains"),
  createDomain: (data) => api.post("/admin/domains", data),
  updateDomain: (id, data) => api.put(`/admin/domains/${id}`, data),
  deleteDomain: (id) => api.delete(`/admin/domains/${id}`),
  setDefaultDomain: (id) => api.post(`/admin/domains/${id}/set-default`),
  generateDomainDKIM: (id) => api.post(`/admin/domains/${id}/dkim`),
  checkDomainHealth: (id) => api.get(`/admin/domains/${id}/health`),
  getOAuthProviders: () => api.get("/admin/oauth-providers"),
  createOAuthProvider: (data) => api.post("/admin/oauth-providers", data),
  updateOAuthProvider: (id, data) =>
    api.put(`/admin/oauth-providers/${id}`, data),
  getSendChannels: () => api.get("/admin/send-channels"),
  createSendChannel: (data) => api.post("/admin/send-channels", data),
  updateSendChannel: (id, data) => api.put(`/admin/send-channels/${id}`, data),
  testSendChannel: (id, data) => api.post(`/admin/send-channels/${id}/test`, data),
  deleteSendChannel: (id) => api.delete(`/admin/send-channels/${id}`),
  getSendPermissionRequests: (params) => api.get("/admin/send-permissions", { params }),
  updateSendPermissionRequest: (id, data) => api.put(`/admin/send-permissions/${id}`, data),
  getTickets: (params) => api.get("/admin/tickets", { params }),
  updateTicket: (id, data) => api.put(`/admin/tickets/${id}`, data),
  deleteTicket: (id) => api.delete(`/admin/tickets/${id}`),
  getAuditLogs: (params) => api.get("/admin/audit", { params }),
  getMailFlows: (params) => api.get("/admin/mail-flows", { params }),
  getBlacklists: (params) => api.get("/admin/blacklists", { params }),
  addBlacklist: (data) => api.post("/admin/blacklists", data),
  deleteBlacklist: (id) => api.delete(`/admin/blacklists/${id}`),
};

// Public (no auth): published pricing and per-host branding
export const publicAPI = {
  pricing: () => api.get("/public/pricing"),
  branding: () => api.get("/public/branding"),
};

// Personal (Pro) subscription
export const subscriptionAPI = {
  listPlans: () => api.get("/plans", { params: { scope: "personal" } }),
  get: () => api.get("/subscription"),
  listOrders: () => api.get("/subscription/orders"),
  createOrder: (data) => api.post("/subscription/orders", data),
  cancelOrder: (orderId) => api.post(`/subscription/orders/${orderId}/cancel`),
  payOrder: (orderId) => api.post(`/subscription/orders/${orderId}/pay`),
  cancel: () => api.post("/subscription/cancel"),
  resume: () => api.post("/subscription/resume"),
  paymentMethods: () => api.get("/payment/methods"),
};

// Enterprise organizations
export const orgAPI = {
  listPlans: () => api.get("/plans", { params: { scope: "business" } }),
  list: () => api.get("/orgs"),
  create: (data) => api.post("/orgs", data),
  get: (id) => api.get(`/orgs/${id}`),
  remove: (id) => api.delete(`/orgs/${id}`),
  transferOwner: (id, toUserId) =>
    api.post(`/orgs/${id}/transfer-owner`, { to_user_id: toUserId }),
  getSubscription: (id) => api.get(`/orgs/${id}/subscription`),
  createOrder: (id, data) => api.post(`/orgs/${id}/orders`, data),
  // Custom branding (shown when members use the org's own domain)
  getBranding: (id) => api.get(`/orgs/${id}/branding`),
  updateBranding: (id, data) => api.put(`/orgs/${id}/branding`, data),
  uploadLogo: (id, file) => {
    const form = new FormData();
    form.append("file", file);
    // Let the browser/Axios add the multipart boundary. Supplying only the
    // media type can produce an unparseable request on some clients.
    return api.post(`/orgs/${id}/branding/logo`, form);
  },
  deleteLogo: (id) => api.delete(`/orgs/${id}/branding/logo`),
  getSendConfig: (id) => api.get(`/orgs/${id}/send-config`),
  setSendConfig: (id, data) => api.put(`/orgs/${id}/send-config`, data),
  deleteSendConfig: (id) => api.delete(`/orgs/${id}/send-config`),
  // Domains
  listDomains: (id) => api.get(`/orgs/${id}/domains`),
  addDomain: (id, domain) => api.post(`/orgs/${id}/domains`, { domain }),
  verifyDomain: (id, domainId) =>
    api.post(`/orgs/${id}/domains/${domainId}/verify`),
  deleteDomain: (id, domainId) =>
    api.delete(`/orgs/${id}/domains/${domainId}`),
  // Members
  listMembers: (id) => api.get(`/orgs/${id}/members`),
  invite: (id, data) => api.post(`/orgs/${id}/members`, data),
  updateMember: (id, memberId, data) =>
    api.put(`/orgs/${id}/members/${memberId}`, data),
  removeMember: (id, memberId) =>
    api.delete(`/orgs/${id}/members/${memberId}`),
  // Mailboxes
  listMailboxes: (id) => api.get(`/orgs/${id}/mailboxes`),
  createMailbox: (id, data) => api.post(`/orgs/${id}/mailboxes`, data),
  updateMailbox: (id, mbId, data) =>
    api.put(`/orgs/${id}/mailboxes/${mbId}`, data),
  deleteMailbox: (id, mbId) => api.delete(`/orgs/${id}/mailboxes/${mbId}`),
};

// Voucher (redemption code) — user side
export const voucherAPI = {
  redeem: (code) => api.post("/voucher/redeem", { code }),
  myRedemptions: () => api.get("/voucher/redemptions"),
};

// Energy wallet
export const walletAPI = {
  get: () => api.get("/wallet"),
  ledger: (params) => api.get("/wallet/ledger", { params }),
  topup: (amount) => api.post("/wallet/topup", { amount }),
  topupCNY: (amount, provider, payType) => api.post("/wallet/topup/cny", { amount, provider, pay_type: payType }),
};

// Admin: plans (personal + business) & subscriptions
export const adminPlanAPI = {
  list: (params) => api.get("/admin/plans", { params }),
  listOrgs: (params) => api.get("/admin/orgs", { params }),
  create: (data) => api.post("/admin/plans", data),
  update: (id, data) => api.put(`/admin/plans/${id}`, data),
  remove: (id) => api.delete(`/admin/plans/${id}`),
  grantSubscription: (orgId, data) =>
    api.post(`/admin/orgs/${orgId}/subscription`, data),
  grantUserSubscription: (userId, data) =>
    api.post(`/admin/users/${userId}/subscription`, data),
  revokeUserSubscription: (userId) =>
    api.delete(`/admin/users/${userId}/subscription`),
};

// Admin: voucher (redemption code) generation & management
export const adminVoucherAPI = {
  list: (params) => api.get("/admin/vouchers", { params }),
  create: (data) => api.post("/admin/vouchers", data),
  update: (id, data) => api.put(`/admin/vouchers/${id}`, data),
  remove: (id) => api.delete(`/admin/vouchers/${id}`),
};

// Admin: order management (view all orders, manually mark as paid)
export const adminOrderAPI = {
  list: (params) => api.get("/admin/orders", { params }),
  markPaid: (orderId) => api.post(`/admin/orders/${orderId}/mark-paid`),
};

export default api;
export { api };
