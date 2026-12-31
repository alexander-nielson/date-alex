# datealex.love

Personal dating profile and interactive invitation web app built for **Alex Nielson** (`https://datealex.love`). No algorithmic feeds, no social logins, and no search-engine/AI indexing - just a fast, mobile-first hypermedia site with a *Velvet Grimoire & Burnished Copper* theme, a curated Salt Lake City date builder, wax-sealed love poems/notes, and private real-time two-way **Secret Scroll** threads.

---

## Table of Contents

- [Architecture Overview](#architecture-overview)
- [Tech Stack Breakdown](#tech-stack-breakdown)
  - [Backend & Hypermedia](#backend--hypermedia)
  - [Frontend, Styling & Motion](#frontend-styling--motion)
  - [Storage & Real-Time Chat](#storage--real-time-chat)
  - [Notifications](#notifications)
  - [Edge, Security, Anti-Bot & Privacy](#edge-security-anti-bot--privacy)
  - [Mobile-First Engineering](#mobile-first-engineering)
  - [Infrastructure & CI/CD](#infrastructure--cicd)
  - [Media & Video Pipeline (Local, Gitignored)](#media--video-pipeline-local-gitignored)
- [Repository Structure](#repository-structure)
- [HTTP Endpoints](#http-endpoints)
- [Environment Variables & Secret Manager](#environment-variables--secret-manager)
- [Local Development & Testing](#local-development--testing)
- [Deployment Workflow (Staging-First)](#deployment-workflow-staging-first)

---

## Architecture Overview

```text
                                 ┌─────────────────────────────────┐
                                 │         Cloudflare Edge         │
  Visitor (Phone / Desktop) ───► │  • DNS + Proxy (Full Strict TLS)│
                                 │  • Turnstile Bot Verification   │
                                 │  • Transform Rule injects       │
                                 │    X-CF-Origin-Secret header    │
                                 └────────────────┬────────────────┘
                                                  │ HTTPS (custom domain only;
                                                  │ Cloud Run uses --no-default-url)
                                                  ▼
                                 ┌─────────────────────────────────┐
                                 │      GCP Cloud Run (us-west1)   │
                                 │  • main    → datealex-app-main  │
                                 │  • staging → datealex-app-      │
                                 │              staging            │
                                 │  • Distroless static Go binary  │
                                 │    (nonroot, 1 vCPU, 256Mi,     │
                                 │     min=0, max=3, concurrency=80)
                                 └───┬────────────┬────────────┬───┘
                                     │            │            │
              ┌──────────────────────┘            │            └──────────────────────┐
              ▼                                   ▼                                   ▼
┌───────────────────────────┐   ┌─────────────────────────────────┐   ┌───────────────────────────────┐
│  Firestore Native Mode    │   │  GCP Secret Manager             │   │  Async Notification Worker    │
│  (nam5, (default) DB)     │   │  • CF_ORIGIN_SECRET             │   │  (non-blocking goroutines)    │
│  • threads /              │   │  • TURNSTILE_SECRET_KEY         │   │  • Resend API (email alerts + │
│    staging_threads        │   │  • ADMIN_SIGNING_SECRET         │   │    allowlist-only receipts)   │
│  • rate_limits /          │   │  • ALEX_PHONE_NUMBER (private)  │   │  • Pushover API (optional     │
│    staging_rate_limits    │   │  • ALEX_ALERT_EMAIL  (private)  │   │    instant push alerts)       │
│  • Real-time Snapshots ───┼──►│  • RESEND_API_KEY               │   └───────────────────────────────┘
│    → SSE /scroll/:id/     │   │  • PUSHOVER_APP_TOKEN /         │
│      stream               │   │    PUSHOVER_USER_KEY            │
└───────────────────────────┘   └─────────────────────────────────┘

  Static Photos & Intro Video (EXIF/GPS-scrubbed, immutable 1-year cache)
  └─► GCS Bucket: gs://alex-love-prod-datealex-media
      ├── gallery/v1/*.webp          (hero portrait, Aura Farming, Full Moon, cats diptych, trail run)
      ├── gallery/v2/*.webp          (cache-busted Pondering the Orb update)
      └── video/v1/intro-v1.{mp4,webp} (720×1280 H.264 +faststart MP4 & poster thumbnail)
```

---

## Tech Stack Breakdown

### Backend & Hypermedia

| Technology | Version / Source | Purpose |
| --- | --- | --- |
| **Go** | `1.26.0` (`net/http` stdlib) | Single static HTTP server, routing, middleware, SSE streaming, graceful shutdown. No heavy web framework. |
| **templ** | `github.com/a-h/templ v0.3.1118` | Type-safe compiled HTML templates (`ui/layouts/*.templ`, `ui/components/*.templ`). Zero runtime template parsing. |
| **Datastar Go SDK** | `github.com/starfederation/datastar-go v1.2.2` | Server-Sent Events (SSE) fragment patching, signal updates, and real-time chat stream delivery. |
| **YAML v3 + `//go:embed`** | `gopkg.in/yaml.v3 v3.0.1` | Compiles `content/profile.yaml` directly into the binary for 0 ms reads and `$0` database read cost. |
| **Structured Logging** | `log/slog` (JSON handler) | Cloud Logging-ready JSON logs without leaking visitor PII or secret values. |

### Frontend, Styling & Motion

| Technology | Version / Source | Purpose |
| --- | --- | --- |
| **Datastar (browser)** | Vendored `ui/static/vendor/datastar.js` | Reactive UI signals (`$dateTier`, `$dateChoice`, `$poemAnonymous`, `$scrollReplyBody`), form submission via `@post`, and SSE reconnects via `@get`. |
| **Tailwind CSS v4** | `tailwindcss` / `@tailwindcss/cli ^4.1.0` | Compiled & minified utility CSS with custom *Velvet Grimoire & Burnished Copper* `@theme` tokens (`obsidian`, `grimoire`, `vellum`, `nightshade`, `moonbone`, `ash`, `gold`, `copper`, `wax`, `sage`). |
| **TypeScript + esbuild** | `typescript ^5.8.0`, `esbuild ^0.25.0` | Compiles `ui/static/ts/*.ts` (`main.ts`, `raven.ts`, `scroll.ts`, `share.ts`) into a single ~2.8 KB minified ES2022 bundle (`ui/static/dist/main.js`). |
| **Embedded Assets & Cache-Busting** | `ui/static/embed.go` (`//go:embed dist/*`) | Serves compiled CSS, JS, and vendored Datastar straight from the binary with SHA-256 `?v=<8hex>` query strings (`StylesURL()`, `MainJSURL()`, `DatastarURL()`). |
| **Typography** | Google Fonts | `Atkinson Hyperlegible` (body accessibility/readability), `Cormorant Garamond` (editorial headings & parchment prose), `Cinzel` (display/arcane labels). |
| **Custom Inline SVG & CSS Motion** | `ui/components/scroll_chrome.templ`, `input.css` | Turned obsidian-walnut scroll rollers, antique-brass corner filigree, scalloped crimson wax seal button, and woodcut-style flying raven (*Corvus corax*) with drifting feathers triggered on submission (respects `prefers-reduced-motion`). |

### Storage & Real-Time Chat

| Component | Details |
| --- | --- |
| **Firestore Native Mode** | `cloud.google.com/go/firestore v1.29.2` (`nam5` multi-region, `(default)` database). |
| **Thread Collections** | `threads` (production) and `staging_threads` (staging). Document IDs are cryptographically random 128-bit URL-safe tokens (`crypto/rand`, 16 bytes `RawURLEncoding`). |
| **Daily Quota Collection** | `rate_limits` / `staging_rate_limits` (derived from `FIRESTORE_COLLECTION`) tracking hashed daily IP and global counters with 48-hour `expires_at` timestamps. |
| **Real-Time Scroll Stream** | `ThreadStore.Watch(ctx, id)` wraps Firestore `Snapshots` to push live replies over `GET /scroll/{token}/stream` (45-second max connection window with automatic `Last-Event-ID` reconnect). |
| **Local Dev Store** | Leaving `GCP_PROJECT_ID` empty automatically uses an in-memory `MemoryStore` (`internal/store/memory.go`) with full CRUD, daily quota, and `Watch` support. |

### Notifications

Implemented as a non-blocking async dispatcher (`internal/notify`) so external API latency never blocks form responses:

- **Resend API** (`internal/notify/resend.go`)
  - Sends Alex alerts for new date invitations, love poems/notes, and scroll replies with **HMAC-signed admin deep links** (`?admin=<token>`), exposing contact details only to Alex's admin view.
  - Sends **allowlist-only visitor confirmation receipts** for email date invitations (echoes only preset curated date/spot/interest/availability values; replaces free-form text with `"Saved with your invitation"` to prevent spam-relay abuse).
- **Pushover API** (`internal/notify/pushover.go`)
  - Optional instant push notifications to Alex's phone when `PUSHOVER_APP_TOKEN` and `PUSHOVER_USER_KEY` are configured.

### Edge, Security, Anti-Bot & Privacy

- **Origin Lock:** `RequireCloudflareOrigin` middleware requires `X-CF-Origin-Secret` (constant-time comparison, ≥32 chars) on all routes except `/healthz` in `staging`/`production`. Cloud Run deploys with `--no-default-url` so traffic can only arrive through Cloudflare's proxied domain mapping.
- **Bot & Abuse Protection (`internal/security`, `internal/middleware/ratelimit.go`):**
  - **Cloudflare Turnstile** (dark theme, `flexible` sizing) verified server-side on submissions and visitor scroll actions.
  - **Honeypot field** (`website_url`) hidden off-screen.
  - **HMAC-signed `form_ts`** enforcing minimum human dwell time and expiring stale tokens.
  - **In-memory IP token-bucket rate limiters** (`golang.org/x/time v0.16.0`): strict burst limiter for new submissions (`/submit/*`) and separate chat limiter (burst 10, refill 1/30s) for `/scroll/{token}/reply` and `/upgrade`.
  - **Persistent Firestore daily quotas**: `IP_DAILY_LIMIT=2` (hashed daily IP key) and `GLOBAL_DAILY_LIMIT=25` total new submissions per day.
- **HTTP Hardening (`internal/middleware/security.go`):**
  - Strict `Content-Security-Policy` (`default-src 'self'`, `object-src 'none'`, `frame-ancestors 'none'`, `base-uri 'self'`, allowlisted Turnstile, Cloudflare Web Analytics (`static.cloudflareinsights.com` / `cloudflareinsights.com`), Google Fonts, `media.datealex.love`, and `https://storage.googleapis.com/alex-love-prod-datealex-media/`).
  - `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, `Permissions-Policy: camera=(), microphone=(), geolocation=()`.
  - 64 KB maximum request body cap (`http.MaxBytesReader`).
- **Search Engine & AI Crawler Blocking:**
  - `GET /robots.txt`, `GET /llms.txt`, and `GET /ai.txt` disallow crawling and set `Content-Signal: ai-train=no`.
  - `X-Robots-Tag: noindex, nofollow, noarchive, noai, noimageai` header on every response.
  - HTML `<meta>` tags: `noindex, nofollow`, `noai, noimageai`, `googlebot: noindex, nofollow, noarchive`, and `tdm-reservation: 1`.
- **Zero-PII Secret Handling:** `ALEX_PHONE_NUMBER` and `ALEX_ALERT_EMAIL` are read strictly from environment / Secret Manager on the server and never rendered in visitor HTML or written to logs. Visitors' own phone numbers submitted via SMS upgrade are never echoed back to the visitor DOM.

### Mobile-First Engineering

- Viewport configured with `viewport-fit=cover`, `theme-color="#0d0b11"`, and `format-detection="telephone=no"`.
- Safe-area inset padding (`env(safe-area-inset-top)` / `env(safe-area-inset-bottom)`) on header and footer.
- Compact 4-link mobile quick-nav bar (`About · Gallery · Date · Note`) with `scroll-mt-28` anchor offsets for sticky header clearance.
- `overflow-x: clip` on `html`, `body`, and `.seal-stage` (prevents horizontal overflow from the soaring raven animation without breaking `position: sticky`).
- `16px` minimum input/textarea font size on `<640px` to prevent iOS Safari auto-zoom on focus.
- Appropriate virtual keyboards (`inputmode="tel"`, `inputmode="email"`, `inputmode="url"`, `autocapitalize="none"`, `autocorrect="off"`).
- Lightweight dot-grain fallback for `(hover: none), (pointer: coarse)` devices instead of heavy SVG `feTurbulence` filters.
- Full-width stacked CTAs, 2-column segmented toggles, generous chip tap targets (`py-2`), flexible Turnstile wrappers (`.cf-turnstile-wrap`), `break-all` scroll URLs, and inline `playsinline` + `controlslist="nodownload"` byte-range MP4 video playback.

### Infrastructure & CI/CD

| Component | Details |
| --- | --- |
| **Container Build** | 3-stage `Dockerfile`:<br>1. `node:22-bookworm-slim` - builds Tailwind v4 CSS, esbuild JS bundle, copies vendored Datastar.<br>2. `golang:1-bookworm` - runs `templ generate`, `go test -race -v ./...`, builds static `CGO_ENABLED=0` binary (`-trimpath -ldflags="-s -w"`).<br>3. `gcr.io/distroless/static-debian12:nonroot` - hardened minimal runtime as `nonroot:nonroot` on port `8080`. |
| **CI/CD Pipeline** | `cloudbuild.yaml` on **GCP Cloud Build** (`us-west1`), logging to `CLOUD_LOGGING_ONLY`. Builds/tests via Docker, pushes commit-SHA & branch-latest images to **Artifact Registry**, and deploys to Cloud Run:<br>• `staging` branch → `datealex-app-staging` (`https://staging.datealex.love`, `ENV=staging`, `staging_threads`)<br>• `main` branch → `datealex-app-main` (`https://datealex.love`, `ENV=production`, `threads`) |
| **IAM Least Privilege** | `datealex-runner` (Cloud Run runtime SA: Firestore User + Secret Accessor) and `cloudbuild-deployer` (Cloud Build SA: Run Admin + Artifact Registry Writer + Log Writer + SA User on runner). |
| **Bootstrap Scripts** | Idempotent infrastructure setup scripts in `infra/setup_gcp.ps1` (native Windows PowerShell) and `infra/setup_gcp.sh` (POSIX/bash). |

### Media & Video Pipeline (Local, Gitignored)

Raw media, working drafts, and web-ready exports stay strictly gitignored (`dating_site_media/`, `alex_raw_videos/`, `alex_nielson_answers_for_content`, `*.zip`) - only scrubbed final assets are uploaded to GCS:

| Tool | Role |
| --- | --- |
| **Shotcut + `melt.exe`** | Non-linear vertical video editing (`1080×1920 @ 30fps`) via editable `.mlt` project files so every edit can be previewed visually in Shotcut. |
| **FFmpeg / FFprobe** | Voiceover cleanup (`highpass`, `loudnorm=I=-16`), intro video web transcoding (`720×1280 @ 30fps`, H.264 High@L4.0 `yuv420p`, `-crf 25 -maxrate 1800k`, AAC `128 kbps` 48 kHz stereo, `-movflags +faststart`, `-map_metadata -1`, ~12.5 MB), and full-res still extraction. |
| **ImageMagick 7** | `-auto-orient` (bakes phone rotation into pixels *before* stripping), `4:5` (`960×1200`) cropping, 2-up cat diptych compositing with antique-gold `#C9A256` divider, `-strip`, and WebP encoding (`webp:method=6`, quality `84`). |
| **ExifTool** | Final metadata audit (`-a -G1 -s`) verifying **zero** GPS coordinates, camera make/model, XMP/IPTC, or capture timestamps remain before uploading. |
| **GCS Object Storage** | Hosted under versioned prefixes (`gallery/v1/`, `gallery/v2/`, `video/v1/`) with `Cache-Control: public, max-age=31536000, immutable` and byte-range support (`Accept-Ranges: bytes`). |

---

## Repository Structure

```text
date-alex/
├── cmd/server/                 # Server entrypoint, route wiring, graceful shutdown, full-stack tests
├── content/
│   ├── profile.yaml            # Embedded profile copy, gallery URLs, date ideas, SLC food menus, availability
│   ├── embed.go                # //go:embed loader, validator, allowlist lookup helpers
│   └── embed_test.go
├── internal/
│   ├── config/                 # Env parsing, cloud validation, defaults, placeholder handling
│   ├── handlers/               # Home, robots/AI txt, submissions, Secret Scroll & SSE stream handlers
│   ├── middleware/             # Cloudflare origin check, CSP/security headers, IP & chat rate limiters
│   ├── notify/                 # Async dispatcher, Resend email builder (admin + visitor receipt), Pushover
│   ├── security/               # Turnstile verifier, honeypot, HMAC form_ts & admin tokens, daily IP hashing
│   └── store/                  # ThreadStore interface, Firestore implementation, local MemoryStore
├── ui/
│   ├── layouts/base.templ      # HTML shell, meta tags, sticky header, mobile quick-nav, footer
│   ├── components/             # Hero, profile sections & gallery, date builder, note/poem scroll,
│   │                           # reply selector, confirmations, SVG scroll chrome & raven, scroll chat
│   └── static/
│       ├── css/input.css       # Tailwind v4 theme, vellum/tarot surfaces, scroll & raven keyframes, mobile rules
│       ├── ts/                 # TypeScript modules (main, raven, scroll, share)
│       ├── vendor/datastar.js  # Vendored Datastar runtime
│       └── embed.go            # //go:embed dist/* with SHA-256 cache-busted URL helpers
├── infra/
│   ├── setup_gcp.ps1           # Idempotent Windows PowerShell GCP bootstrap script
│   └── setup_gcp.sh            # Idempotent bash GCP bootstrap script
├── Dockerfile                  # 3-stage distroless build (runs templ generate & go test -race)
├── cloudbuild.yaml             # Branch-aware Cloud Build CI/CD pipeline (staging & main)
├── Makefile                    # generate, dev, build, test, docker-build, deploy shortcuts
├── package.json                # Tailwind v4 CLI, esbuild, TypeScript dev dependencies
├── go.mod / go.sum             # Go 1.26 module manifest
└── .env.example                # Documented environment variable template (no real secrets)
```

---

## HTTP Endpoints

| Method & Path | Middleware | Description |
| --- | --- | --- |
| `GET /healthz` | SecurityHeaders | Health check returning `{"status":"ok"}` (exempt from origin secret check). |
| `GET /robots.txt` | SecurityHeaders | Blocks search engines and AI crawlers (`Disallow: /`, `ai-train=no`). |
| `GET /llms.txt`, `GET /ai.txt` | SecurityHeaders | Opts out of AI agent indexing and model training. |
| `GET /` | Origin + Security | Main profile, gallery, inline intro video, date builder, and note/poem composer. |
| `GET /static/*` | Origin + Security | Embedded cache-busted CSS, JS, and vendored Datastar. |
| `POST /submit/poem` | RateLimit + Origin + Security | Combined Note & Love Poem submission (signed or anonymous Secret Scroll). |
| `POST /submit/date` | RateLimit + Origin + Security | Curated Date Builder submission (First Dates & Cozy At-Home tiers + food menus). |
| `POST /submit/message` | RateLimit + Origin + Security | Direct message endpoint (legacy/API support). |
| `GET /scroll/{token}` | Origin + Security | Private two-way Secret Scroll thread (`?admin=<hmac>` unlocks Alex's desk view). |
| `GET /scroll/{token}/stream` | Origin + Security | Real-time SSE stream backed by Firestore `Snapshots` (or MemoryStore watch). |
| `POST /scroll/{token}/reply` | ChatRateLimit + Origin + Security | Appends a visitor or admin reply and updates connected clients live. |
| `POST /scroll/{token}/upgrade` | ChatRateLimit + Origin + Security | Lets a visitor privately share their phone number on an existing scroll thread. |

---

## Environment Variables & Secret Manager

In local development, copy `.env.example` to `.env` (or export variables directly). In `staging`/`production`, secrets are injected from **GCP Secret Manager** by `cloudbuild.yaml`.

| Variable | Required in Cloud | Default / Example | Notes |
| --- | --- | --- | --- |
| `PORT` | No | `8080` | HTTP listen port. |
| `ENV` | Yes | `development` | `development`, `staging`, or `production`. |
| `BASE_URL` | Yes | `http://localhost:8080` | Canonical origin used in email & scroll links. |
| `GCP_PROJECT_ID` | Cloud | *(empty)* | Leave empty locally to use in-memory `MemoryStore`. |
| `FIRESTORE_DATABASE_ID` | No | `(default)` | Firestore database name. |
| `FIRESTORE_COLLECTION` | No | `threads` | `staging_threads` on staging; derives `*_rate_limits`. |
| `CF_ORIGIN_SECRET` | Yes (Secret, ≥32 chars) | - | Validated against `X-CF-Origin-Secret` header. |
| `TURNSTILE_SITE_KEY` | Cloud | - | Public Cloudflare Turnstile widget site key. |
| `TURNSTILE_SECRET_KEY` | Yes (Secret) | - | Server-side Turnstile verification key (`DISABLED` allowed only in staging). |
| `ADMIN_SIGNING_SECRET` | Yes (Secret, ≥32 chars) | ephemeral random in dev | HMAC key for admin scroll links and `form_ts` tokens. |
| `ALEX_PHONE_NUMBER` | Optional (Secret) | - | Private alert metadata only; never sent to clients. |
| `ALEX_ALERT_EMAIL` | Optional (Secret) | - | Destination for Alex's Resend email alerts. |
| `RESEND_API_KEY` | Optional (Secret) | - | Enables Resend email alerts & visitor date receipts. |
| `RESEND_FROM_EMAIL` | No | `Alex's Raven <raven@datealex.love>` | Sender identity (domain verified via DNS in Cloudflare). |
| `PUSHOVER_APP_TOKEN` | Optional (Secret) | - | Enables Pushover push alerts (requires `PUSHOVER_USER_KEY`). |
| `PUSHOVER_USER_KEY` | Optional (Secret) | - | Pushover recipient user key. |
| `IP_DAILY_LIMIT` | No | `2` | Max new submissions per hashed IP per day. |
| `GLOBAL_DAILY_LIMIT` | No | `25` | Max new submissions across the entire site per day. |

---

## Local Development & Testing

### Prerequisites

- **Go 1.26+**
- **Node.js 22+** & `npm`
- **templ CLI** (`go install github.com/a-h/templ/cmd/templ@latest`)

### Quick Start (macOS / Linux / Make)

```bash
npm install
make dev        # runs npm run build, templ generate, and go run ./cmd/server
make test       # generates assets/templates and runs go test -v ./...
make build      # builds static binary to bin/server
```

### Quick Start (Windows PowerShell)

```powershell
npm.cmd install
templ generate
npm.cmd run build
npx.cmd tsc --noEmit
go test -race -v ./...
go run ./cmd/server
```

Then open `http://localhost:8080`. With `GCP_PROJECT_ID` unset, the server runs completely locally with the in-memory store and an ephemeral signing secret - no GCP credentials required.

---

## Deployment Workflow (Staging-First)

1. **Bootstrap GCP (one-time per project):**
   ```powershell
   powershell -ExecutionPolicy Bypass -File .\infra\setup_gcp.ps1 -ProjectId "alex-love-prod" -InitPlaceholders
   ```
   *(Replace placeholder values in Secret Manager for `TURNSTILE_SECRET_KEY`, `RESEND_API_KEY`, `ALEX_ALERT_EMAIL`, etc. and mirror `CF_ORIGIN_SECRET` in a Cloudflare Transform Rule.)*
2. **Develop & verify on `staging`:**
   - Pushing to `staging` triggers Cloud Build (`cloudbuild.yaml`), which runs the multi-stage Docker build (including `go test -race -v ./...`), pushes to Artifact Registry, and deploys **`datealex-app-staging`** (`https://staging.datealex.love`).
3. **Promote to `main`:**
   - Once verified on staging (desktop + mobile), merge `staging` → `main` and push to trigger deployment to **`datealex-app-main`** (`https://datealex.love`).
