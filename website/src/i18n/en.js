export default {
  meta: {
    brand: 'CaoCong Mail',
    tagline: 'Enterprise and personal mailboxes',
    titles: {
      home: 'Professional enterprise and personal mailboxes',
      features: 'Personal mailbox features',
      business: 'Business mail on your own domain',
      security: 'Security and anti-abuse',
      pricing: 'Pricing',
      developers: 'Developers',
      terms: 'Terms of Service',
      privacy: 'Privacy Policy',
      voucher: 'Redeem a voucher',
      notFound: 'Page not found',
    },
  },

  a11y: {
    skipToContent: 'Skip to main content',
    mainNav: 'Main navigation',
    footerNav: 'Footer navigation',
    languageSwitch: 'Switch language',
    toggleTheme: 'Toggle light or dark theme',
    openMenu: 'Open menu',
    closeMenu: 'Close menu',
    breadcrumb: 'You are here',
  },

  nav: {
    features: 'Personal',
    business: 'Business',
    security: 'Security',
    pricing: 'Pricing',
    developers: 'Developers',
  },

  actions: {
    getStarted: 'Get started free',
    signIn: 'Sign in',
    openMailbox: 'Open mailbox',
    createFree: 'Create a free mailbox',
    subscribeNow: 'Subscribe now',
    openTicket: 'Open a ticket',
    seeFeatures: 'See all features',
    seePricing: 'See pricing',
    seeBusiness: 'Explore business mail',
    seeSecurity: 'How we secure mail',
    backHome: 'Back to home',
    learnMore: 'Learn more',
  },

  home: {
    hero: {
      eyebrow: 'Business mail · Personal mail · Custom domains',
      title: 'One modern mailbox for',
      titleHighlight: 'you and your team',
      sub: 'CaoCong Mail runs personal mailboxes and custom-domain business mail side by side: a full webmail client, standard IMAP / POP3 / SMTP access, rspamd spam filtering with a quarantine you control, outbound DKIM signing and guided DNS health checks, all from one console.',
      note: 'Start free, no credit card. Your first mailbox is ready in minutes.',
    },

    mock: {
      windowTitle: 'Inbox · CaoCong Mail',
      searchPlaceholder: 'Search mail',
      compose: 'Compose',
      accountLabel: 'you@yourdomain.com',
      folders: [
        { label: 'Inbox', count: '12' },
        { label: 'Starred', count: '3' },
        { label: 'Drafts', count: '1' },
        { label: 'Sent', count: '' },
        { label: 'Quarantine', count: '2' },
      ],
      messages: [
        { from: 'Domain setup', subject: 'DKIM record verified', preview: 'SPF, DKIM and DMARC are now live for yourdomain.com.', time: '09:41', tag: 'System' },
        { from: 'Alex Chen', subject: 'Weekly delivery report', preview: 'Send success rate and bounce reasons are in the attachment.', time: 'Yesterday', tag: 'Team' },
        { from: 'Quarantine', subject: '2 messages were held', preview: 'Review the details and release anything that looks fine.', time: 'Monday', tag: 'Anti-spam' },
      ],
      note: 'Interface illustration',
    },

    values: {
      title: 'Why teams pick CaoCong Mail',
      sub: 'The convenience people want from a personal mailbox, with the control an organisation needs.',
      items: [
        { title: 'One account, many mailboxes', desc: 'Run several mailbox addresses from a single account and keep contexts apart without signing in and out.' },
        { title: 'Mail on your own domain', desc: 'Send and receive on your company domain, with members, quotas and admin roles configured centrally.' },
        { title: 'Works with any client', desc: 'IMAP, POP3 and SMTP submission stay open, so Outlook, Thunderbird and Apple Mail just connect.' },
        { title: 'Filtering and deliverability', desc: 'rspamd scanning with a quarantine, plus outbound DKIM signing and recipient pre-checks on the way out.' },
      ],
    },

    individuals: {
      eyebrow: 'For individuals',
      title: 'Everyday mail that gets out of the way',
      sub: 'A rich-text composer, attachments, drafts, stars and nested folders, plus inbound rules and cleanup tools that keep the inbox honest.',
      bullets: [
        'Multiple mailbox addresses under a single account',
        'Full webmail: rich-text composer, attachments, drafts, sent, starred, nested folders',
        'Inbound rules that sort, forward and flag automatically',
        'Contact management for the people you write to most',
        'Cleanup tools: bulk clean, preview before deleting, permanent shred',
        'Mailbox sharing and mailbox transfer of ownership',
      ],
    },

    business: {
      eyebrow: 'For business',
      domainExample: 'yourcompany.com',
      title: 'Turn your domain into a mail system',
      sub: 'Generate and verify MX / SPF / DKIM / DMARC in one pass, set up members and quotas, then protect deliverability with send logs and rate limits.',
      bullets: [
        'Custom-domain enterprise mail for the whole organisation',
        'Guided DNS setup: MX / SPF / DKIM / DMARC generated and verified for you',
        'Ongoing DNS health checks that catch configuration drift',
        'Member management, per-organisation quotas and organisation admins',
        'Send channels and relay, send logs and rate limits',
        'Admin console for users, domains, plans, orders and system settings',
      ],
    },

    protocols: {
      eyebrow: 'Standard protocols',
      title: 'We do not lock you into our client',
      sub: 'CaoCong Mail speaks standard mail protocols. Use the web app if you like it, or keep the desktop client you already trust.',
      items: [
        { name: 'IMAP', ports: '143 / 993', desc: 'Keep inbox and folder state in sync across devices.' },
        { name: 'POP3', ports: '110 / 995', desc: 'Download messages and keep them locally.' },
        { name: 'SMTP submission', ports: '587', desc: 'Send from any client or script.' },
      ],
      clientsTitle: 'Clients we test against',
      clients: ['Microsoft Outlook', 'Mozilla Thunderbird', 'Apple Mail', 'Built-in mobile mail apps'],
      noteTitle: 'App passwords, not your account password',
      note: 'Clients sign in with app-specific passwords, so your account password never goes into third-party software. Server hostnames are shown on the mailbox settings page.',
    },

    security: {
      eyebrow: 'Security and anti-abuse',
      title: 'The unglamorous work, done properly',
      sub: 'Transport encryption, authentication, spam filtering and account protection: every one of them an engineering detail you can verify.',
      items: [
        { title: 'TLS on every hop', desc: 'SMTP STARTTLS, IMAPS, POP3S and HTTPS keep traffic encrypted in transit.' },
        { title: 'rspamd filtering with quarantine', desc: 'Suspicious mail lands in a quarantine you can inspect and release yourself.' },
        { title: 'Outbound authentication', desc: 'Outbound DKIM signing with aligned SPF and DMARC so recipients trust your domain.' },
        { title: 'Account protection', desc: 'TOTP two-factor authentication, login audit logs, login rate limiting and session management.' },
      ],
      commitmentTitle: 'Every claim here is checkable',
      commitmentBody: 'Traffic is encrypted the whole way: SMTP STARTTLS, IMAPS, POP3S and HTTPS. Inbound mail is scored by rspamd and held in a quarantine you release yourself; outbound mail is DKIM signed and aligned with SPF and DMARC. Accounts add TOTP two-factor authentication, login audit logs, login rate limiting and session token management, all visible from the console.',
    },

    grid: {
      title: 'Everything in the mailbox',
      sub: 'Mailboxes, composing, filing, sharing and account security, in one place.',
      items: [
        { title: 'Multiple mailboxes', desc: 'Create several addresses under one account, split by project or identity.' },
        { title: 'Rich-text composer', desc: 'Format the body, add links and attachments, drafts are kept for you.' },
        { title: 'Folders and stars', desc: 'Build your own folder hierarchy and star what matters.' },
        { title: 'Inbound rules', desc: 'Sort, forward or flag messages automatically by condition.' },
        { title: 'Contacts', desc: 'Keep frequent contacts on hand while composing.' },
        { title: 'Cleanup tools', desc: 'Bulk clean, preview what will go, then shred permanently.' },
        { title: 'Mailbox sharing', desc: 'Grant a colleague access to work a mailbox with you.' },
        { title: 'Mailbox transfer', desc: 'Ownership moves as soon as both sides confirm.' },
        { title: 'Usage statistics', desc: 'See message volume and storage usage at a glance.' },
        { title: 'Telegram notifications', desc: 'Get a Telegram ping when new mail arrives.' },
        { title: 'Two-factor auth', desc: 'TOTP codes protect every sign-in.' },
        { title: 'Login audit log', desc: 'Review when, where and how your account was accessed.' },
      ],
    },

    faq: {
      title: 'Frequently asked',
      sub: 'Still curious? The documentation goes deeper.',
      items: [
        { q: 'Can I use my own domain?', a: 'Yes. Business mail runs on your own domain. The console generates the MX, SPF, DKIM and DMARC records, verifies them for you, and keeps checking DNS health afterwards.' },
        { q: 'Is mail encrypted in transit?', a: 'Yes. TLS is negotiated with other mail servers over SMTP STARTTLS, clients collect mail over IMAPS (993) and POP3S (995), and the web client and API are HTTPS only, so credentials never cross the network in the clear.' },
        { q: 'Can I keep using Outlook or Thunderbird?', a: 'Yes. IMAP (143 / 993), POP3 (110 / 995) and SMTP submission (587) are all open, and clients authenticate with app-specific passwords.' },
        { q: 'How is spam handled?', a: 'Inbound mail is scanned by rspamd and anything held goes to a quarantine. You can inspect held messages and release them yourself.' },
        { q: 'How many mailboxes can one account hold?', a: 'One account can manage several mailbox addresses; the exact allowance depends on the plan you choose; see the pricing page.' },
        { q: 'Can a mailbox be handed to someone else?', a: 'Yes. The owner starts a transfer to a chosen recipient, and the mailbox moves as soon as the recipient accepts, with the whole exchange recorded. If you only need collaboration, mailbox sharing grants access without transferring ownership.' },
      ],
    },

    cta: {
      title: 'Open a mailbox today',
      sub: 'Individuals can start for free. Teams that need custom-domain business mail sign up, create an organisation and buy a business plan in the console, with no sales call involved.',
    },
  },

  features: {
    hero: {
      eyebrow: 'Personal mailbox',
      title: 'The complete personal mailbox tour',
      sub: 'Composing, organising, cleaning up and staying secure, itemised.',
    },
    groups: [
      {
        title: 'Reading and writing',
        desc: 'The web app covers the whole daily loop.',
        items: [
          { title: 'Rich-text composer', desc: 'Bold, lists, links and the formatting you need for a real message.' },
          { title: 'Attachments', desc: 'Upload files directly and view or download what arrives.' },
          { title: 'Drafts kept for you', desc: 'Walk away mid-sentence; the draft stays in the drafts folder.' },
          { title: 'Sent mail and stars', desc: 'Everything you send is archived, and stars pull the important threads back up.' },
        ],
      },
      {
        title: 'Organising and automation',
        desc: 'Let rules do the sorting so the inbox stops piling up.',
        items: [
          { title: 'Nested folders', desc: 'Build a hierarchy per project, client or identity.' },
          { title: 'Inbound rules', desc: 'Sort, forward or flag by sender, subject and other conditions.' },
          { title: 'Contact management', desc: 'Keep frequent contacts in one place and pick them while composing.' },
          { title: 'Cleanup tools', desc: 'Bulk clean old mail, preview exactly what will go, then shred it permanently.' },
        ],
      },
      {
        title: 'Multiple mailboxes and collaboration',
        desc: 'One account, every identity you need.',
        items: [
          { title: 'Multiple mailboxes', desc: 'Run several addresses from one account and keep work and life apart.' },
          { title: 'Mailbox sharing', desc: 'Grant someone access to work a mailbox with you, which suits support or team inboxes.' },
          { title: 'Mailbox transfer', desc: 'Move ownership once both sides confirm, with a traceable record.' },
          { title: 'Usage statistics', desc: 'Track message volume and storage usage over time.' },
        ],
      },
      {
        title: 'Clients and protocols',
        desc: 'Your mail, your client.',
        items: [
          { title: 'IMAP 143 / 993', desc: 'Sync inbox and folder state across every device.' },
          { title: 'POP3 110 / 995', desc: 'Download mail and keep it locally for the long term.' },
          { title: 'SMTP submission 587', desc: 'Send from a desktop client or a script.' },
          { title: 'App-specific passwords', desc: 'Issue a separate password per client and revoke it independently.' },
        ],
      },
      {
        title: 'Notifications',
        desc: 'You should not have to watch a browser tab.',
        items: [
          { title: 'Telegram notifications', desc: 'Push new-mail alerts to Telegram.' },
          { title: 'Usage insight', desc: 'Pair statistics with notifications to spot volume changes early.' },
        ],
      },
      {
        title: 'Account security',
        desc: 'Protecting the mailbox matters as much as protecting the mail.',
        items: [
          { title: 'Two-factor authentication (TOTP)', desc: 'Use any TOTP authenticator app for one-time codes.' },
          { title: 'Login audit log', desc: 'Review historical sign-ins with time and origin.' },
          { title: 'Sessions and tokens', desc: 'Inspect and revoke active sessions and access tokens.' },
        ],
      },
    ],
    cta: {
      title: 'Try a mailbox',
      sub: 'The free plan already covers webmail, folders and protocol access.',
    },
  },

  business: {
    hero: {
      eyebrow: 'Business mail',
      title: 'Your domain, your mail system',
      sub: 'Domain onboarding, members and quotas, deliverability, and an admin console: CaoCong Mail ships real tooling for all four.',
    },
    pillars: {
      title: 'Four core capabilities',
      items: [
        { title: 'Your own domain', desc: 'Bring yourcompany.com to CaoCong Mail so the whole team sends and receives on the company domain.' },
        { title: 'Organisations and quotas', desc: 'Add members, set mailbox quotas and appoint organisation admins to share the day-to-day work.' },
        { title: 'Deliverability', desc: 'Send channels and relay, send logs and rate limits, backed by DKIM signing and recipient pre-checks.' },
        { title: 'Admin console', desc: 'Users, domains, plans, orders and system settings in a single control panel.' },
      ],
    },
    dns: {
      eyebrow: 'DNS onboarding',
      title: 'Records generated, configuration verified',
      sub: 'No hand-assembled TXT strings. CaoCong Mail produces the record values, you paste them at your DNS provider, then come back and hit verify.',
      steps: [
        { title: 'Add the domain', desc: 'Enter the domain in the console and the required records are generated.' },
        { title: 'Generate MX / SPF / DKIM / DMARC', desc: 'Everything inbound routing and outbound authentication needs, in one pass.' },
        { title: 'Verify in one click', desc: 'Run the check and see record-by-record whether it has propagated.' },
        { title: 'Continuous health checks', desc: 'DNS health checks keep watching, so configuration drift surfaces early.' },
      ],
      recordsTitle: 'Records involved',
      records: [
        { type: 'MX', desc: 'Points inbound mail for your domain at CaoCong Mail.' },
        { type: 'SPF', desc: 'Declares which servers may send on behalf of your domain.' },
        { type: 'DKIM', desc: 'Publishes the public key recipients use to verify outbound signatures.' },
        { type: 'DMARC', desc: 'States the policy and reporting address when authentication fails.' },
      ],
    },
    org: {
      eyebrow: 'Organisation management',
      title: 'Members, quotas and permissions',
      sub: 'When headcount changes, mailbox admin should not become a project.',
      items: [
        { title: 'Member management', desc: 'Add or remove organisation members and assign their mailboxes.' },
        { title: 'Mailbox quotas', desc: 'Set mailbox counts and usage quotas per organisation.' },
        { title: 'Organisation admins', desc: 'Appoint admins to handle routine account work.' },
        { title: 'Shared inboxes', desc: 'Use mailbox sharing so several people can work the same inbox.' },
      ],
    },
    deliverability: {
      eyebrow: 'Deliverability',
      title: 'Sent is not delivered',
      sub: 'A damaged sending reputation is slow to repair, so there are checks on both sides of the send.',
      items: [
        { title: 'Send channels and relay', desc: 'Configure send channels and relay to route outbound traffic the way you need.' },
        { title: 'Send logs', desc: 'Every outbound message is logged, so delivery investigations start with facts.' },
        { title: 'Rate limits', desc: 'Cap sending rates so an anomaly cannot drag your domain reputation down.' },
        { title: 'Recipient pre-checks', desc: 'Reject domains with no MX record and disposable domains before you waste a send.' },
      ],
    },
    admin: {
      eyebrow: 'Admin console',
      title: 'One console for the whole platform',
      sub: 'The centralised view for administrators.',
      items: [
        { title: 'User management', desc: 'Review and manage platform users and their mailboxes.' },
        { title: 'Domain management', desc: 'Manage onboarded domains and their DNS status.' },
        { title: 'Plans and orders', desc: 'Maintain plan configuration and review order records.' },
        { title: 'System settings', desc: 'Adjust platform-level configuration and runtime parameters.' },
      ],
    },
    cta: {
      title: 'Bring your domain to CaoCong Mail',
      sub: 'Tell us the domain, the headcount and the quotas you need, and we will get the mail system set up with you.',
    },
  },

  security: {
    hero: {
      eyebrow: 'Security and anti-abuse',
      title: 'Security you can verify, item by item',
      sub: 'Every mechanism below maps to a setting you can change or a log you can read in the console.',
    },
    commitment: {
      title: 'What CaoCong Mail provides',
      body: 'Encryption in transit, strict authentication and access control, rspamd spam filtering with a quarantine, outbound DKIM signing aligned with SPF and DMARC, and a complete login and activity audit trail. Each category below breaks down how it is implemented.',
    },
    groups: [
      {
        title: 'Encryption in transit',
        desc: 'Mail and credentials are encrypted whenever they cross the network.',
        items: [
          { title: 'SMTP STARTTLS', desc: 'TLS is negotiated when exchanging mail with other servers.' },
          { title: 'IMAPS / POP3S', desc: 'Clients fetch mail over the encrypted 993 / 995 ports.' },
          { title: 'HTTPS', desc: 'The web app and the API are HTTPS only.' },
        ],
      },
      {
        title: 'Inbound protection',
        desc: 'Stop the junk while leaving the final call to you.',
        items: [
          { title: 'rspamd scanning', desc: 'Inbound mail is scored and classified by the rspamd engine.' },
          { title: 'Quarantine', desc: 'Held messages go to a quarantine where you can inspect and release them.' },
          { title: 'Blocklists', desc: 'Maintain sender and domain blocklists to refuse mail outright.' },
        ],
      },
      {
        title: 'Outbound authentication and reputation',
        desc: 'Let recipients trust your domain, and keep your sending reputation intact.',
        items: [
          { title: 'DKIM signing', desc: 'Outbound mail is signed so recipients can verify it was not tampered with.' },
          { title: 'SPF / DMARC alignment', desc: 'Sending identity stays aligned with your SPF and DMARC policy.' },
          { title: 'Recipient pre-checks', desc: 'Recipient domains are checked before sending; no-MX and disposable domains are refused.' },
          { title: 'Rate limits', desc: 'Outbound rate limits stop an anomaly from harming your domain reputation.' },
        ],
      },
      {
        title: 'Accounts and access control',
        desc: 'The account itself is the first door.',
        items: [
          { title: 'Two-factor authentication (TOTP)', desc: 'One-time codes are verified at sign-in.' },
          { title: 'Login rate limiting', desc: 'Abusive sign-in attempts are throttled to blunt credential stuffing.' },
          { title: 'Sessions and tokens', desc: 'Inspect and revoke sessions, access tokens and app-specific passwords.' },
          { title: 'Login audit log', desc: 'Sign-in history is retained so unusual access can be traced.' },
        ],
      },
    ],
    cta: {
      title: 'Want the implementation detail?',
      sub: 'The documentation covers protocol ports, DNS records and anti-spam policy in full.',
    },
  },

  pricing: {
    hero: {
      eyebrow: 'Pricing',
      title: 'Pick the plan that fits',
      sub: 'Personal mailboxes start free. Pro is billed per year for one account, Business per organisation.',
    },
    freePrice: '$0',
    perMonth: '/ month',
    perYear: '/ year',
    perDays: '/ {n} days',
    pointsPrice: '{n} energy',
    fromPrice: 'from {n}',
    orPoints: 'or {n} energy',
    unitMailboxes: '{n} mailboxes',
    unitStorageGB: '{n} GB',
    unitStorageMB: '{n} MB',
    unitPerDay: '{n} / day',
    mostPopular: 'Most popular',
    tableTitle: 'Plan comparison',
    tableSub: 'The same mail engine throughout; plans differ in quota and organisation features.',
    featureColumn: 'Feature',
    included: 'Included',
    notIncluded: 'Not included',
    faq: {
      title: 'Pricing questions',
      items: [
        { q: 'Will the free plan stay free?', a: 'Yes. The free plan is a permanent offer for individuals, with the mailbox, storage and sending quotas listed in the comparison table above.' },
        { q: 'How are Pro and Business billed?', a: 'Both are billed per year. Pro covers one account; Business is bought per organisation and carries that organisation\u2019s domain and member mailbox allowance.' },
        { q: 'What is the real difference between personal and business?', a: 'Business adds custom-domain mail, organisation members and quotas, organisation admins, send channels and send logs: the organisation-facing half of the platform.' },
        { q: 'Can I start free and upgrade later?', a: 'Yes. Your account and mailbox data stay in place, and the new quotas and organisation features apply once the plan changes.' },
        { q: 'Which payment methods are supported?', a: 'Alipay and WeChat Pay in CNY, USDT and other crypto, or NodeLoc energy points.' },
      ],
    },
    cta: {
      title: 'Not sure which one?',
      sub: 'Start on the free plan and upgrade to Pro or Business in the console whenever you outgrow it. New quotas apply immediately, with no approval step.',
    },
  },

  developers: {
    hero: {
      eyebrow: 'Developers',
      title: 'Standard protocols plus a REST API',
      sub: 'Connect any client or script over IMAP / POP3 / SMTP, and automate the platform with the REST API and API keys.',
    },
    api: {
      eyebrow: 'REST API',
      title: 'Automation driven by API keys',
      sub: 'Create an API key and call the REST API to automate your workflow. Keys are revoked individually and never affect your sign-in credentials.',
      items: [
        { title: 'REST API', desc: 'Reach platform capabilities over HTTP for integration with the systems you already run.' },
        { title: 'API keys', desc: 'Issue a separate key per purpose and revoke any of them at will.' },
        { title: 'App-specific passwords', desc: 'Give mail clients and scripts their own protocol credentials.' },
      ],
      sampleTitle: 'Example request',
      sampleNote: 'The sample shows the request shape only. See the documentation for the full endpoint list, paths and parameters.',
      sample: [
        '# Call the REST API with an API key (paths are in the docs)',
        'curl -H "Authorization: Bearer $CAOCONG_MAIL_API_KEY" \\',
        '     -H "Accept: application/json" \\',
        '     https://example.com/api/...',
      ],
    },
    protocols: {
      eyebrow: 'Protocols',
      title: 'Protocols and ports',
      sub: 'Standard ports, standard behaviour, no proprietary SDK.',
      headers: { protocol: 'Protocol', port: 'Port', encryption: 'Encryption', usage: 'Use for' },
      rows: [
        { protocol: 'IMAP', port: '993', encryption: 'TLS', usage: 'Multi-device sync (recommended)' },
        { protocol: 'IMAP', port: '143', encryption: 'STARTTLS', usage: 'Legacy-client fetch port' },
        { protocol: 'POP3', port: '995', encryption: 'TLS', usage: 'Download and keep locally (recommended)' },
        { protocol: 'POP3', port: '110', encryption: 'STARTTLS', usage: 'Legacy-client download port' },
        { protocol: 'SMTP', port: '587', encryption: 'STARTTLS', usage: 'Submission from clients and scripts' },
      ],
      hostNote: 'Server hostnames are published on the mailbox settings page and in the documentation; use the values shown there.',
    },
    automation: {
      title: 'Common patterns',
      items: [
        { title: 'Transactional notifications', desc: 'Send notification mail from an application or cron job over the SMTP submission port.' },
        { title: 'Archiving and backup', desc: 'Mirror mail into your own archive with IMAP or POP3.' },
        { title: 'Workflow integration', desc: 'Combine inbound rules with the REST API to pull mail into internal workflows.' },
      ],
    },
    cta: {
      title: 'Start with the docs',
      sub: 'Protocol setup, DNS records and API usage are all documented.',
    },
  },

  legal: {
    lastUpdated: 'Last updated',
	lastUpdatedValue: '6 September 2026',
    terms: {
      title: 'Terms of Service',
      intro: 'By using CaoCong Mail, you agree to these terms. If you use the service for an organisation, you confirm that you may accept them on its behalf.',
      sections: [
        { title: '1. Service', body: 'CaoCong Mail provides personal mailboxes, organisations, custom domains, standard mail protocols, webmail, rules, sharing, attachments and administration. Available features, quotas, retention and service levels are those shown in the console and current plan pages.' },
        { title: '2. Accounts and security', body: 'You must provide a working recovery address, protect passwords, app passwords and two-factor credentials, and take responsibility for activity under your account. If access is compromised, change the password, revoke sessions and contact support promptly.' },
        { title: '3. Acceptable use', body: 'You may not send spam, phishing, malware or unlawful content; automate registrations; credential-stuff accounts; evade challenges, limits or quotas; or disrupt the service or other users. We may restrict delivery, suspend accounts, quarantine mail or remove content that creates a security risk.' },
        { title: '4. Delivery and content', body: 'Internet mail delivery depends on recipient policy, DNS, reputation and network conditions, so delivery of every message is not guaranteed. You retain rights in your content and permit us to process it only to store and deliver mail, filter abuse, back up data and diagnose faults.' },
        { title: '5. Plans, payment and refunds', body: 'The price, billing period, quota and expiry shown at purchase and on the order govern a plan. Unless mandatory law or the purchase page says otherwise, an active service period is not automatically refundable. Expired plans may enter grace and read-only stages before published retention rules apply.' },
        { title: '6. Suspension and termination', body: 'You may stop using the service and delete your data. We may immediately suspend affected features for serious abuse, security risk, non-payment or a legal requirement. Where practical, we will explain the reason and recovery path through an account notice or support ticket.' },
        { title: '7. Availability and liability', body: 'We take reasonable steps to operate the service, but maintenance, networks, upstream providers and events outside our control can interrupt it. To the extent permitted by law, we are not liable for indirect loss, lost profit or lost data. Keep a separate copy of important mail.' },
        { title: '8. Changes and contact', body: 'Material changes will be announced on the site or in the console with an effective date. Continued use after that date accepts the updated terms. Open a support ticket in the console with questions.' },
      ],
    },
    privacy: {
      title: 'Privacy Policy',
      intro: 'This policy explains the data CaoCong Mail processes to provide and protect the mail service, how it is used and how you can manage it.',
      sections: [
        { title: '1. Data we process', body: 'We process account names, recovery addresses, third-party sign-in identifiers, organisation details and orders; message bodies, headers, addresses, attachments and delivery state; and login IPs, device data, security audits, spam results and support tickets. Passwords are stored as irreversible hashes, while two-factor secrets and sensitive channel credentials use the system security controls.' },
        { title: '2. Why we use it', body: 'We use data to create and verify accounts, deliver and synchronise mail, run rules and sharing, apply billing and quotas, block abuse and attacks, investigate faults, send service notices and comply with applicable law. We do not sell personal data.' },
        { title: '3. Service providers', body: 'When you enable a related feature, data may go to sign-in or payment providers such as NodeLoc, Cloudflare Turnstile, Telegram notifications, object storage and mail delivery services. Those providers process received data under their policies; configurable integrations appear in the console.' },
        { title: '4. Retention and deletion', body: 'We keep data while needed to provide the service and meet security, accounting or legal duties. Mail follows the cleanup date, keep-forever choice and plan retention shown in the console. Deleted data leaves online systems, while limited backup copies may remain until their rotation period ends.' },
        { title: '5. Security', body: 'Controls include access restrictions, encrypted transport, protection for sensitive configuration, session revocation, rate limits, audit logs and spam scanning. No system is completely secure; use a unique strong password and enable two-factor authentication.' },
        { title: '6. Your choices and rights', body: 'The console lets you view and correct account details, export mailboxes, delete mail, revoke shares and manage third-party connections. You may open a ticket to request access, correction or deletion of personal data. Some accounting or security records may remain where law requires.' },
        { title: '7. Regions and minors', body: 'Infrastructure and service providers may operate in different regions. You are responsible for confirming that use is permitted where you live. Users below the local age of digital consent should use the service only with guardian permission and supervision.' },
        { title: '8. Contact and updates', body: 'This page shows the date of each update, and material changes will be announced on the site or in the console. Open a support ticket for privacy questions or rights requests so we can verify identity and record the response.' },
      ],
    },
  },

  voucher: {
    hero: {
      eyebrow: 'Voucher',
      title: 'Redeem your voucher',
      sub: 'Enter the code you received to activate a Pro subscription on your account.',
    },
    form: {
      label: 'Voucher code',
      placeholder: 'e.g. CAOCONG-PRO-2026',
      submit: 'Redeem',
      submitting: 'Redeeming…',
      note: 'Each code can only be redeemed once per account.',
      genericError: 'Could not redeem this code, please try again.',
    },
    success: {
      title: 'Voucher redeemed',
      body: 'Your account now has {plan} for {days} days. It is active immediately.',
    },
    guest: {
      title: 'Sign in to redeem',
      body: 'A voucher is tied to your account, so sign in (or create a free account) first, then come back to this page to redeem your code.',
    },
  },

  notFound: {
    code: '404',
    title: 'This page does not exist',
    sub: 'The link may be out of date, or the address was mistyped.',
  },

  footer: {
    tagline: 'Enterprise and personal mailboxes: standard protocols, your own domain, anti-abuse you can verify.',
    columns: {
      product: 'Product',
      business: 'Business',
      resources: 'Resources',
      legal: 'Legal',
    },
    links: {
      features: 'Personal features',
      pricing: 'Pricing',
      security: 'Security and anti-abuse',
      developers: 'Developers',
      business: 'Business mail',
      customDomain: 'Custom domain setup',
      deliverability: 'Deliverability',
      adminConsole: 'Admin console',
      signIn: 'Sign in',
      register: 'Create an account',
      protocols: 'Protocols and ports',
      terms: 'Terms of Service',
      privacy: 'Privacy Policy',
      support: 'Open a ticket',
    },
    languageTitle: 'Language',
    copyright: '© 2026 CaoCong Mail',
  },
}
