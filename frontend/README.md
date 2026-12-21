# CaoCong Mail Webmail 前端

Vue 3 + Vite 单页应用，通过 `APP_BASE_PATH=/app` 挂在站点 `/app/` 路径下，与营销站（根路径）和 API（`/api`）同域，登录 Cookie 通用。

## 技术栈

| 依赖 | 用途 |
| --- | --- |
| Vue 3 (`<script setup>`) | UI 框架 |
| Vite 8 | 构建工具 |
| Vue Router 4 | 路由（`createWebHistory`，base `/app/`） |
| Pinia 3 | 状态管理 |
| Tailwind CSS 3 + Typography | 样式 |
| @vueuse/core | 组合式工具 |
| axios | API 调用（`src/api/index.js` 统一封装） |
| @tiptap/* | 富文本编辑器（写邮件） |
| dompurify + marked | HTML 邮件渲染与净化 |
| qrcode | 二维码生成（TOTP 绑定） |

## 命令

```bash
npm install
npm run dev       # 开发服务器 http://127.0.0.1:5173（代理 /api 到 localhost:8080）
npm run build     # 生产构建到 dist/
npm run preview   # 预览构建产物
```

## 项目布局

```
frontend/
├── vite.config.js          base: '/app/'，@ → src/，dev proxy /api → :8080
├── Dockerfile              多阶段 node 构建 → nginx:alpine
├── nginx.conf              SPA fallback + /api 反代到 backend:8080
├── index.html
└── src/
    ├── main.js             应用入口
    ├── App.vue             根组件（全局 layout 选择 + 品牌初始化）
    ├── style.css           Tailwind 基础样式
    ├── router/
    │   └── index.js        路由表（requiresAuth 守卫 + onboarding 引导）
    ├── api/
    │   └── index.js        统一 axios 实例 + 所有 API 调用封装
    ├── stores/
    │   ├── user.js         用户信息、登录/登出
    │   ├── branding.js     品牌（平台 vs 企业自有 Logo/名称）
    │   ├── notifications.js 通知未读数（60s 轮询）
    │   └── ui.js           全局 UI 状态（搜索、撰写面板等）
    ├── layouts/
    │   ├── MainLayout.vue  主布局（侧边栏 + 邮件列表 + 详情 + 撰写）
    │   └── AdminLayout.vue 管理后台布局
    ├── components/
    │   ├── BrandMark.vue   左上角 Logo（支持 externalLink 跳转站外）
    │   ├── AuthShell.vue   登录/注册/重置密码的外壳
    │   ├── OAuthButtons.vue  第三方登录按钮（NodeLoc / Google / GitHub）
    │   ├── NotificationBell.vue  通知铃铛 + 下拉列表
    │   ├── ComposeModal.vue     写邮件弹窗（富文本编辑器）
    │   ├── TelegramLoginButton.vue  Telegram 登录
    │   └── ...
    ├── views/              每个路由一个视图组件
    │   ├── InboxView.vue         收件箱（邮件列表 + 详情 + 自动刷新）
    │   ├── LoginView.vue         登录
    │   ├── RegisterView.vue      注册
    │   ├── PlanView.vue          我的套餐
    │   ├── BillingView.vue       订单与账单
    │   ├── CheckoutView.vue      结算页
    │   ├── OrganizationsView.vue  企业管理
    │   ├── NotificationsView.vue  通知列表
    │   ├── SettingsView.vue      设置（多 tab）
    │   ├── TransferView.vue      邮箱转让
    │   ├── DeveloperView.vue     API 密钥管理
    │   ├── MailboxesView.vue     邮箱管理
    │   └── admin/                管理后台视图
    │       ├── DashboardView.vue
    │       ├── PlansView.vue     套餐管理
    │       ├── AnnouncementsView.vue  公告管理
    │       ├── UsersView.vue
    │       └── ...
    ├── composables/        组合式函数
    └── utils/
        └── appUrl.js       publicAsset() — 拼接 APP_BASE_PATH 前缀
```

## 关键设计

### 路由与 base 路径

`vite.config.js` 设 `base: '/app/'`，Vue Router 使用 `createWebHistory()` 自动读取 base。所有静态资源通过 `publicAsset()`（`utils/appUrl.js`）拼接 `APP_BASE_PATH` 前缀。

`BrandMark` 组件支持 `externalLink` prop：设为 `/` 时渲染 `<a href="/">` 跳转到站点根域名（营销站），而非 `RouterLink`（后者会导航到 `/app/`）。

### 认证

登录响应由后端设置 HttpOnly Cookie（`access_token` + `refresh_token`），请求自动携带。axios 实例在 401 时自动尝试刷新 token。

匿名访客的会话状态通过 `/api/v1/public/session`（公开路由，始终 200）获取，避免营销站首页 401 报错。

### 收件箱自动刷新

每 30 秒执行软刷新（`refresh()`）：
- 无变化时签名比对（`id:isRead:isFlagged`）相同 → 不动 DOM
- 有新邮件时通过 `mergeFirstPage()` 插入到列表顶部，已有条目顺次下移
- 不显示骨架图，不清空列表，保留滚动位置和勾选状态

### 品牌

`stores/branding.js` 根据当前访问域名决定显示平台品牌还是企业自有品牌。企业通过自有已验证域名访问时，`/api/v1/public/branding` 返回企业的 Logo 和名称。

### 通知

`stores/notifications.js` 每 60 秒轮询 `/api/v1/notifications`。`NotificationBell.vue` 在 `MainLayout` 顶部显示铃铛图标和未读数。

### Tailwind

Tailwind CSS 3 + `@tailwindcss/typography`。深色模式通过 `.dark` class 切换（非 `prefers-color-scheme`）。颜色变量定义在 `tailwind.config.js` 的 `extend.colors` 中。
