// Static tier copy. Prices and quotas are read at runtime from the platform
// (`/api/v1/public/pricing`); the numbers below mirror the published plans and
// are what SSR and an unreachable API render.
//
// `price: 0` marks the genuinely free tier, rendered from i18n
// `pricing.freePrice`. A paid tier carries `price: null` plus a `fallbackPrice`
// used only when the live figure is missing.
//
// Every tier is self-service: the CTA always leads to registration, never to a
// sales contact.

/** Bilingual cell helper for the comparison table. */
const same = (value) => ({ zh: value, en: value })

export const plans = [
  {
    id: 'free',
    name: { zh: '个人免费', en: 'Free' },
    audience: { zh: '个人用户', en: 'For individuals' },
    // 0 means actually free.
    price: 0,
    tagline: {
      zh: '想先试试自己的邮箱，从这里开始。',
      en: 'The starting point if you just want a mailbox of your own.',
    },
    highlighted: false,
    cta: 'register',
    features: [
      { zh: '网页端收发：富文本撰写、附件、草稿、已发送、星标', en: 'Full webmail: composer, attachments, drafts, sent, starred' },
      { zh: '多文件夹与收信规则', en: 'Nested folders and inbound rules' },
      { zh: 'IMAP / POP3 / SMTP 客户端接入（专用密码）', en: 'IMAP / POP3 / SMTP access with app-specific passwords' },
      { zh: 'rspamd 反垃圾与隔离区', en: 'rspamd spam filtering with quarantine' },
      { zh: '两步验证（TOTP）与登录审计', en: 'TOTP two-factor authentication and login audit log' },
    ],
  },
  {
    id: 'pro',
    name: { zh: '个人专业', en: 'Pro' },
    audience: { zh: '重度个人用户', en: 'For power users' },
    // Headline price comes from the platform's published personal plan.
    price: null,
    fallbackPrice: { amount: '¥49', from: false },
    tagline: {
      zh: '需要更多邮箱、更大配额和完整协作能力时升级。',
      en: 'For more mailboxes, more quota and the full collaboration toolkit.',
    },
    highlighted: true,
    cta: 'register',
    features: [
      { zh: '包含免费版全部功能', en: 'Everything in Free' },
      { zh: '更多邮箱地址与更大存储配额（见下方对比表）', en: 'More mailbox addresses and storage (see the comparison table)' },
      { zh: '邮箱共享与邮箱转让', en: 'Mailbox sharing and mailbox transfer' },
      { zh: '邮件清理工具：批量清理、待清理预览、彻底粉碎', en: 'Cleanup tools: bulk clean, preview, permanent shred' },
      { zh: 'Telegram 通知与数据统计', en: 'Telegram notifications and usage statistics' },
    ],
  },
  {
    id: 'business',
    name: { zh: '企业', en: 'Business' },
    audience: { zh: '团队与组织', en: 'For teams and organisations' },
    // Headline price comes from the platform's published business plan.
    price: null,
    fallbackPrice: { amount: '¥99', from: true },
    tagline: {
      zh: '用自有域名建企业邮局，成员、配额与可达性一起管。',
      en: 'Custom-domain mail with members, quotas and deliverability in one place.',
    },
    highlighted: false,
    cta: 'register',
    features: [
      { zh: '包含专业版全部功能', en: 'Everything in Pro' },
      { zh: '自有域名企业邮局，MX / SPF / DKIM / DMARC 一键生成校验', en: 'Custom-domain mail with generated and verified MX / SPF / DKIM / DMARC' },
      { zh: 'DNS 健康检查', en: 'DNS health checks' },
      { zh: '组织成员管理、邮箱配额与组织管理员', en: 'Member management, per-organisation quotas and organisation admins' },
      { zh: '发信通道与中转、发信日志、速率限制', en: 'Send channels and relay, send logs, rate limits' },
      { zh: '管理后台：用户、域名、套餐、订单、系统设置', en: 'Admin console: users, domains, plans, orders, system settings' },
    ],
  },
]

/**
 * Comparison table. `values` is keyed by plan id; a boolean renders as a
 * check/dash, an object renders as bilingual text.
 */
export const comparison = [
  {
    title: { zh: '邮箱与存储', en: 'Mailboxes and storage' },
    rows: [
      // Rows tagged with `quota` are refreshed from the live pricing API; the
      // numbers here mirror the entry plan of each tier for the offline case.
      {
        label: { zh: '邮箱地址数量', en: 'Mailbox addresses' },
        quota: 'mailboxes',
        values: { free: { zh: '25 个', en: '25 mailboxes' }, pro: { zh: '100 个', en: '100 mailboxes' }, business: { zh: '5 个起', en: 'from 5 mailboxes' } },
      },
      {
        label: { zh: '存储配额', en: 'Storage quota' },
        quota: 'storage',
        values: { free: same('60 MB'), pro: same('10 GB'), business: { zh: '1 GB 起', en: 'from 1 GB' } },
      },
      {
        // A single message may not exceed 25 MB on any tier: it is the SMTP
        // server limit, not a plan quota.
        label: { zh: '单封邮件大小上限', en: 'Message size limit' },
        values: { free: same('25 MB'), pro: same('25 MB'), business: same('25 MB') },
      },
      {
        label: { zh: '每日发信量上限', en: 'Daily sending limit' },
        quota: 'send',
        values: { free: { zh: '50 封 / 天', en: '50 / day' }, pro: { zh: '500 封 / 天', en: '500 / day' }, business: { zh: '10 封 / 天起', en: 'from 10 / day' } },
      },
    ],
  },
  {
    title: { zh: '收发与整理', en: 'Mail and organisation' },
    rows: [
      { label: { zh: '网页端收发（富文本、附件、草稿）', en: 'Webmail (rich text, attachments, drafts)' }, values: { free: true, pro: true, business: true } },
      { label: { zh: '多文件夹与星标', en: 'Nested folders and stars' }, values: { free: true, pro: true, business: true } },
      { label: { zh: '收信规则（分拣 / 转发 / 标记）', en: 'Inbound rules (sort / forward / flag)' }, values: { free: true, pro: true, business: true } },
      { label: { zh: '联系人管理', en: 'Contact management' }, values: { free: true, pro: true, business: true } },
      { label: { zh: '邮件清理与彻底粉碎', en: 'Cleanup tools and permanent shred' }, values: { free: true, pro: true, business: true } },
    ],
  },
  {
    title: { zh: '协议与自动化', en: 'Protocols and automation' },
    rows: [
      { label: { zh: 'IMAP 143 / 993', en: 'IMAP 143 / 993' }, values: { free: true, pro: true, business: true } },
      { label: { zh: 'POP3 110 / 995', en: 'POP3 110 / 995' }, values: { free: true, pro: true, business: true } },
      { label: { zh: 'SMTP 提交 587', en: 'SMTP submission 587' }, values: { free: true, pro: true, business: true } },
      { label: { zh: '客户端专用密码', en: 'App-specific passwords' }, values: { free: true, pro: true, business: true } },
      { label: { zh: 'REST API 与 API 密钥', en: 'REST API and API keys' }, values: { free: true, pro: true, business: true } },
    ],
  },
  {
    title: { zh: '协作', en: 'Collaboration' },
    rows: [
      { label: { zh: '邮箱共享', en: 'Mailbox sharing' }, values: { free: false, pro: true, business: true } },
      { label: { zh: '邮箱转让', en: 'Mailbox transfer' }, values: { free: false, pro: true, business: true } },
      { label: { zh: '数据统计', en: 'Usage statistics' }, values: { free: true, pro: true, business: true } },
      { label: { zh: 'Telegram 通知', en: 'Telegram notifications' }, values: { free: true, pro: true, business: true } },
    ],
  },
  {
    title: { zh: '企业能力', en: 'Business capabilities' },
    rows: [
      { label: { zh: '自有域名企业邮局', en: 'Custom-domain enterprise mail' }, values: { free: false, pro: false, business: true } },
      { label: { zh: 'MX / SPF / DKIM / DMARC 生成与校验', en: 'MX / SPF / DKIM / DMARC generation and verification' }, values: { free: false, pro: false, business: true } },
      { label: { zh: 'DNS 健康检查', en: 'DNS health checks' }, values: { free: false, pro: false, business: true } },
      { label: { zh: '组织成员与配额管理', en: 'Organisation members and quotas' }, values: { free: false, pro: false, business: true } },
      { label: { zh: '组织管理员', en: 'Organisation admins' }, values: { free: false, pro: false, business: true } },
      { label: { zh: '发信通道与中转', en: 'Send channels and relay' }, values: { free: false, pro: false, business: true } },
      { label: { zh: '发信日志与速率限制', en: 'Send logs and rate limits' }, values: { free: false, pro: false, business: true } },
      { label: { zh: '管理后台', en: 'Admin console' }, values: { free: false, pro: false, business: true } },
    ],
  },
  {
    title: { zh: '安全', en: 'Security' },
    rows: [
      { label: { zh: '传输层 TLS（SMTP STARTTLS / IMAPS / POP3S / HTTPS）', en: 'TLS in transit (SMTP STARTTLS / IMAPS / POP3S / HTTPS)' }, values: { free: true, pro: true, business: true } },
      { label: { zh: 'rspamd 反垃圾与隔离区', en: 'rspamd filtering with quarantine' }, values: { free: true, pro: true, business: true } },
      { label: { zh: '出站 DKIM 签名', en: 'Outbound DKIM signing' }, values: { free: true, pro: true, business: true } },
      { label: { zh: '收件人可达性预检', en: 'Recipient pre-checks' }, values: { free: true, pro: true, business: true } },
      { label: { zh: '两步验证（TOTP）与登录审计', en: 'TOTP 2FA and login audit log' }, values: { free: true, pro: true, business: true } },
      { label: { zh: '黑名单与登录限流', en: 'Blocklists and login rate limiting' }, values: { free: true, pro: true, business: true } },
    ],
  },
]

export default { plans, comparison }
