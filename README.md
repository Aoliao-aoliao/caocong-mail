# CaoCong Mail

> 本项目由 [Aoliao-aoliao](https://github.com/Aoliao-aoliao) 开发，**免费开源，禁止出售源码**。如果你是花钱买到的这套代码，说明你被骗了。
>
> 本项目**不再维护**：不接受 Issue 和 PR，不提供技术支持。代码开源供自行部署和学习参考。

自托管邮箱系统，包含 Web 邮箱、后台管理、第三方登录（NodeLoc / Google / GitHub）、SMTP/IMAP/POP3 客户端协议、多域名管理、三档套餐与在线支付、企业邮局与品牌定制。

## 界面预览

![首页](assets/screenshots/home.jpg)

| 价格方案 | 企业邮局 |
|---|---|
| ![价格方案](assets/screenshots/pricing.jpg) | ![企业邮局](assets/screenshots/business.jpg) |

<p align="center"><img src="assets/screenshots/login.jpg" alt="登录页" width="480"></p>

## 项目结构

```text
.
├── backend/              # Go 后端、API、SMTP/IMAP/POP3、数据库迁移（至 066）
├── frontend/             # Vue 3 + Vite Webmail 前端（挂在 /app 下）
├── website/              # 营销站 SPA（Vue 3 + Vite + Tailwind，站点根路径）
├── deploy/               # Nginx + Rspamd 配置
├── scripts/              # 安装与部署脚本
├── docker-compose.yml    # 7 容器编排（db / redis / rspamd / backend / frontend / website / nginx）
└── .env.example          # 生产环境配置模板
```

## 同域架构

三个前端共用一个域名，登录 Cookie 通用：

```text
https://your-domain.com/            营销站（website 容器）
https://your-domain.com/app/        Webmail 前端（frontend 容器，APP_BASE_PATH=/app）
https://your-domain.com/api/v1/...  API 与支付回调（backend 容器）
```

如果不需要营销站、想让前端直接占用根路径，把 `APP_BASE_PATH` 置空，并同步修改
`frontend/vite.config.js` 的 `base`、`frontend/nginx.conf` 与 `deploy/nginx.conf`。

## 安装

先下载并检查安装脚本，再以 root 执行。不要把网络下载内容直接通过管道交给 shell：

```bash
curl -fL --proto '=https' \
  -o caocongmail-install.sh \
  https://raw.githubusercontent.com/Aoliao-aoliao/caocong-mail/main/scripts/install.sh
less caocongmail-install.sh
sudo bash caocongmail-install.sh
rm -f caocongmail-install.sh
```

自定义安装目录时，在最后一条执行命令前设置 `INSTALL_DIR=/srv/caocongmail`（默认 `/opt/caocongmail`）。服务器需要预先从可信软件源安装 Docker Engine、Compose 插件和 Git。

安装后修改配置：

```bash
nano /opt/caocongmail/.env
cd /opt/caocongmail
./scripts/deploy.sh
```

首次创建管理员（密码不会写入命令历史）：

```bash
read -r -s -p "New administrator password: " ADMIN_PASSWORD; echo
export ADMIN_PASSWORD
docker compose exec -e ADMIN_PASSWORD backend /app/seed
unset ADMIN_PASSWORD
```

默认管理员用户名：`admin`

## 手动部署

不用安装脚本时，可以手动部署：

```bash
cp .env.example .env
SENDCHANNEL_KEK_HEX="$(openssl rand -hex 32)"
sed -i "s/^SENDCHANNEL_KEK_HEX=.*/SENDCHANNEL_KEK_HEX=$SENDCHANNEL_KEK_HEX/" .env
unset SENDCHANNEL_KEK_HEX
nano .env
chmod +x scripts/deploy.sh
./scripts/deploy.sh
```

`scripts/deploy.sh` 只部署当前已经检查过的工作树，不会自动从远程仓库拉取代码。更新时先单独执行 `git fetch`、检查提交和差异，再快进到准备部署的提交。

说明：

- `ADMIN_PASSWORD` 仅在第一次创建 `admin` 时使用。密码至少 12 个字符，且必须包含小写字母、大写字母、数字、符号中的至少三类。
- 如果 `admin` 已存在，执行 seed 会原样保留账号、密码和启用状态，不会重置或重新激活管理员。
- `SENDCHANNEL_KEK_HEX` 必须是 32 个随机字节对应的 64 位十六进制值。生成后请安全备份并保持不变，否则已加密的 SMTP、存储、TLS、支付和个人图床密钥将无法解密。
- `.env` 不要提交到 Git 仓库。

## 必填配置

```env
JWT_SECRET=change-this-to-a-long-random-secret
POSTGRES_PASSWORD=your-strong-password
SENDCHANNEL_KEK_HEX=64-hexadecimal-characters-generated-by-openssl
FRONTEND_URL=https://your-domain.com
APP_BASE_PATH=/app
MAIL_SERVER_HOSTNAME=mail.your-domain.com
WEB_BIND=127.0.0.1:18080
SMTP_DOMAIN=your-domain.com
```

`FRONTEND_URL` 只填站点根地址（不带路径）。

`WEB_BIND` 建议：

- 使用宝塔、1Panel、Nginx 反向代理：`WEB_BIND=127.0.0.1:18080`
- 直接让 Docker 暴露 Web：`WEB_BIND=80`

## 宝塔反向代理

推荐保持 `WEB_BIND=127.0.0.1:18080`，宝塔网站反向代理目标设为 `http://127.0.0.1:18080`，然后在宝塔给网站申请 SSL 并开启强制 HTTPS。

外层 Nginx 必须**覆盖**客户端传入的代理头，不要使用会保留任意前缀的 `$proxy_add_x_forwarded_for`：

```nginx
proxy_set_header X-Real-IP $remote_addr;
proxy_set_header X-Forwarded-For $remote_addr;
proxy_set_header X-Forwarded-Proto $scheme;
```

项目内层 Nginx 只从可信直连代理接收单个 `X-Real-IP`，验证后覆盖写入后端专用的 `X-CaoCong-Client-IP`。登录、注册、Turnstile 和接口限速均使用这个规范化后的地址；外层不要透传访客自带的 `X-Real-IP` 或 `X-CaoCong-Client-IP`。

使用 Cloudflare 时优先选择 **Full (strict)**。如果必须使用 Flexible，请先在安全组/防火墙中把 Web 源站限制为 [Cloudflare 官方 IP 段](https://www.cloudflare.com/ips/)，让外层 Nginx 只信这些网段的 `CF-Connecting-IP`，并确保 Cloudflare 已强制访客使用 HTTPS。该专用虚拟主机向内层发送：

```nginx
real_ip_header CF-Connecting-IP;
# 为 https://www.cloudflare.com/ips/ 中的每个网段配置 set_real_ip_from。

proxy_set_header X-Real-IP $remote_addr;
proxy_set_header X-Forwarded-For $remote_addr;
proxy_set_header X-Forwarded-Proto https;
```

这样 Cloudflare 到源站的 HTTP 不会形成 HTTPS 重定向循环，公网客户端也不能伪造协议或来源地址。`/health` 保留本机 HTTP 检查，其余直连 HTTP 请求返回 308。

## DNS 示例

以 `example.com` 为例：

```text
A      @       服务器IP          可开代理
A      www     服务器IP          可开代理
A      mail    服务器IP          DNS only
MX     @       mail.example.com  优先级 10
TXT    @       v=spf1 mx ~all
TXT    _dmarc  v=DMARC1; p=quarantine; rua=mailto:admin@example.com
```

邮件相关的 `mail` 记录不要开启 Cloudflare 代理。

## 端口

必须开放：

```text
25    SMTP 收信
587   SMTP Submission 发信
993   IMAPS
995   POP3S
80    Web HTTP，给宝塔/Nginx 申请证书或跳转 HTTPS
443   Web HTTPS
```

不要对公网开放：

```text
5432  PostgreSQL
6379  Redis
8080  后端内部 API
18080 本机反代入口，使用 127.0.0.1 绑定即可
```

## 套餐与支付

三档方案：

```text
免费      不付费，邮箱数量与存储由后台「系统配额等级模板」决定（默认 L0 档）
个人 Pro  个人付费，价格与配额在后台「套餐与支付」里配置，支持人民币或能量
企业      按组织购买，价格与配额同上，额外包含自有域名、成员与自定义品牌
```

后台「套餐与支付」页可配置：

- 个人 / 企业套餐的人民币价格、能量价格、周期与配额（邮箱数、存储、日发信、域名数）。
- 三个支付渠道：NodeLoc 能量、易支付（支付宝 / 微信）、BEpusdt（USDT）。任一渠道未配置时对应支付方式自动隐藏。
- 手动为某个组织或某个用户开通 / 续期订阅（补单、赠送）。

支付回调地址（`FRONTEND_URL` 必须是站点真实外网地址，否则网关无法回调）：

```text
NodeLoc   https://your-domain.com/api/v1/payment/callback
易支付    https://your-domain.com/api/v1/payment/epay/notify
BEpusdt   https://your-domain.com/api/v1/payment/bepusdt/notify
```

个人 Pro 的配额与用户系统配额取较高值（`max(level template, plan)`），配额等级变化不会降低已购买的配额。用户可在「我的套餐」页面自助取消（进入宽限期）或恢复订阅。

## 账号来源、NodeLoc 等级与系统配额

### 系统配额等级

系统通过 `users.level` 保存本站配额档位，配额由后台 `quota_level_templates` 设置决定。这个字段不是 NodeLoc 会员等级：

| 等级 | 标签 | 说明 |
|------|------|------|
| 0 | L0（基础档） | 普通注册与不提供外部等级的 OAuth 默认档位 |
| 1 | L1（进阶档） | 本站系统配额档位 1 |
| 2 | L2（高级档） | 本站系统配额档位 2 |
| 3 | L3（专业档） | 本站系统配额档位 3 |
| 4 | L4（旗舰档） | 本站系统配额档位 4 |

账号注册来源与外部等级分别展示：普通注册用户始终标记为“普通账号”；它后续绑定 NodeLoc 时，会额外显示 NodeLoc 返回的真实 TL0-TL8 等级。NodeLoc 直接登录用户标记为“NodeLoc 账号”。真实外部等级保存在 `oauth_account_bindings.external_level_code`，没有同步到该字段时界面只显示“等级待同步”，不会用 `users.level` 猜测。

### OAuth 登录的等级策略

只有**发布社区信任等级的提供方**（目前仅 NodeLoc）会在登录或绑定时，把外部等级按后台映射转换成系统配额等级。Google、GitHub 等身份提供方**没有等级概念**，因此：

- **注册时**：Google / GitHub 新用户固定使用 `DefaultLocalLevel`（默认 0 = L0），与本地邮箱注册一致。
- **登录时**：不再覆盖用户等级。管理员手动调整的等级不会被 OAuth 登录刷回默认值。
- **防误判**：系统只为 NodeLoc 读取等级，并且只检查已知的等级字段和身份数据容器，不扫描头像 URL、数字 ID、统计数、头衔或徽章等无关内容。Google、GitHub 和管理员新增的其他 OAuth 提供方不会参与 NodeLoc 等级判断，避免错误覆盖本站配额等级。

等级策略由后台 `external_level_policy` 设置项控制（JSON 格式，包含 `default_local_level`、`min_external_level`、`sync_on_login`、`mappings`）。

### 配额解析

`getEffectiveUserQuotaConfig` 的优先级：`override > plan > level 模板 > 全局默认`。

- 个人邮箱：等级模板决定基础配额，Pro 订阅取较高值，管理员 override 最高优先。
- 企业邮箱：按组织订阅套餐决定，个人等级不影响企业邮箱配额。

## 企业邮局

### 组织与成员

- 用户可创建组织（需达到后台配置的最低等级 `org_create_min_level`）。
- 组织管理员邀请成员（按用户名），成员首次登录后激活。
- 一个用户可属于多个组织，邮箱切换器按「个人 / 组织 A / 组织 B」分组。
- 组织管理员可查看本组织所有成员的邮件内容。

### 自带域名

组织管理员添加域名后，系统引导配置 DNS（所有权 TXT、MX、SPF、DKIM、DMARC），验证通过后可在该域名下创建邮箱。定时任务周期复检域名健康状态。

### 企业自定义品牌

组织管理员在「企业邮局 → 品牌」上传 Logo、设置品牌名与主色。成员通过该组织已验证的域名（含其子域名）访问邮箱时，登录页、侧边栏、页面标题与 favicon 显示组织品牌；通过平台域名访问时显示平台品牌。需要组织有生效套餐，并且后台未关闭「允许企业使用自有 Logo」。

### 生命周期

```text
订阅 active → 到期 → grace（7天宽限，只读）→ suspended（停用域名邮箱）→ 30天后数据清理
```

宽限天数（`org_grace_days`，默认 7）和保留天数（`org_retention_days`，默认 30）可在后台配置。

## 通知中心

系统提供两类通知：

- **系统公告**：管理员在后台「通知 → 公告」发布，支持三种投放范围：
  - `all`：所有用户
  - `personal`：仅个人用户（非任何组织成员）
  - `orgs`：指定企业用户（可多选组织）
- **业务通知**：系统自动触发的通知，包括：
  - 邮箱转让的创建 / 接受 / 拒绝 / 取消通知
  - 订阅即将到期提醒（宽限期开始时通知组织管理员）

前端通过铃铛图标显示未读数，每 60 秒轮询 `/api/v1/notifications`。用户可标记已读、全部已读。管理员可管理公告的草稿 / 发布 / 删除。

相关数据库表：`announcements`、`announcement_reads`、`announcement_orgs`（多组织关联）、`notifications`。

## DKIM 签名

出站邮件按域名使用 DKIM 签名（RFC 6376），采用 `c=relaxed/relaxed` 规范化：

- **头部规范化**（§3.4.2）：折叠空白、去除头部名尾空白、合并连续 WSP 为单个 SP。
- **正文体规范化**（§3.4.4）：去除行尾空白、压缩正文中连续空行为单个空行。
- **签名计算**：对 DKIM-Signature 字段的 `b=` 置空后参与哈希，不追加尾随 CRLF。
- **Subject 编码**：使用 Q-encoding（RFC 2047）处理非 ASCII 字符。
- Base64 签名值按 78 字符折叠。

DKIM 密钥按域名生成（迁移 011），选择器默认为 `nodemail`。系统在 DNS 引导中给出 `selector._domainkey` TXT 记录值。

> 注意：邮件正文以 `8bit` 原始 UTF-8 编码发送，未协商 `8BITMIME` 扩展。若目标 MX 不支持 8BITMIME，可能需要转为 quoted-printable。

## 邮箱转让

用户可将自己的邮箱转让给其他用户。转让流程：

1. 发起方创建转让请求 → 系统通知接收方。
2. 接收方接受或拒绝 → 系统通知发起方。
3. 发起方可取消未完成的转让。
4. 转让在单事务中完成（`FOR UPDATE` 锁定 + 所有权二次校验），防止并发冲突。

## 收件箱自动刷新

收件箱每 30 秒执行一次**软刷新**（`refresh()`），不会清空列表或显示骨架图：

- **无变化**：签名比对（`id:isRead:isFlagged`）相同则完全不动 DOM，滚动位置和勾选状态保持不变。
- **有新邮件**：新邮件插入到列表最上方，已有条目顺次下移（keyed patch，DOM 节点原地复用）。
- **已滚动加载的后续页**：不会被丢弃，通过时间戳边界判定保留。

## 营销站

### 营销站（`website/`）

独立 SPA（Vue 3 + Vite + Tailwind CSS v3），不依赖 pinia / axios，所有字体自托管，所有图标为内联 SVG。支持中英双语（无 `vue-i18n` 依赖，自实现响应式 i18n）。

定价页通过 `/api/v1/public/pricing` 实时读取后台价格，后台改价后无需重新构建站点。

匿名访客的会话状态通过 `/api/v1/public/session` 获取（始终返回 200，`{"user": null}` 或 `{"user": {...}}`），避免营销站首页出现 401 控制台报错。


## 数据库迁移

迁移文件位于 `backend/db/migrations/`，按编号顺序执行（001-066）。后端启动时自动运行未执行的迁移。

主要迁移里程碑：

| 迁移 | 内容 |
|------|------|
| 001 | 初始化（用户、邮箱、邮件、域名、设置等） |
| 011 | 按域名生成 DKIM 密钥 |
| 015 | OAuth 账号绑定 |
| 028 | 企业组织（organizations / org_members / plans / subscriptions / orders） |
| 031 | 能量钱包（积分余额） |
| 039 | 三档套餐与品牌定制 |
| 040 | 订阅自助取消 / 恢复 |
| 041 | 通知中心（公告 + 通知） |
| 042 | 公告投放范围（all / personal / orgs） |
| 043 | 兑换码与兑换记录 |
| 044 | 钱包人民币充值订单 |
| 045 | 用户头像 |
| 046 | 邮箱自定义排序 |
| 047 | 网络级投递失败抑制 |
| 048 | 注册频率限制、共享邮箱阅读记录和组织成员约束 |
| 049 | 组织成员与所有者约束 |
| 050-051 | OAuth 身份唯一性与持久令牌撤销 |
| 052-054 | 出站通道和用户每日发信配额预留 |
| 055-057 | 图片托管密钥、存储配额预留与审计日志保留 |
| 058-059 | 计费归属约束与入站投递去重 |
| 060-061 | 共享邮箱只读权限与默认签名唯一性 |
| 062 | OAuth 身份规范化与冲突阻断 |
| 063 | 已验证找回邮箱规范化与唯一性保障 |
| 064 | 被拦截邮件改为可恢复的隔离区 |
| 065 | 企业邮局按组织套餐计算每日发信量 |
| 066 | NodeLoc 信任等级从 5 级改为 9 级（TL0-TL8） |

## 安全建议

- 正式部署必须使用随机的 `JWT_SECRET`、`POSTGRES_PASSWORD`、`SENDCHANNEL_KEK_HEX` 和管理员密码。生产后端会拒绝在 KEK 缺失或格式错误时启动。
- `mail.example.com` 必须是 DNS only，不要开 Cloudflare 小黄云。
- 正式发信前配置 MX、SPF、DKIM、DMARC 和 PTR/rDNS。
- 服务器防火墙只放行需要的端口，不要把数据库、Redis、内部 API 暴露出去。
- 生产环境建议使用 HTTPS，避免明文传输 Cookie。
- 登录 Cookie 为 HttpOnly，`FORCE_SECURE_COOKIE=true` 可强制 Secure 属性。
- 登录限速 5 次/分钟，支持 TOTP 二次验证。
- 开放注册时建议同时启用找回邮箱验证和 Cloudflare Turnstile。注册接口默认按来源 IP 限制为每小时 5 次、每天 20 次，可在后台调整。
- Turnstile 需要同时配置 Site Key 和 Secret Key 后才能启用；启用但密钥不完整时，登录和注册接口会拒绝请求，避免静默失去防护。
- Turnstile 只能显著提高机器人批量注册和撞库的成本，仍应保留邮箱验证、登录/注册限速、发送配额和滥用监控。
- 修改密码、后台重置密码、重置二步验证和强制退出都会撤销现有令牌；找回邮箱只能通过验证码绑定流程修改。
- API 密钥支持最小权限范围（mail / mailbox / contact / folder / tag / filter / signature / storage / attachment）。

## 许可证

本项目使用自定义的 [CaoCong Mail 许可证](LICENSE)。

- ✅ 可以：免费使用、修改，搭建自己的服务（包括收费服务），免费转发。
- ❌ 不可以：出售源码或任何副本（包括付费下载、付费获取源码），把项目说成是自己开发的。
- 📌 必须：转发时免费提供，并保留 `LICENSE` 文件和里面的作者署名。网站界面上不用显示署名。

## 作者与联系方式

- 作者：[Aoliao-aoliao](https://github.com/Aoliao-aoliao)
- 个人主页：<https://my.jhyt1.com>
- Telegram 群：<https://t.me/caocongs>
- 草丛社区：[NodeLoc](https://www.nodeloc.com/n/topic)
