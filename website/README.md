# CaoCong Mail marketing site

The public marketing site for **CaoCong Mail** (`https://example.com`). It is a separate
SPA from the mail application in `../frontend` (served at `https://example.com/app`);
it reads public pricing and session state from the same-origin API.

Stack: Vue 3 (`<script setup>`) + Vite + vue-router 4 + Tailwind CSS v3.
No pinia, no axios, no UI kit, **no remote assets** — fonts are self-hosted in
`public/fonts/`, every icon is an inline SVG in `src/components/BaseIcon.vue`, and
every "image" is CSS/SVG. The site renders fully offline.

## Typography

The visual language is modelled on proton.me, whose stack is:

| Role | proton.me | Here |
| --- | --- | --- |
| Body / UI | `ProtonSans` = **Inter** (OFL) | **Inter Variable**, same font |
| Headlines | `ProtonSerif` = **ABC Arizona Flare** (Dinamo, commercial) | **Alegreya Sans** (OFL) |

Despite the name, Arizona *Flare* is a flared humanist sans rather than a serif.
Alegreya Sans is the closest OFL face in that genre; it runs slightly light, so
`.display` sets weight 500 where Proton uses 400.

Font files live in `public/fonts/` with their OFL licences, are declared in
`src/style.css`, and the two above-the-fold files are preloaded from `index.html`.
`InterFallback` / `AlegreyaSansFallback` are metric-overridden local system fonts
(the same `size-adjust` trick proton.me uses) so the webfont swap does not reflow.

Alegreya Sans has no CJK coverage, so `html:lang(zh-CN) .display` in `src/style.css`
swaps Chinese headings to the bold sans stack.

## Commands

```bash
pnpm install
pnpm dev            # dev server on http://127.0.0.1:5174
pnpm build          # production build into dist/
pnpm preview        # serve the built dist/
pnpm check:i18n     # fail if the zh and en dictionaries have different key sets
pnpm smoke          # SSR-render every route in both locales to catch runtime errors
```

Docker (mirrors `../frontend`):

```bash
docker build -t caocong-mail-website .
docker run --rm -p 8081:80 caocong-mail-website
```

### Environment variables

Both are read at build time (Vite `import.meta.env`) and centralised in `src/config.js`:

| Variable        | Default                    | Used for                                    |
| --------------- | -------------------------- | ------------------------------------------- |
| `VITE_APP_URL`  | `https://example.com/app` | Register CTA (`/register`), sign-in (`/login`) |

## Project layout

```
website/
├── Dockerfile              multi-stage node:22-alpine build → nginx:alpine
├── nginx.conf              SPA fallback + immutable caching for /assets/
├── index.html
├── scripts/
│   ├── check-i18n.mjs      dictionary key-parity guard
│   └── smoke-ssr.mjs       renders all routes in zh + en without a browser
└── src/
    ├── main.js             app bootstrap, <html lang> + document.title syncing
    ├── App.vue             skip link + header + <RouterView> + footer
    ├── style.css           Tailwind layers, component classes, reduced-motion rules
    ├── config.js           APP_URL / REGISTER_URL / LOGIN_URL / SUPPORT_URL
    ├── router/
    │   ├── routes.js       route table (importable without `window`)
    │   └── index.js        createWebHistory router + scrollBehavior
    ├── i18n/
    │   ├── index.js        locale ref, t(), useI18n(), persistence
    │   ├── zh.js           Simplified Chinese dictionary
    │   └── en.js           English dictionary
    ├── data/
    │   └── pricing.js      plans + comparison table (bilingual, placeholder prices)
    ├── components/         header, footer, logo, icons, cards, accordion, CTA band, app mock
    └── pages/              one component per route
```

## How i18n works

There is no `vue-i18n` dependency; `src/i18n/index.js` is ~100 lines of Vue reactivity.

- `locale` is a `ref` holding `'zh'` or `'en'`.
- Initial value: `localStorage['caocong_mail_locale']` if valid, otherwise `navigator.language`
  (`zh*` → `zh`, anything else → `en`).
- `translate(key)` (exposed as `t` from `useI18n()`) resolves dotted paths such as
  `home.faq.items`. It returns whatever it finds — string, **array** or object — so
  templates can `v-for` directly over list content. A missing key falls back to
  English, then to the key string itself, and warns in dev.
- `pick(field)` from `useI18n()` selects the current half of a bilingual data object
  such as `{ zh: '…', en: '…' }`. Used for `src/data/pricing.js`.
- Because `t()` reads `locale.value` during render, every component re-renders on toggle.
  No page reload, no route change.
- `setLocale()` writes `localStorage` and updates `document.documentElement.lang`
  (`zh-CN` / `en`). `main.js` rewrites `document.title` on every navigation *and* on
  every locale change, using `route.meta.titleKey`.
- The toggle itself is `src/components/LangSwitch.vue` (中 / EN), rendered in the header
  and in the footer.

**Rule:** every user-visible string lives in `zh.js` / `en.js`. `pnpm check:i18n`
compares the two dictionaries — including array lengths — and fails on drift.

## Adding a page

1. Create `src/pages/MyPage.vue`. Compose it from `PageHero`, `SectionHeading`,
   `FeatureCard`, `CheckList`, `FaqAccordion` and `CtaBand`.
2. Add its copy to **both** `src/i18n/zh.js` and `src/i18n/en.js` under a new top-level
   key, plus a title under `meta.titles.*`.
3. Register the route in `src/router/routes.js` with
   `meta: { titleKey: 'meta.titles.myPage' }` (keep the catch-all `404` route last).
4. Link to it from `src/components/SiteHeader.vue` and/or `SiteFooter.vue` using the
   `nav.*` / `footer.links.*` keys.
5. Run `pnpm check:i18n && pnpm smoke && pnpm build`.

Icons: add a new entry to the `PATHS` map in `src/components/BaseIcon.vue` (24×24
stroke paths) rather than installing an icon package.

## Content rules that must not be broken

The product does **not** implement end-to-end or zero-access encryption. Copy must
never claim E2EE, zero-access encryption, or "we cannot read your mail". The honesty
callouts on `/` and `/security` (`home.security.honesty*`, `security.honesty.*`) exist
on purpose — keep them if the security copy is rewritten. Truthful claims: TLS in
transit, authentication, rspamd anti-spam with quarantine, outbound DKIM/SPF/DMARC,
recipient pre-checks, blocklists, login rate limiting, TOTP 2FA, login audit.

## Placeholders that still need real values

| Where | What | Notes |
| ----- | ---- | ----- |
| `src/data/pricing.js` | Pro price | `price: null` → renders "联系我们 / Contact us" |
| `src/data/pricing.js` | Business price | `price: null` → renders "联系我们 / Contact us"; per-seat vs per-org undecided |
| `src/data/pricing.js` | Mailbox count, storage quota, attachment limit, daily send limit | all `TBD` for all three tiers |
| `src/data/pricing.js` | Feature gating in `comparison` | the true/false split per tier is a proposal, not confirmed packaging |
| `src/i18n/*.js` → `developers.api.sample` | example `curl` uses `https://example.com/api/...` | replace with a real documented endpoint once the API reference is public |
| `src/i18n/*.js` → `developers.protocols.hostNote`, `home.protocols.note` | IMAP/POP3/SMTP **hostnames** are deliberately not printed | confirm the public hostnames, then consider showing them in the table |
| `src/i18n/*.js` → `home.mock.*` | inbox mock sender names, subjects and counts | illustrative demo content, not real data |
| `src/i18n/*.js` → `home.protocols.clients` | "clients we test against" list | confirm the list is actually verified before launch |
| `src/i18n/*.js` → `footer.copyright` | `© 2026 CaoCong Mail` | update the year policy if needed |
| `index.html` | `<meta name="description">` | single English default; add real SEO/OG metadata before launch |

There is no analytics, no cookie banner and no sitemap yet — add them deliberately if
the launch requires them.

## Accessibility / responsiveness notes

- Skip-to-content link, semantic `h1 → h2 → h3` order, visible `:focus-visible` rings.
- Mobile menu: `aria-expanded` + `aria-controls`; FAQ accordion: `aria-expanded`,
  `aria-controls` and `role="region"` panels; language toggle: `role="group"` +
  `aria-pressed`.
- Layout targets 360px and up: single column below `sm`, tables scroll horizontally,
  header collapses to a hamburger below `lg`. (Not yet verified in a real browser —
  no Chrome available in the build environment; see "Validation" below.)
- All motion is CSS-only and disabled under `prefers-reduced-motion: reduce`.

## Validation status

- `pnpm install` + `pnpm build` succeed locally (pnpm 11.2.2, node 24.18.0).
- `pnpm check:i18n` passes: the zh and en dictionaries have identical key sets.
- `pnpm smoke` renders all 9 routes in both locales with no Vue warnings.
- Visual/browser verification has **not** been done: headless Chrome cannot start in
  this WSL environment (`libnspr4.so` missing, installing it needs root). Give the site
  a manual pass in a real browser before launch.
