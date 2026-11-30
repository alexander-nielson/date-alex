# `datealex.love` — Master Architecture & AI Implementation Plan

## 1. System Overview & Core Directives
Build a lightweight, high-craft personal dating profile and interactive invitation web application for **Alex Nielson** hosted at **`datealex.love`**.

### Non-Negotiable Architectural Rules (Read Before Writing Code)
1. **ZERO PII / Phone Number Leaks:** Never hardcode Alex's personal US Mobile phone number anywhere in Go source files, templates, comments, tests, or client-side assets. Read it strictly at runtime via `os.Getenv("ALEX_PHONE_NUMBER")` injected from **GCP Secret Manager**.
2. **Hypermedia-First (Go + `templ` + Datastar):** Use server-rendered HTML via `templ` and **Datastar** (`github.com/starfederation/datastar-go`) over Server-Sent Events (SSE). Do **not** introduce React, Vue, or a JSON REST SPA state layer.
3. **Minimal TypeScript Scope:** Use TypeScript strictly for isolated progressive enhancement:
   - Driving the interactive **Digital Parchment, Wax Seal & Flying Raven** animation (Rive canvas with SVG/CSS fallback).
   - Native Web Share API / Clipboard copy helpers for the anonymous Secret Scroll link.
4. **No GCP Load Balancer:** Deploy directly to **GCP Cloud Run** using Custom Domain Mapping behind **Cloudflare Proxied DNS + Cloudflare WAF**. Disable the default `*.run.app` URL (`--no-default-url`) and enforce an `X-CF-Origin-Secret` header check in Go middleware.
5. **No Outbound Automated SMS to Visitors:** Never send automated SMS messages to visitors' phone numbers (avoids A2P 10DLC TCPA friction and SMS pumping). Visitor confirmations happen via UI state, static Email receipt (Resend), or bookmarkable Secret Scroll URL. Outbound alerts go strictly to Alex.

---

## 2. Tech Stack Manifest
- **Domain, Edge WAF & Bot Protection:** Cloudflare (Proxied DNS, WAF Custom Rules, Cloudflare Turnstile, Email Routing)
- **Compute:** GCP Cloud Run (Go `1.24+`, stateless container, `min-instances=0`, `max-instances=3`)
- **Backend & HTML:** Go standard library `net/http` router (`http.ServeMux`), `a-h/templ`, `starfederation/datastar-go`
- **Static Profile Data:** Structured YAML (`content/profile.yaml`) compiled into the Go binary via `//go:embed`
- **Database (Interactive Submissions Only):** GCP Firestore in Native Mode (`cloud.google.com/go/firestore`) — authenticates via Cloud Run's default IAM Service Account (Application Default Credentials)
- **Media Storage:** GCP Cloud Storage bucket (`media.datealex.love` CNAME proxied and cached via Cloudflare CDN)
- **Styling & Client Bundle:** TailwindCSS v4 + esbuild (bundling lightweight TypeScript modules)
- **Notifications Relay (To Alex & Visitor Email Receipts):**
  - **Resend HTTP API** (`raven@datealex.love`) for rich HTML alerts to Alex + static confirmation receipts to visitors who select Email.
  - **Pushover HTTP API** (and/or optional self-alert Twilio webhook) for instant mobile push alerts to Alex containing one-tap `sms:`, `mailto:`, and admin Scroll links.

---

## 3. Target Repository Layout
```text
.
├── cmd/
│   └── server/
│       └── main.go                 # Entrypoint, graceful shutdown, route wiring
├── content/
│   ├── embed.go                    # //go:embed profile.yaml loader & structs
│   └── profile.yaml                # Alex's qualities, hobbies, philosophy, partner traits, curated dates
├── internal/
│   ├── config/
│   │   └── config.go               # Env var parsing & startup validation
│   ├── handlers/
│   │   ├── home.go                 # GET / — renders profile, date builder, poem parchment
│   │   ├── submissions.go          # POST /submit/{date|poem|message} — Datastar SSE handlers
│   │   └── scroll.go               # GET/POST /scroll/{token} — Anonymous 2-way Secret Scroll
│   ├── middleware/
│   │   ├── cloudflare.go           # Verifies X-CF-Origin-Secret (skipped in local dev)
│   │   ├── ratelimit.go            # Per-IP token bucket limiter (CF-Connecting-IP)
│   │   └── security.go             # CSP, security headers, MaxBytesReader
│   ├── notify/
│   │   ├── notifier.go             # Fan-out interface for alerting Alex + visitor email receipt
│   │   ├── resend.go               # Resend transactional email client
│   │   └── pushover.go             # Instant phone push alert with one-tap sms:/mailto:/scroll links
│   ├── security/
│   │   ├── turnstile.go            # Server-side Cloudflare Turnstile token verification
│   │   └── antiabuse.go            # Honeypot check + HMAC-signed form render timestamp (>= 3s)
│   └── store/
│       └── firestore.go            # Firestore CRUD for `threads` collection
├── ui/
│   ├── layouts/
│   │   └── base.templ              # HTML shell, Datastar script, Turnstile script, meta tags
│   ├── components/
│   │   ├── hero.templ              # Intro photo/video from media.datealex.love + tagline
│   │   ├── profile_sections.templ  # Positive qualities, hobbies, philosophy, desired partner traits
│   │   ├── reply_selector.templ    # Reusable 3-pill selector: SMS | Email | Secret Scroll
│   │   ├── date_builder.templ      # Name, interests, curated/custom date picker, availability, social link
│   │   ├── parchment_poem.templ    # SVG paper-grain parchment editor, wax seal button, raven canvas
│   │   └── scroll_thread.templ     # Private two-way parchment conversation view + "Share my number" upgrade
│   └── static/
│       ├── css/input.css           # TailwindCSS v4 entry + parchment typography/textures
│       └── ts/
│           ├── main.ts             # Entrypoint for custom client behaviors
│           ├── raven.ts            # Rive state machine / SVG fallback for folding scroll & flying raven
│           └── share.ts            # Copy-to-clipboard & navigator.share helper for Secret Scroll URLs
├── infra/
│   ├── setup_gcp.sh                # Idempotent gcloud CLI script (APIs, Firestore, GCS, Secret Manager, IAM, Cloud Run)
│   └── cloudflare_rules.md         # Exact Cloudflare DNS, WAF, Transform Header, and Cache rules
├── Dockerfile                      # Multi-stage build (Node/Tailwind/esbuild + templ + Go distroless)
├── Makefile                        # dev, generate, build, test, deploy targets
└── .env.example                    # Documented environment variables (no real secrets)
```

---

## 4. Data Contracts & Schemas

### A. Static Profile Content (`content/profile.yaml`)
Compiled into the binary for 0ms reads and $0 database cost:
```yaml
hero:
  headline: "Hi, I'm Alex Nielson."
  subheadline: "Off social media, big on real life. Built this corner of the internet to meet someone great."
  intro_video_url: "https://media.datealex.love/intro.mp4"
  portrait_url: "https://media.datealex.love/alex-portrait.webp"

positive_qualities:
  - title: "Intentional & Present"
    description: "No doomscrolling across the dinner table—when we're hanging out, you have my full attention."
hobbies_and_fun:
  - "Placeholder hobby 1 (Alex to customize)"
life_philosophy:
  summary: "Placeholder philosophy statement."
  pillars:
    - "Curiosity over judgment"
desired_partner_traits:
  - "Kind, communicative, and up for spontaneous adventures"
curated_dates:
  - slug: "coffee-stroll"
    title: "Local Coffee & Bookstore Stroll"
    vibe: "Low-key, 45–60 mins, easy conversation"
  - slug: "sunset-tacos"
    title: "Street Tacos & Sunset Overlook"
    vibe: "Casual, scenic, zero pressure"
  - slug: "custom"
    title: "Pitch Your Own Idea"
    vibe: "You pick the spot—I'm game"
availability_presets:
  - "Weekday Evenings"
  - "Friday Night"
  - "Saturday Morning"
  - "Saturday Evening"
  - "Sunday Afternoon"
```

### B. Firestore Schema (Collection: `threads`)
Document ID = Cryptographically random 128-bit URL-safe token (`crypto/rand`, 16 bytes `RawURLEncoding`, e.g., `9fK3mP8xQ2vL7nR4`).

```go
package store

import "time"

type ThreadType string
const (
	ThreadDateRequest ThreadType = "date_request"
	ThreadPoem        ThreadType = "poem"
	ThreadMessage     ThreadType = "message"
)

type ReplyMethod string
const (
	ReplySMS    ReplyMethod = "sms"
	ReplyEmail  ReplyMethod = "email"
	ReplyScroll ReplyMethod = "scroll" // Anonymous bookmarkable link
)

type Thread struct {
	ID           string      `firestore:"id"`
	Type         ThreadType  `firestore:"type"`
	CreatedAt    time.Time   `firestore:"created_at"`
	UpdatedAt    time.Time   `firestore:"updated_at"`

	// Sender Details
	SenderName   string      `firestore:"sender_name,omitempty"`
	ReplyMethod  ReplyMethod `firestore:"reply_method"`
	Phone        string      `firestore:"phone,omitempty"`        // Normalized E.164 if ReplySMS
	Email        string      `firestore:"email,omitempty"`        // Validated if ReplyEmail
	SocialURL    string      `firestore:"social_url,omitempty"`   // Optional "put a face to the name" link
	Interests    []string    `firestore:"interests,omitempty"`

	// Date Builder Fields (populated when Type == "date_request")
	DateChoice   string      `firestore:"date_choice,omitempty"`  // Curated slug or "custom"
	CustomIdea   string      `firestore:"custom_idea,omitempty"`
	Availability []string    `firestore:"availability,omitempty"`
	PreferredDay string      `firestore:"preferred_day,omitempty"`

	// Conversation History (Initial poem/note + Secret Scroll replies)
	Messages     []Note      `firestore:"messages"`
}

type Note struct {
	Author string    `firestore:"author"` // "visitor" | "alex"
	Body   string    `firestore:"body"`
	SentAt time.Time `firestore:"sent_at"`
}
```

---

## 5. Feature Specifications & UX Flows

### Feature 1: Unified 3-Pill Reply Selector (Datastar Signals)
Every interactive form embeds a shared Datastar signal `replyMethod` (`'sms' | 'email' | 'scroll'`):
- **`sms` ("Text Me"):** Renders phone input. Microcopy: *"No automated spam—I'll text you personally from my local number."*
- **`email` ("Email Me"):** Renders email input. Microcopy: *"My digital raven will drop a receipt in your inbox right away, and I'll reply personally."*
- **`scroll` ("Secret Scroll — Anonymous"):** Renders **zero** required contact fields. Microcopy: *"Not ready to share your number yet (and since I'm happily off social media)? Send this incognito and get a private scroll link where I can write back."*
- **Optional Context Input (Date & Message forms):** `Optional: Public IG, LinkedIn, or photo link so I can put a face to the name`. Validate strictly as an `https://` URL (max 250 chars).

### Feature 2: Digital Parchment Love Poem & Flying Raven
1. **UI:** Styled parchment card with SVG `<feTurbulence>` paper grain, serif calligraphy-inspired typography, and an optional `"Sign my scroll"` vs. `"Send as a Secret Admirer"` toggle.
2. **Submission (`POST /submit/poem` via Datastar `@post`):**
   - Validates Turnstile token, empty honeypot (`website_url`), signed form timestamp (`now - renderedAt >= 3s`), and max length (`<= 4,000` chars).
   - Writes `Thread` to Firestore and dispatches background alert to Alex.
   - Streams Datastar SSE signal update (`poemState = 'sealed'`) + DOM fragment patch containing confirmation state (and the copyable `/scroll/{id}` link if she chose `scroll`).
3. **Animation (`raven.ts`):** Listens for `poemState === 'sealed'`, plays the wax-seal stamp + parchment fold + raven flight animation off-screen, then reveals the confirmation card.

### Feature 3: Date Builder ("Plan Our First Date")
1. **Inputs:** Her first name, selectable interest tags + freeform input, visual cards for Alex's `curated_dates` (selecting `"custom"` reveals a custom date pitch input via Datastar `data-show`), multi-select `availability_presets` chips + optional specific date/time note, optional `social_url`, and the 3-Pill Reply Selector.
2. **Submission (`POST /submit/date`):** Validates, persists to Firestore, notifies Alex, and patches confirmation fragment via Datastar SSE.

### Feature 4: Two-Way Secret Scroll (`/scroll/{token}`)
1. **Visitor View (`GET /scroll/{token}`):**
   - Renders the parchment thread showing her original poem/message and any replies from Alex.
   - Allows her to post a follow-up note (`POST /scroll/{token}/reply`) OR click **"Ready for a real text? Send Alex my number"** (`POST /scroll/{token}/upgrade`), which adds her phone number to the Firestore document and triggers a high-priority push alert to Alex.
   - Sets `Cache-Control: no-store` and `<meta name="robots" content="noindex, nofollow">`.
2. **Alex's Admin Reply View (`GET /scroll/{token}?admin={HMAC_TOKEN}`):**
   - `HMAC_TOKEN` is computed as `HMAC-SHA256(token, ADMIN_SIGNING_SECRET)` and included **only** in private notifications sent to Alex.
   - Uses `hmac.Equal` constant-time verification. When valid, renders Alex's reply composer so he can reply directly from his phone browser in one tap.

### Feature 5: Notification Relay & Spam-Relay Prevention
- **Alert to Alex (Pushover + Email to `ALEX_ALERT_EMAIL`):**
  - Includes full submission details, her message/poem rendered cleanly, and **action buttons**:
    - If `sms`: `sms:+1XXXXXXXXXX?&body=Hi%20{Name}%2C%20this%20is%20Alex!` (opens Alex's native SMS app on his US Mobile SIM).
    - If `email`: `mailto:{Email}?subject=Re%3A%20datealex.love`
    - Always: Direct one-tap **Admin Scroll Link** (`/scroll/{id}?admin={hmac}`).
- **Confirmation Email to Visitor (Only when `reply_method == "email"`):**
  - **CRITICAL ANTI-ABUSE RULE:** Never include raw user-submitted message bodies or URLs inside the automated confirmation email sent to the visitor's email address (prevents bots from abusing the form as an open spam relay). Send a warm, static parchment-styled confirmation stating that Alex received her note.

---

## 6. Environment Variables & Secrets Contract

Create `.env.example` for local development and map production secrets via **GCP Secret Manager**:

| Variable | Source in Prod | Description |
| :--- | :--- | :--- |
| `PORT` | Cloud Run Auto | HTTP listen port (default `8080`) |
| `ENV` | Cloud Run Env | `development` or `production` |
| `BASE_URL` | Cloud Run Env | `https://datealex.love` |
| `GCP_PROJECT_ID` | Cloud Run Env | GCP Project ID hosting Firestore & Cloud Run |
| `FIRESTORE_DATABASE_ID` | Cloud Run Env | `(default)` |
| `CF_ORIGIN_SECRET` | Secret Manager | 64-char secret verified against `X-CF-Origin-Secret` header |
| `TURNSTILE_SITE_KEY` | Cloud Run Env | Public Cloudflare Turnstile widget site key |
| `TURNSTILE_SECRET_KEY` | Secret Manager | Private Cloudflare Turnstile verification secret |
| `ADMIN_SIGNING_SECRET` | Secret Manager | 64-char HMAC key for signing form timestamps & Alex's `/scroll` admin links |
| `ALEX_PHONE_NUMBER` | Secret Manager | Alex's private phone number (server-side self-alerts only; NEVER sent to client) |
| `ALEX_ALERT_EMAIL` | Secret Manager | Alex's private email address for receiving full submission alerts |
| `RESEND_API_KEY` | Secret Manager | Resend API key for `raven@datealex.love` |
| `PUSHOVER_APP_TOKEN` | Secret Manager | Pushover application token for instant mobile push notifications |
| `PUSHOVER_USER_KEY` | Secret Manager | Alex's Pushover user key |

---

## 7. Phased Execution Plan for AI Orchestrator

Execute the build in the following sequential phases. Do not proceed to the next phase until the verification gate passes.

### Phase 1: Project Scaffold, Tooling & Static Profile
1. Initialize `go.mod`, install `github.com/a-h/templ` and `github.com/starfederation/datastar-go`.
2. Set up `Makefile`, TailwindCSS v4 CLI/build, and `esbuild` for `ui/static/ts/main.ts`.
3. Create `content/profile.yaml` and `content/embed.go` with unit tests verifying YAML parsing.
4. Build `ui/layouts/base.templ`, `hero.templ`, and `profile_sections.templ` with warm, romantic-modern aesthetic (editorial typography, tasteful spacing, zero generic corporate SaaS vibes).
- **Verification Gate 1:** `templ generate && go test ./... && go build ./cmd/server` succeeds with zero errors; `GET /` renders all embedded profile sections.

### Phase 2: Security Middleware & Firestore Persistence
1. Implement `internal/config/config.go` with local dev fallbacks (e.g., Firestore emulator or mocked store interface when `GCP_PROJECT_ID` is unset).
2. Implement `X-CF-Origin-Secret` middleware (active when `ENV=production`), per-IP token bucket rate limiter (`3 POSTs / 15 mins / IP`), `http.MaxBytesReader` (`64 KB` max body), Honeypot + HMAC timestamp validator, and Cloudflare Turnstile verifier.
3. Implement `internal/store/firestore.go` using a clean `ThreadStore` Go interface (with an in-memory implementation for local/CI testing and Firestore implementation for staging/prod).
- **Verification Gate 2:** Unit tests pass for rate limiting, origin secret rejection (`403`), fast-submit bot rejection (`< 3s`), HMAC admin token verification, and `ThreadStore` CRUD operations.

### Phase 3: Interactive Datastar Flows & Raven Parchment UI
1. Build `reply_selector.templ`, `date_builder.templ`, `parchment_poem.templ`, and `scroll_thread.templ`.
2. Implement `POST /submit/poem`, `POST /submit/date`, and `POST /submit/message` using `datastar.NewSSE(w, r)` to stream validation errors or transition into the sealed/confirmation state.
3. Implement `ui/static/ts/raven.ts` (wax seal stamp + folding parchment + flying raven animation hook triggered by Datastar state) and `share.ts` (copy/native share for `/scroll/{token}`).
4. Implement `GET /scroll/{token}`, `POST /scroll/{token}/reply` (both visitor and HMAC-authenticated `alex`), and `POST /scroll/{token}/upgrade`.
- **Verification Gate 3:** End-to-end HTTP handler tests verify SMS, Email, and Anonymous Scroll flows, ensuring zero PII leakage in HTML responses or client logs.

### Phase 4: Notification Relay (Resend + Pushover)
1. Implement `internal/notify/resend.go` and `internal/notify/pushover.go` behind an async non-blocking dispatcher (with context timeout so slow third-party APIs never hang SSE responses).
2. Verify static-only visitor confirmation email template (confirming zero user-supplied body/URL echo).
3. Verify Alex's alert payload includes properly URL-encoded `sms:`, `mailto:`, and HMAC-signed `/scroll/{id}?admin=...` deep links.
- **Verification Gate 4:** Unit tests inspect generated email/push payloads to confirm `ALEX_PHONE_NUMBER` never appears in visitor-facing templates and visitor confirmation emails contain no user-injected strings.

### Phase 5: Containerization & GCP + Cloudflare Wiring (`infra/`)
1. Create multi-stage `Dockerfile` (builds Tailwind CSS, TypeScript bundle, `templ` Go files, and compiles static Go binary onto `gcr.io/distroless/static-debian12:nonroot`).
2. Write `infra/setup_gcp.sh` using `gcloud` CLI to:
   - Enable `run.googleapis.com`, `firestore.googleapis.com`, `secretmanager.googleapis.com`, `storage.googleapis.com`, and `artifactregistry.googleapis.com`.
   - Create Native Mode Firestore database (`nam5` or `us-west1`).
   - Create dedicated least-privilege service account `datealex-runner` with only `roles/datastore.user` and `roles/secretmanager.secretAccessor`.
   - Create placeholders in Secret Manager for all secret env vars.
   - Deploy Cloud Run service with `--no-default-url` (after domain mapping), `--min-instances=0`, `--max-instances=3`, `--cpu=1`, `--memory=256Mi`, `--allow-unauthenticated`.
   - Create Cloud Run Custom Domain mapping for `datealex.love`.
3. Write `infra/cloudflare_rules.md` (and optional Terraform/API script) documenting:
   - Initial Grey-Cloud DNS setup for Cloud Run ACME cert issuance -> switching to **Orange-Cloud Proxied** (`Full (Strict)` SSL, keeping `/.well-known/acme-challenge/*` accessible for renewals).
   - Cloudflare Transform Rule injecting `X-CF-Origin-Secret`.
   - Cloudflare WAF Custom Rules (e.g., Geo-challenge outside US/CA on `POST /submit/*` and `POST /scroll/*`).
   - Caching rule for `media.datealex.love` -> GCS bucket (`Cache-Control: public, max-age=31536000, immutable`).
- **Verification Gate 5:** Docker image builds cleanly (`docker build -t datealex .`) and container passes local `/healthz` smoke test as `nonroot`.