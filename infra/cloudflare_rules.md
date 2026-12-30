# Cloudflare DNS, WAF, Transform Header & Cache Setup (`datealex.love`)

This runbook pairs with [`infra/setup_gcp.sh`](./setup_gcp.sh) to put **Cloudflare Proxied DNS + WAF** in front of **`datealex-app-main`** (`datealex.love`) and **`datealex-app-staging`** (`staging.datealex.love`) with zero Cloud Load Balancer cost.

---

## 1. Initial DNS Records & Adding the `staging` Subdomain (Grey-Cloud Bootstrap)

In the Cloudflare Dashboard for `datealex.love` -> **DNS -> Records**:

1. **Production Root (`datealex.love` -> `datealex-app-main`):**
   - Run `gcloud beta run domain-mappings describe --domain=datealex.love --region=us-west1` and add every returned `A` and `AAAA` record with **Name: `@`**.
   - Set Proxy Status to **DNS only (Grey Cloud)** initially so Google Cloud Run can complete ACME HTTP-01 verification and issue its managed TLS certificate.

2. **Staging Subdomain (`staging.datealex.love` -> `datealex-app-staging`):**
   - Click **Add record**:
     - **Type:** `CNAME`
     - **Name:** `staging`
     - **Target:** `ghs.googlehosted.com` *(or exact `rrdata` returned by `domain-mappings describe`)*
     - **Proxy status:** Start as **DNS only (Grey Cloud)**.

3. **Wait for Cloud Run Managed TLS Certificates (~5–15 mins):**
   ```bash
   gcloud beta run domain-mappings describe --domain=datealex.love --region=us-west1 --format="value(status.conditions)"
   gcloud beta run domain-mappings describe --domain=staging.datealex.love --region=us-west1 --format="value(status.conditions)"
   ```
   Once both show `CertificateProvisioned=True` and `Ready=True`, continue to Section 2.

---

## 2. Switch to Orange-Cloud Proxied + `Full (Strict)` SSL/TLS

1. Flip all `@` (`A`/`AAAA`) records and the `staging` (`CNAME`) record in Cloudflare DNS from **Grey Cloud** to **Proxied (Orange Cloud)**.
2. Go to **SSL/TLS -> Overview** and set encryption mode to **`Full (strict)`**.
3. **Keep ACME Certificate Renewals Unblocked:**
   - Go to **Rules -> Configuration Rules** (or Page Rules) and add a rule matching `starts_with(http.request.uri.path, "/.well-known/acme-challenge/")`:
     - Disable Automatic HTTPS Rewrites / Always Use HTTPS / Browser Integrity Check so Cloud Run certificate renewals succeed seamlessly behind Orange Cloud.

---

## 3. Origin Secret Header Injection (`X-Origin-Secret`)

Both `datealex-app-main` (`ENV=production`) and `datealex-app-staging` (`ENV=staging`) reject requests missing the exact `X-Origin-Secret` header with **`403 Forbidden`** (except `/healthz`).

*(Cloudflare reserves `cf-*` and `x-cf-*` prefixes in Transform Rules, so we use `X-Origin-Secret`.)*

1. Go to **Rules -> Overview -> `+ Create rule` -> `Request Header Transform Rule`** *(make sure it says **Modify request header**, not Response header)*.
2. **Rule name:** `Inject Origin Secret for datealex`
3. **When incoming requests match (Custom filter expression):**
   ```text
   (http.host in {"datealex.love" "staging.datealex.love"})
   ```
4. **Modify request header -> Set static:**
   - **Header name:** `X-Origin-Secret`
   - **Value:** *exact raw 64-char secret stored in GCP Secret Manager `CF_ORIGIN_SECRET` (no leading `=`)*

---

## 4. Cloudflare WAF Custom Rules (Geo-Challenge & Abuse Defense)

1. Go to **Security -> WAF -> Custom rules -> Create rule**.
2. **Rule name:** `Challenge Non-US/CA Form Submissions`
3. **Expression:**
   ```text
   (http.host in {"datealex.love" "staging.datealex.love"}) and
   (http.request.method eq "POST") and
   (starts_with(http.request.uri.path, "/submit/") or starts_with(http.request.uri.path, "/scroll/")) and
   (not ip.src.country in {"US" "CA"})
   ```
4. **Action:** `Managed Challenge`
5. *(Optional Free Tier Rate Limit Backstop)* Under **Security -> WAF -> Rate limiting rules**, add a rule on `POST /submit/*` matching IP > 5 requests / 10 seconds -> `Block` (complements the Go `3 POSTs / 15 mins / IP` limiter).

---

## 5. Optional: Lock Down `staging.datealex.love` with Zero Trust Access

If you want `staging.datealex.love` accessible only to you before merging changes to `main`:
1. Open **Zero Trust -> Access -> Applications -> Add an application -> Self-hosted**.
2. **Application domain:** `staging.datealex.love`
3. **Policy:** Allow -> **Emails** -> your personal email address (uses free Email OTP login; zero cost up to 50 users).

---

## 6. Media CDN (`media.datealex.love` -> GCS Bucket)

For `https://media.datealex.love/alex-portrait.webp` and `https://media.datealex.love/intro.mp4`:
1. Either name your GCS bucket `media.datealex.love` (requires domain verification in Google Search Console) OR create a **CNAME** `media -> c.storage.googleapis.com` paired with a Cloudflare **URL Rewrite Transform Rule** rewriting host/path to `/storage/v1/b/<MEDIA_BUCKET>/o/...` (or public bucket `media.datealex.love` CNAME `media -> c.storage.googleapis.com` Proxied).
2. Add a **Cache Rule** matching `http.host eq "media.datealex.love"`:
   - **Cache eligibility:** `Eligible for cache`
   - **Edge TTL:** Ignore cache-control header and use this TTL -> `1 year`
   - **Browser TTL:** `Respect origin` (or `1 year`), and set GCS object metadata `Cache-Control: public, max-age=31536000, immutable`.

---

## 7. Transactional Email (`raven@datealex.love` via Resend)

1. In **Resend -> Domains**, add `datealex.love`.
2. Copy Resend's **SPF (`TXT`)**, **DKIM (`TXT`)**, and **MX** records into Cloudflare DNS (**DNS only / Grey Cloud**).
3. Add a **DMARC** TXT record on `_dmarc`: `v=DMARC1; p=quarantine; rua=mailto:postmaster@datealex.love`.
4. Enable **Cloudflare Email Routing** on `datealex.love` if you want replies to `raven@datealex.love` forwarded directly to your private inbox.
