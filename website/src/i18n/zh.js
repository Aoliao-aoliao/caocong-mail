export default {
  meta: {
    brand: '草丛 Mail',
    tagline: '企业邮箱与个人邮箱',
    titles: {
      home: '专业的企业邮箱与个人邮箱',
      features: '个人邮箱功能',
      business: '企业邮箱与自有域名',
      security: '安全与反滥用',
      pricing: '价格方案',
      developers: '开发者',
      terms: '服务条款',
      privacy: '隐私政策',
      voucher: '兑换码',
      notFound: '页面不存在',
    },
  },

  a11y: {
    skipToContent: '跳到主要内容',
    mainNav: '主导航',
    footerNav: '页脚导航',
    languageSwitch: '切换语言',
    toggleTheme: '切换深浅模式',
    openMenu: '打开菜单',
    closeMenu: '关闭菜单',
    breadcrumb: '当前位置',
  },

  nav: {
    features: '个人邮箱',
    business: '企业邮箱',
    security: '安全',
    pricing: '价格',
    developers: '开发者',
  },

  actions: {
    getStarted: '免费注册',
    signIn: '登录',
    openMailbox: '进入邮箱',
    createFree: '创建免费邮箱',
    subscribeNow: '立即开通',
    openTicket: '提交工单',
    seeFeatures: '查看全部功能',
    seePricing: '查看价格',
    seeBusiness: '了解企业邮箱',
    seeSecurity: '了解安全能力',
    backHome: '返回首页',
    learnMore: '了解更多',
  },

  home: {
    hero: {
      eyebrow: '企业邮箱 · 个人邮箱 · 自有域名',
      title: '一套现代邮箱，服务',
      titleHighlight: '你和你的团队',
      sub: '草丛 Mail 同时提供个人邮箱与自有域名企业邮局：网页端收发、IMAP / POP3 / SMTP 标准协议接入、rspamd 反垃圾与隔离区、出站 DKIM 签名与 DNS 健康检查，全部集中在同一个后台。',
      note: '免费开始，无需信用卡，几分钟内就能收发第一封邮件。',
    },

    mock: {
      windowTitle: '收件箱 · 草丛 Mail',
      searchPlaceholder: '搜索邮件',
      compose: '写邮件',
      accountLabel: 'you@yourdomain.com',
      folders: [
        { label: '收件箱', count: '12' },
        { label: '星标', count: '3' },
        { label: '草稿', count: '1' },
        { label: '已发送', count: '' },
        { label: '隔离区', count: '2' },
      ],
      messages: [
        { from: '域名管理', subject: 'DKIM 记录校验通过', preview: 'yourdomain.com 的 SPF、DKIM、DMARC 均已生效。', time: '09:41', tag: '系统' },
        { from: '张倩', subject: '本周投递报告', preview: '发信成功率与退信原因已整理在附件里。', time: '昨天', tag: '团队' },
        { from: '隔离区', subject: '2 封邮件已被拦截', preview: '可在隔离区查看详情，确认后一键放行。', time: '周一', tag: '反垃圾' },
      ],
      note: '界面示意图',
    },

    values: {
      title: '为什么选择草丛 Mail',
      sub: '把个人邮箱要的顺手，和企业邮局要的可控，放在同一个平台上。',
      items: [
        { title: '一个账号，多个邮箱', desc: '在同一个账号下管理多个邮箱地址，按用途分开收发，不必反复登出登录。' },
        { title: '自有域名企业邮局', desc: '用公司自己的域名收发信，成员、配额、管理员权限统一在后台配置。' },
        { title: '任意客户端可用', desc: '开放 IMAP、POP3 与 SMTP 提交端口，Outlook、Thunderbird、Apple Mail 都能直接连。' },
        { title: '反垃圾与可达性', desc: 'rspamd 扫描加隔离区，出站 DKIM 签名与收件人预检，一起守住收发两端。' },
      ],
    },

    individuals: {
      eyebrow: '个人邮箱',
      title: '日常收发，顺手好用',
      sub: '富文本撰写、附件、草稿、星标与多层文件夹，加上收信规则和邮件清理工具，让收件箱保持干净。',
      bullets: [
        '多邮箱管理：一个账号，多个邮箱地址',
        '网页端收发：富文本编辑器、附件、草稿、已发送、星标、多文件夹',
        '收信规则：自动分拣、自动转发、自动标记',
        '联系人管理：常用联系人集中维护',
        '邮件清理：批量清理、待清理预览、彻底粉碎',
        '邮箱共享与转让：授权他人协作，或直接移交所有权',
      ],
    },

    business: {
      eyebrow: '企业邮箱',
      domainExample: 'yourcompany.com',
      title: '把域名变成企业邮局',
      sub: '一键生成并校验 MX / SPF / DKIM / DMARC 记录，配好组织成员与配额，再用发信日志与速率限制守住可达性。',
      bullets: [
        '自有域名企业邮局，员工用公司域名收发',
        '引导式 DNS 配置，MX / SPF / DKIM / DMARC 一键生成并校验',
        'DNS 健康检查，配置漂移及时发现',
        '组织成员管理、邮箱配额与组织管理员',
        '发信通道与中转、发信日志、速率限制',
        '管理后台统一管理用户、域名、套餐、订单与系统设置',
      ],
    },

    protocols: {
      eyebrow: '标准协议',
      title: '不锁定你的邮件客户端',
      sub: '草丛 Mail 使用标准邮件协议。喜欢网页端就用网页端，喜欢桌面客户端就照常连接。',
      items: [
        { name: 'IMAP', ports: '143 / 993', desc: '多设备同步收件箱与文件夹状态。' },
        { name: 'POP3', ports: '110 / 995', desc: '把邮件下载到本地保存。' },
        { name: 'SMTP 提交', ports: '587', desc: '从任意客户端或脚本发信。' },
      ],
      clientsTitle: '已验证可用的客户端',
      clients: ['Microsoft Outlook', 'Mozilla Thunderbird', 'Apple Mail', '手机自带邮件客户端'],
      noteTitle: '客户端用专用密码登录，不是账号主密码',
      note: '客户端登录使用专用密码，不必把账号主密码交给第三方软件。具体服务器地址可在邮箱设置页查看。',
    },

    security: {
      eyebrow: '安全与反滥用',
      title: '把该做的事情做扎实',
      sub: '传输加密、身份认证、垃圾邮件拦截与账号防护，每一项都是可以核验的工程细节。',
      items: [
        { title: '全链路 TLS', desc: 'SMTP STARTTLS、IMAPS、POP3S 与 HTTPS，传输过程始终加密。' },
        { title: 'rspamd 反垃圾与隔离区', desc: '可疑邮件进入隔离区，你可以查看详情并自行放行。' },
        { title: '出站认证', desc: '出站 DKIM 签名，配合 SPF 与 DMARC 对齐，让收件方相信你的域名。' },
        { title: '账号防护', desc: '两步验证（TOTP）、登录审计、登录限流与会话令牌管理。' },
      ],
      commitmentTitle: '每一项都能核验',
      commitmentBody: '传输链路全程加密：SMTP STARTTLS、IMAPS、POP3S 与 HTTPS。入站邮件由 rspamd 评分并进入可自行放行的隔离区，出站邮件统一 DKIM 签名并与 SPF、DMARC 对齐。账号层面提供两步验证、登录审计、登录限流与会话令牌管理，状态都能在后台直接查看。',
    },

    grid: {
      title: '邮箱里的全部能力',
      sub: '多邮箱、撰写、整理、共享与账号安全，都在同一个界面里。',
      items: [
        { title: '多邮箱管理', desc: '一个账号下开多个邮箱地址，按项目或身份分开使用。' },
        { title: '富文本撰写', desc: '格式化正文、插入链接与附件，草稿自动留存。' },
        { title: '多文件夹与星标', desc: '自建文件夹层级，重要邮件加星置顶。' },
        { title: '收信规则', desc: '按条件自动分拣、转发或打标记。' },
        { title: '联系人管理', desc: '维护常用联系人，撰写时快速选取。' },
        { title: '邮件清理', desc: '批量清理、待清理预览，确认后彻底粉碎。' },
        { title: '邮箱共享', desc: '把邮箱授权给同事协作处理。' },
        { title: '邮箱转让', desc: '双方确认即完成所有权移交。' },
        { title: '数据统计', desc: '收发量与存储用量一目了然。' },
        { title: 'Telegram 通知', desc: '新邮件到达时推送到 Telegram。' },
        { title: '两步验证', desc: 'TOTP 动态验证码保护登录。' },
        { title: '登录审计', desc: '记录登录时间、来源与设备信息。' },
      ],
    },

    faq: {
      title: '常见问题',
      sub: '还有疑问？文档里有更详细的说明。',
      items: [
        { q: '我可以用自己的域名吗？', a: '可以。企业邮箱支持自有域名，后台会生成 MX、SPF、DKIM、DMARC 记录并帮你校验，配置完成后还会持续做 DNS 健康检查。' },
        { q: '邮件传输是加密的吗？', a: '是。与其他邮件服务器交换邮件时协商 SMTP STARTTLS，客户端收信走 IMAPS（993）与 POP3S（995），网页端与 API 全程 HTTPS，登录凭据不会以明文经过网络。' },
        { q: '能继续用 Outlook 或 Thunderbird 吗？', a: '能。IMAP（143 / 993）、POP3（110 / 995）与 SMTP 提交（587）都是开放的，客户端登录时使用专用密码即可。' },
        { q: '垃圾邮件怎么处理？', a: '入站邮件经过 rspamd 扫描，被拦截的邮件进入隔离区。你可以在隔离区查看被拦截的邮件，确认无误后放行。' },
        { q: '一个账号能开几个邮箱？', a: '一个账号可以管理多个邮箱地址，具体数量取决于所选方案，详见价格页面。' },
        { q: '邮箱可以转给别人吗？', a: '可以。发起方选好接收方发起转让，接收方确认后邮箱立即归对方所有，全程有记录；也可以只做邮箱共享，把协作权限授予他人而不转移所有权。' },
      ],
    },

    cta: {
      title: '现在就开一个邮箱',
      sub: '个人用户可以免费开始；需要自有域名企业邮局的团队，注册后在控制台创建组织、购买企业套餐即可，全程自助。',
    },
  },

  features: {
    hero: {
      eyebrow: '个人邮箱',
      title: '完整的个人邮箱功能清单',
      sub: '从撰写、整理到清理与安全，逐项列清楚。',
    },
    groups: [
      {
        title: '收发与撰写',
        desc: '网页端就能完成日常全部工作。',
        items: [
          { title: '富文本编辑器', desc: '加粗、列表、链接等常用格式，写正式邮件不将就。' },
          { title: '附件收发', desc: '直接上传附件，收到的附件可在网页端查看与下载。' },
          { title: '草稿自动留存', desc: '写到一半可以随时离开，草稿留在草稿箱里。' },
          { title: '已发送与星标', desc: '发出的邮件完整归档，重要邮件加星快速回看。' },
        ],
      },
      {
        title: '整理与自动化',
        desc: '规则替你分拣，收件箱不再堆积。',
        items: [
          { title: '多层文件夹', desc: '按项目、客户或身份自建文件夹层级。' },
          { title: '收信规则', desc: '按发件人、主题等条件自动分拣、转发或打标记。' },
          { title: '联系人管理', desc: '集中维护常用联系人，撰写时快速选取。' },
          { title: '邮件清理', desc: '批量清理旧邮件，先看待清理预览，确认后彻底粉碎。' },
        ],
      },
      {
        title: '多邮箱与协作',
        desc: '一个账号，管好所有身份。',
        items: [
          { title: '多邮箱管理', desc: '在同一账号下开多个邮箱地址，分开工作与生活。' },
          { title: '邮箱共享', desc: '把某个邮箱授权给他人共同处理，适合客服或团队信箱。' },
          { title: '邮箱转让', desc: '双方确认即移交所有权，转让过程可追溯。' },
          { title: '数据统计', desc: '查看收发量与存储用量，掌握邮箱使用情况。' },
        ],
      },
      {
        title: '客户端与协议',
        desc: '你的邮件，你的客户端。',
        items: [
          { title: 'IMAP 143 / 993', desc: '多设备同步收件箱与文件夹状态。' },
          { title: 'POP3 110 / 995', desc: '把邮件下载到本地长期保存。' },
          { title: 'SMTP 提交 587', desc: '从桌面客户端或脚本发信。' },
          { title: '客户端专用密码', desc: '为每个客户端单独生成密码，可独立吊销。' },
        ],
      },
      {
        title: '通知与提醒',
        desc: '重要邮件不用一直盯着网页。',
        items: [
          { title: 'Telegram 通知', desc: '把新邮件提醒推送到 Telegram。' },
          { title: '用量提示', desc: '结合数据统计了解收发量与用量变化。' },
        ],
      },
      {
        title: '账号安全',
        desc: '保护邮箱本身，和保护邮件一样重要。',
        items: [
          { title: '两步验证（TOTP）', desc: '使用任意 TOTP 验证器生成动态验证码。' },
          { title: '登录审计', desc: '查看历史登录记录，包括时间与来源。' },
          { title: '会话与令牌管理', desc: '查看并吊销已登录会话与访问令牌。' },
        ],
      },
    ],
    cta: {
      title: '开一个邮箱试试',
      sub: '免费方案即可体验网页端收发、多文件夹与客户端接入。',
    },
  },

  business: {
    hero: {
      eyebrow: '企业邮箱',
      title: '用自己的域名，建自己的邮局',
      sub: '域名接入、成员与配额、发信可达性、管理后台，企业邮局需要的四件事，草丛 Mail 都提供成体系的工具。',
    },
    pillars: {
      title: '四个核心能力',
      items: [
        { title: '自有域名', desc: '把 yourcompany.com 接入草丛 Mail，全员使用公司域名收发邮件。' },
        { title: '组织与配额', desc: '添加组织成员、设置邮箱配额、指定组织管理员分担日常管理。' },
        { title: '发信可达性', desc: '发信通道与中转、发信日志与速率限制，配合 DKIM 签名和收件人预检提升投递率。' },
        { title: '管理后台', desc: '用户、域名、套餐、订单与系统设置集中在一个控制台里。' },
      ],
    },
    dns: {
      eyebrow: 'DNS 接入',
      title: '记录一键生成，配置自动校验',
      sub: '不用自己拼字符串。草丛 Mail 生成需要的记录内容，你复制到 DNS 服务商，再回来点校验。',
      steps: [
        { title: '添加域名', desc: '在后台填入要接入的域名，系统生成所需记录。' },
        { title: '生成 MX / SPF / DKIM / DMARC', desc: '收信路由与发信认证需要的记录一次给全。' },
        { title: '一键校验', desc: '点击校验，逐条检查记录是否已经生效。' },
        { title: '持续健康检查', desc: 'DNS 健康检查持续跟踪配置，出现漂移及时提示。' },
      ],
      recordsTitle: '会用到的记录类型',
      records: [
        { type: 'MX', desc: '把域名的收信流量指向草丛 Mail。' },
        { type: 'SPF', desc: '声明哪些服务器可以代表你的域名发信。' },
        { type: 'DKIM', desc: '发布公钥，供收件方校验出站签名。' },
        { type: 'DMARC', desc: '声明认证失败时的处理策略与报告地址。' },
      ],
    },
    org: {
      eyebrow: '组织管理',
      title: '成员、配额与权限',
      sub: '组织规模变化时，邮箱的增删改不该成为负担。',
      items: [
        { title: '成员管理', desc: '为组织添加或移除成员，分配对应的邮箱。' },
        { title: '邮箱配额', desc: '按组织设置邮箱数量与用量配额。' },
        { title: '组织管理员', desc: '指定管理员协助处理日常账号事务。' },
        { title: '共享信箱', desc: '通过邮箱共享让多人共同处理同一个信箱。' },
      ],
    },
    deliverability: {
      eyebrow: '可达性',
      title: '发得出去，才算发出去',
      sub: '发信声誉一旦受损很难恢复，所以我们在发送前后都设了关卡。',
      items: [
        { title: '发信通道与中转', desc: '配置发信通道与中转，按需要分流出站流量。' },
        { title: '发信日志', desc: '每封出站邮件都有记录，排查投递问题有依据。' },
        { title: '速率限制', desc: '限制发送速率，避免异常流量拖垮域名声誉。' },
        { title: '收件人预检', desc: '拒绝无 MX 记录与一次性域名，减少无效投递与退信。' },
      ],
    },
    admin: {
      eyebrow: '管理后台',
      title: '一个控制台，管住全部',
      sub: '面向管理员的集中视图。',
      items: [
        { title: '用户管理', desc: '查看与管理平台用户及其邮箱。' },
        { title: '域名管理', desc: '管理已接入的域名与其 DNS 状态。' },
        { title: '套餐与订单', desc: '维护套餐配置，查看订单记录。' },
        { title: '系统设置', desc: '调整平台级配置与运行参数。' },
      ],
    },
    cta: {
      title: '为团队接入自有域名',
      sub: '把域名、成员和配额告诉我们，我们一起把企业邮局配起来。',
    },
  },

  security: {
    hero: {
      eyebrow: '安全与反滥用',
      title: '安全能力，逐项可核验',
      sub: '下面每一项安全机制，都对应控制台里可调的设置或可查的记录。',
    },
    commitment: {
      title: '我们提供的安全能力',
      body: '传输层加密、严格的身份认证与访问控制、rspamd 垃圾邮件拦截与隔离区、出站 DKIM 签名与 SPF / DMARC 对齐，以及完整的登录与操作审计记录。下面按类别展开每一项的具体实现。',
    },
    groups: [
      {
        title: '传输加密',
        desc: '邮件与登录凭据在网络上传输时始终加密。',
        items: [
          { title: 'SMTP STARTTLS', desc: '与其他邮件服务器交换邮件时协商 TLS。' },
          { title: 'IMAPS / POP3S', desc: '客户端收信走 993 / 995 加密端口。' },
          { title: 'HTTPS', desc: '网页端与 API 全程 HTTPS。' },
        ],
      },
      {
        title: '入站防护',
        desc: '拦下垃圾邮件，同时把判断权留给你。',
        items: [
          { title: 'rspamd 扫描', desc: '入站邮件经过 rspamd 反垃圾引擎评分与判定。' },
          { title: '隔离区', desc: '被拦截的邮件进入隔离区，可查看详情并自行放行。' },
          { title: '黑名单', desc: '按发件人或域名维护黑名单，直接拒收。' },
        ],
      },
      {
        title: '出站认证与声誉',
        desc: '让收件方相信你的域名，也保护你的发信声誉。',
        items: [
          { title: 'DKIM 签名', desc: '出站邮件统一签名，收件方可校验来源未被篡改。' },
          { title: 'SPF / DMARC 对齐', desc: '发信身份与 SPF、DMARC 策略保持一致。' },
          { title: '收件人预检', desc: '发送前检查收件域，拒绝无 MX 记录与一次性域名。' },
          { title: '速率限制', desc: '限制出站速率，避免异常发信影响域名声誉。' },
        ],
      },
      {
        title: '账号与访问控制',
        desc: '账号本身是第一道门。',
        items: [
          { title: '两步验证（TOTP）', desc: '登录时校验动态验证码。' },
          { title: '登录限流', desc: '对异常登录尝试限速，降低撞库风险。' },
          { title: '会话与令牌管理', desc: '查看并吊销会话、访问令牌与客户端专用密码。' },
          { title: '登录审计', desc: '保留登录记录，异常访问可追溯。' },
        ],
      },
    ],
    cta: {
      title: '想看更细的实现细节？',
      sub: '文档里有协议端口、DNS 记录与反垃圾策略的完整说明。',
    },
  },

  pricing: {
    hero: {
      eyebrow: '价格',
      title: '按需选择方案',
      sub: '个人邮箱可以免费开始；专业版按年面向单个账号计费，企业版按组织计费。',
    },
    freePrice: '¥0',
    perMonth: '/ 月',
    perYear: '/ 年',
    perDays: '/ {n} 天',
    pointsPrice: '{n} 能量',
    fromPrice: '{n} 起',
    orPoints: '或 {n} 能量',
    unitMailboxes: '{n} 个',
    unitStorageGB: '{n} GB',
    unitStorageMB: '{n} MB',
    unitPerDay: '{n} 封 / 天',
    mostPopular: '最受欢迎',
    tableTitle: '方案对比',
    tableSub: '同一套邮箱内核，差别在配额与企业能力。',
    featureColumn: '功能',
    included: '包含',
    notIncluded: '不包含',
    faq: {
      title: '价格相关问题',
      items: [
        { q: '免费方案会一直免费吗？', a: '会。免费方案面向个人用户长期提供，邮箱数、存储与发信配额见上方对比表。' },
        { q: '专业版和企业版怎么计费？', a: '两档都按年计费。专业版面向单个账号；企业版按组织购买，包含该组织的域名与成员邮箱额度。' },
        { q: '企业版和个人版的核心差别是什么？', a: '企业版增加自有域名邮局、组织成员与配额管理、组织管理员、发信通道与日志等面向组织的能力。' },
        { q: '可以先用免费版再升级吗？', a: '可以。账号与邮箱数据保留，升级后配额与企业能力随方案生效。' },
        { q: '支持哪些付款方式？', a: '支持支付宝 / 微信（人民币）、USDT 等加密货币，也可以用 NodeLoc 能量积分抵扣。' },
      ],
    },
    cta: {
      title: '不确定选哪个？',
      sub: '先用免费版跑一段时间，随时在控制台升级到专业版或企业版，配额立即生效，不用等人工审批。',
    },
  },

  developers: {
    hero: {
      eyebrow: '开发者',
      title: '标准协议加 REST API',
      sub: '既能用 IMAP / POP3 / SMTP 接任何客户端与脚本，也能用 REST API 与 API 密钥做自动化。',
    },
    api: {
      eyebrow: 'REST API',
      title: 'API 密钥驱动的自动化',
      sub: '创建 API 密钥，用它调用 REST API 完成自动化流程。密钥可以单独吊销，不影响账号登录凭据。',
      items: [
        { title: 'REST API', desc: '通过 HTTP 接口访问平台能力，便于集成到已有系统。' },
        { title: 'API 密钥', desc: '为不同用途创建独立密钥，随时吊销。' },
        { title: '客户端专用密码', desc: '给邮件客户端与自动化脚本单独的协议登录凭据。' },
      ],
      sampleTitle: '请求示例',
      sampleNote: '示例仅示意请求形式，完整接口列表、路径与参数请查阅文档。',
      sample: [
        '# 用 API 密钥调用 REST 接口（路径见文档）',
        'curl -H "Authorization: Bearer $CAOCONG_MAIL_API_KEY" \\',
        '     -H "Accept: application/json" \\',
        '     https://example.com/api/...',
      ],
    },
    protocols: {
      eyebrow: '协议',
      title: '协议与端口',
      sub: '标准端口，标准行为，不需要专有 SDK。',
      headers: { protocol: '协议', port: '端口', encryption: '加密', usage: '用途' },
      rows: [
        { protocol: 'IMAP', port: '993', encryption: 'TLS', usage: '多设备同步收信（推荐）' },
        { protocol: 'IMAP', port: '143', encryption: 'STARTTLS', usage: '兼容旧客户端的收信端口' },
        { protocol: 'POP3', port: '995', encryption: 'TLS', usage: '下载到本地保存（推荐）' },
        { protocol: 'POP3', port: '110', encryption: 'STARTTLS', usage: '兼容旧客户端的下载端口' },
        { protocol: 'SMTP', port: '587', encryption: 'STARTTLS', usage: '客户端与脚本提交发信' },
      ],
      hostNote: '服务器地址会在邮箱设置页与文档中给出，请以那里的值为准。',
    },
    automation: {
      title: '常见用法',
      items: [
        { title: '系统通知发信', desc: '用 SMTP 提交端口从应用或定时任务发出通知邮件。' },
        { title: '归档与备份', desc: '用 IMAP 或 POP3 把邮件同步到自有归档系统。' },
        { title: '流程集成', desc: '结合收信规则与 REST API，把邮件接入内部工作流。' },
      ],
    },
    cta: {
      title: '从文档开始',
      sub: '协议配置、DNS 记录与 API 使用说明都在文档里。',
    },
  },

  legal: {
    lastUpdated: '最后更新',
	lastUpdatedValue: '2026 年 9 月 6 日',
    terms: {
      title: '服务条款',
      intro: '使用草丛 Mail 即表示你同意以下条款。若你代表组织使用服务，你确认自己有权代表该组织接受这些条款。',
      sections: [
        { title: '1. 服务内容', body: '草丛 Mail 提供个人邮箱、企业组织、自有域名、标准邮件协议、网页端、规则、共享、附件和管理功能。具体功能、配额、保留期限与可用性以控制台和当前套餐页面显示为准。' },
        { title: '2. 账号与安全', body: '你应提供真实可用的找回邮箱，妥善保管密码、应用专用密码和二步验证信息，并对账号下的操作负责。发现未经授权的访问时，应立即修改密码、撤销会话并通过工单联系我们。' },
        { title: '3. 可接受使用', body: '不得发送垃圾邮件、钓鱼邮件、恶意软件或违法内容，不得撞库、批量注册、规避人机验证、速率限制或配额，也不得干扰系统和其他用户。我们可限制投递、暂停账号、隔离邮件或删除造成安全风险的内容。' },
        { title: '4. 邮件投递与内容', body: '互联网邮件投递受收件方策略、DNS、信誉和网络状态影响，我们不保证每封邮件必达。你保留自己内容的权利，并授权我们仅为存储、投递、反垃圾、安全扫描、备份和故障排查处理这些内容。' },
        { title: '5. 套餐、付款与退款', body: '价格、周期、配额和到期时间以购买时页面与订单为准。除法律另有强制规定或页面明确承诺外，已经开始的服务周期不自动退款。套餐到期后可能进入宽限和只读阶段，随后按公布的保留策略清理。' },
        { title: '6. 暂停与终止', body: '你可停止使用并删除账号或数据。发生严重滥用、安全风险、欠费或法律要求时，我们可立即暂停相关功能；在可行情况下会通过站内通知、账号邮箱或工单说明原因和恢复方式。' },
        { title: '7. 可用性与责任', body: '我们会采取合理措施维护服务，但维护、网络故障、上游服务和不可抗力可能导致中断。在适用法律允许范围内，对间接损失、利润损失或数据丢失不承担责任；你应对重要邮件另行备份。' },
        { title: '8. 变更与联系', body: '重大条款变更会在网站或控制台公告，并标明生效日期。继续使用服务表示接受更新后的条款。对条款有疑问，请登录控制台提交工单。' },
      ],
    },
    privacy: {
      title: '隐私政策',
      intro: '本政策说明草丛 Mail 为提供和保护邮件服务而处理哪些数据、如何使用以及你可以如何管理这些数据。',
      sections: [
        { title: '1. 我们处理的数据', body: '包括账号名称、找回邮箱、第三方登录标识、组织资料、订单记录；邮件正文、邮件头、地址、附件和投递状态；登录 IP、设备信息、安全审计、反垃圾结果以及你主动提交的工单内容。密码以不可逆哈希保存，二步验证密钥和敏感通道凭据按系统安全机制存储。' },
        { title: '2. 使用目的', body: '这些数据用于创建和验证账号、收发与同步邮件、执行规则和共享、计费与配额、拦截垃圾邮件和攻击、调查故障、发送服务通知以及遵守适用法律。我们不会出售你的个人数据。' },
        { title: '3. 第三方服务', body: '在你启用相应功能时，数据可能传给 NodeLoc 等登录或支付提供方、Cloudflare Turnstile、Telegram 通知、对象存储和邮件投递服务。第三方按其自身政策处理收到的数据；控制台会显示可配置的集成。' },
        { title: '4. 保存与删除', body: '数据在提供服务和满足安全、账务或法律义务所需期间保存。邮件遵循控制台显示的清理日期、永久保留选择和套餐保留规则；删除、彻底删除或账号清理后，数据会从在线系统移除，备份副本可能在有限轮换周期内保留。' },
        { title: '5. 安全措施', body: '我们使用访问控制、加密传输、敏感配置保护、会话撤销、速率限制、审计日志和反垃圾扫描。没有系统能保证绝对安全；请启用二步验证并使用独立强密码。' },
        { title: '6. 你的选择与权利', body: '你可在控制台查看和更正账号资料、导出邮箱、删除邮件、撤销共享和第三方绑定，并可提交工单请求访问、更正或删除相关个人数据。部分账务、安全记录可能依法继续保存。' },
        { title: '7. 跨境与未成年人', body: '服务基础设施和第三方提供方可能位于不同地区。你应确认所在地区允许使用本服务。未达到当地数字服务同意年龄的用户，应在监护人同意和监督下使用。' },
        { title: '8. 联系与更新', body: '隐私政策更新会在本页标注日期，重大变化会通过网站或控制台提示。隐私问题和权利请求请登录控制台提交工单，以便核验身份并留存处理记录。' },
      ],
    },
  },

  voucher: {
    hero: {
      eyebrow: '兑换码',
      title: '兑换你的兑换码',
      sub: '输入收到的兑换码，为你的账号开通 Pro 套餐。',
    },
    form: {
      label: '兑换码',
      placeholder: '例如 CAOCONG-PRO-2026',
      submit: '立即兑换',
      submitting: '兑换中…',
      note: '每个兑换码每个账号只能使用一次。',
      genericError: '兑换失败，请重试。',
    },
    success: {
      title: '兑换成功',
      body: '你的账号已获得 {plan}，有效期 {days} 天，已立即生效。',
    },
    guest: {
      title: '请先登录再兑换',
      body: '兑换码与你的账号绑定，请先登录（或免费注册），然后回到此页面输入兑换码。',
    },
  },

  notFound: {
    code: '404',
    title: '这个页面不存在',
    sub: '链接可能已经失效，或者地址输入有误。',
  },

  footer: {
    tagline: '企业邮箱与个人邮箱：标准协议、自有域名、可核验的反滥用能力。',
    columns: {
      product: '产品',
      business: '企业',
      resources: '资源',
      legal: '法律',
    },
    links: {
      features: '个人邮箱功能',
      pricing: '价格方案',
      security: '安全与反滥用',
      developers: '开发者',
      business: '企业邮箱',
      customDomain: '自有域名接入',
      deliverability: '发信可达性',
      adminConsole: '管理后台',
      signIn: '登录',
      register: '注册',
      protocols: '协议与端口',
      terms: '服务条款',
      privacy: '隐私政策',
      support: '提交工单',
    },
    languageTitle: '语言',
    copyright: '© 2026 草丛 Mail',
  },
}
