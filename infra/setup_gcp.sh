#!/usr/bin/env bash
set -euo pipefail

# Idempotent GCP bootstrap script for datealex.love
# Provisions:
#   - Required GCP APIs
#   - Artifact Registry repository (us-west1)
#   - Firestore Native Mode database (nam5)
#   - GCS public media bucket (for media.datealex.love behind Cloudflare CDN)
#   - Least-privilege runtime SA (`datealex-runner`) and Cloud Build SA (`cloudbuild-deployer`)
#   - Secret Manager secret containers (populate values separately via stdin)
#   - Initial Cloud Run services (`datealex-app-main` & `datealex-app-staging`) + Custom Domain Mappings
#   - Cloud Build GitHub triggers for `main` and `staging`

: "${GCP_PROJECT_ID:?Set GCP_PROJECT_ID before running (e.g. export GCP_PROJECT_ID=my-project-id)}"
REGION="${REGION:-us-west1}"
FIRESTORE_LOCATION="${FIRESTORE_LOCATION:-nam5}"
AR_REPO="${AR_REPO:-datealex}"
PROD_DOMAIN="${PROD_DOMAIN:-datealex.love}"
STAGING_DOMAIN="${STAGING_DOMAIN:-staging.datealex.love}"
MEDIA_BUCKET="${MEDIA_BUCKET:-${GCP_PROJECT_ID}-datealex-media}"
GITHUB_OWNER="${GITHUB_OWNER:-alexander-nielson}"
GITHUB_REPO="${GITHUB_REPO:-date-alex}"
TURNSTILE_SITE_KEY="${TURNSTILE_SITE_KEY:-0x4AAAAAAGZGtyjuXz-F1kcQ}"

RUNNER_SA_NAME="datealex-runner"
RUNNER_SA="${RUNNER_SA_NAME}@${GCP_PROJECT_ID}.iam.gserviceaccount.com"

DEPLOYER_SA_NAME="cloudbuild-deployer"
DEPLOYER_SA="${DEPLOYER_SA_NAME}@${GCP_PROJECT_ID}.iam.gserviceaccount.com"

echo "==> Configuring project ${GCP_PROJECT_ID} (region=${REGION}, firestore=${FIRESTORE_LOCATION})"
gcloud config set project "${GCP_PROJECT_ID}"

echo "==> 1. Enabling required Google Cloud APIs..."
gcloud services enable \
  run.googleapis.com \
  firestore.googleapis.com \
  secretmanager.googleapis.com \
  storage.googleapis.com \
  artifactregistry.googleapis.com \
  cloudbuild.googleapis.com \
  iam.googleapis.com

echo "==> 2. Creating Artifact Registry repo (${AR_REPO} in ${REGION})..."
if ! gcloud artifacts repositories describe "${AR_REPO}" --location="${REGION}" >/dev/null 2>&1; then
  gcloud artifacts repositories create "${AR_REPO}" \
    --repository-format=docker \
    --location="${REGION}" \
    --description="Container images for datealex.love"
fi

echo "==> 3. Creating Firestore Native Mode database ((default) in ${FIRESTORE_LOCATION})..."
if ! gcloud firestore databases describe --database="(default)" >/dev/null 2>&1; then
  gcloud firestore databases create \
    --database="(default)" \
    --location="${FIRESTORE_LOCATION}" \
    --type=firestore-native
fi

echo "==> 4. Creating GCS media bucket (gs://${MEDIA_BUCKET})..."
if ! gcloud storage buckets describe "gs://${MEDIA_BUCKET}" >/dev/null 2>&1; then
  gcloud storage buckets create "gs://${MEDIA_BUCKET}" \
    --location="${REGION}" \
    --uniform-bucket-level-access
fi
gcloud storage buckets add-iam-policy-binding "gs://${MEDIA_BUCKET}" \
  --member="allUsers" \
  --role="roles/storage.objectViewer" >/dev/null

echo "==> 5. Creating least-privilege runtime SA (${RUNNER_SA})..."
if ! gcloud iam service-accounts describe "${RUNNER_SA}" >/dev/null 2>&1; then
  gcloud iam service-accounts create "${RUNNER_SA_NAME}" \
    --display-name="datealex Cloud Run Runtime SA"
fi

for role in roles/datastore.user roles/secretmanager.secretAccessor; do
  gcloud projects add-iam-policy-binding "${GCP_PROJECT_ID}" \
    --member="serviceAccount:${RUNNER_SA}" \
    --role="${role}" \
    --condition=None >/dev/null
done

echo "==> 6. Creating Cloud Build deployer SA (${DEPLOYER_SA})..."
if ! gcloud iam service-accounts describe "${DEPLOYER_SA}" >/dev/null 2>&1; then
  gcloud iam service-accounts create "${DEPLOYER_SA_NAME}" \
    --display-name="datealex Cloud Build Deployer SA"
fi

for role in roles/run.admin roles/artifactregistry.writer roles/logging.logWriter; do
  gcloud projects add-iam-policy-binding "${GCP_PROJECT_ID}" \
    --member="serviceAccount:${DEPLOYER_SA}" \
    --role="${role}" \
    --condition=None >/dev/null
done

# Restrict ServiceAccountUser permission strictly to datealex-runner (not project-wide)
gcloud iam service-accounts add-iam-policy-binding "${RUNNER_SA}" \
  --member="serviceAccount:${DEPLOYER_SA}" \
  --role="roles/iam.serviceAccountUser" \
  --condition=None >/dev/null

echo "==> 7. Creating Secret Manager secret shells (no secret values logged)..."
SECRETS=(
  CF_ORIGIN_SECRET
  TURNSTILE_SECRET_KEY
  ADMIN_SIGNING_SECRET
  ALEX_PHONE_NUMBER
  ALEX_ALERT_EMAIL
  RESEND_API_KEY
  PUSHOVER_APP_TOKEN
  PUSHOVER_USER_KEY
)

for secret_name in "${SECRETS[@]}"; do
  if ! gcloud secrets describe "${secret_name}" >/dev/null 2>&1; then
    gcloud secrets create "${secret_name}" --replication-policy="automatic"
  fi
done

# Ensure every secret has at least one version before initial Cloud Run deploy;
# verify before running `gcloud run deploy` in step 8.
MISSING_VERSIONS=0
for secret_name in "${SECRETS[@]}"; do
  if ! gcloud secrets versions list "${secret_name}" --limit=1 --format="value(name)" | grep -q .; then
    echo "    [ACTION NEEDED] Secret ${secret_name} has no versions yet."
    MISSING_VERSIONS=1
  fi
done

if [[ "${MISSING_VERSIONS}" -eq 1 ]]; then
  cat <<'EOF'

Populate all empty secrets safely via stdin (never commit or paste secrets into git), e.g.:
  printf '%s' 'REPLACE_WITH_64_CHAR_HEX' | gcloud secrets versions add CF_ORIGIN_SECRET --data-file=-
  printf '%s' 'REPLACE_WITH_64_CHAR_HEX' | gcloud secrets versions add ADMIN_SIGNING_SECRET --data-file=-
  printf '%s' 'REPLACE_WITH_TURNSTILE_SECRET' | gcloud secrets versions add TURNSTILE_SECRET_KEY --data-file=-
  printf '%s' '+1XXXXXXXXXX' | gcloud secrets versions add ALEX_PHONE_NUMBER --data-file=-
  printf '%s' 'alex@example.com' | gcloud secrets versions add ALEX_ALERT_EMAIL --data-file=-
  printf '%s' 're_...' | gcloud secrets versions add RESEND_API_KEY --data-file=-
  printf '%s' 'pushover_app_token' | gcloud secrets versions add PUSHOVER_APP_TOKEN --data-file=-
  printf '%s' 'pushover_user_key' | gcloud secrets versions add PUSHOVER_USER_KEY --data-file=-

Then re-run ./infra/setup_gcp.sh to complete Cloud Run deploy, domain mappings, and triggers.
EOF
  exit 0
fi

echo "==> 8. Building & deploying initial images for main & staging in ${REGION}..."
BOOTSTRAP_TAG="${REGION}-docker.pkg.dev/${GCP_PROJECT_ID}/${AR_REPO}/app:bootstrap"
gcloud builds submit --region="${REGION}" --tag "${BOOTSTRAP_TAG}" .

deploy_service() {
  local svc="$1"
  local env_name="$2"
  local base_url="$3"
  local collection="$4"

  gcloud run deploy "${svc}" \
    --image="${BOOTSTRAP_TAG}" \
    --region="${REGION}" \
    --platform=managed \
    --service-account="${RUNNER_SA}" \
    --min-instances=0 \
    --max-instances=3 \
    --cpu=1 \
    --memory=256Mi \
    --concurrency=80 \
    --timeout=60 \
    --allow-unauthenticated \
    --set-env-vars="ENV=${env_name},BASE_URL=${base_url},GCP_PROJECT_ID=${GCP_PROJECT_ID},FIRESTORE_DATABASE_ID=(default),FIRESTORE_COLLECTION=${collection},TURNSTILE_SITE_KEY=${TURNSTILE_SITE_KEY}" \
    --set-secrets="CF_ORIGIN_SECRET=CF_ORIGIN_SECRET:latest,TURNSTILE_SECRET_KEY=TURNSTILE_SECRET_KEY:latest,ADMIN_SIGNING_SECRET=ADMIN_SIGNING_SECRET:latest,ALEX_PHONE_NUMBER=ALEX_PHONE_NUMBER:latest,ALEX_ALERT_EMAIL=ALEX_ALERT_EMAIL:latest,RESEND_API_KEY=RESEND_API_KEY:latest,PUSHOVER_APP_TOKEN=PUSHOVER_APP_TOKEN:latest,PUSHOVER_USER_KEY=PUSHOVER_USER_KEY:latest"
}

deploy_service "datealex-app-main" "production" "https://${PROD_DOMAIN}" "threads"
deploy_service "datealex-app-staging" "staging" "https://${STAGING_DOMAIN}" "staging_threads"

echo "==> 9. Creating Cloud Run Custom Domain Mappings (${PROD_DOMAIN}, ${STAGING_DOMAIN})..."
if ! gcloud beta run domain-mappings describe --domain="${PROD_DOMAIN}" --region="${REGION}" >/dev/null 2>&1; then
  gcloud beta run domain-mappings create \
    --service="datealex-app-main" \
    --domain="${PROD_DOMAIN}" \
    --region="${REGION}"
fi
if ! gcloud beta run domain-mappings describe --domain="${STAGING_DOMAIN}" --region="${REGION}" >/dev/null 2>&1; then
  gcloud beta run domain-mappings create \
    --service="datealex-app-staging" \
    --domain="${STAGING_DOMAIN}" \
    --region="${REGION}"
fi

echo "==> 9b. Disabling default *.run.app URLs..."
gcloud run services update "datealex-app-main" --region="${REGION}" --no-default-url
gcloud run services update "datealex-app-staging" --region="${REGION}" --no-default-url

echo "==> 10. DNS records to enter in Cloudflare (start Grey-Cloud for ACME cert issuance):"
gcloud beta run domain-mappings describe --domain="${PROD_DOMAIN}" --region="${REGION}" --format="table(status.resourceRecords)"
gcloud beta run domain-mappings describe --domain="${STAGING_DOMAIN}" --region="${REGION}" --format="table(status.resourceRecords)"

echo "==> 11. Creating Cloud Build GitHub triggers in ${REGION} (2nd-gen repository)..."
SA_RESOURCE="projects/${GCP_PROJECT_ID}/serviceAccounts/${DEPLOYER_SA}"

REGIONAL_REPO=""
for conn in $(gcloud builds connections list --region="${REGION}" --format="value(name)" 2>/dev/null || true); do
  conn_id="${conn##*/}"
  while IFS=, read -r repo_path remote_uri; do
    if [[ "${remote_uri}" == *"${GITHUB_OWNER}/${GITHUB_REPO}"* ]]; then
      REGIONAL_REPO="${repo_path}"
      break
    fi
  done < <(gcloud builds repositories list --connection="${conn_id}" --region="${REGION}" --format="csv[no-heading](name,remoteUri)" 2>/dev/null || true)
  if [[ -n "${REGIONAL_REPO}" ]]; then
    break
  fi
done

if [[ -z "${REGIONAL_REPO}" ]]; then
  echo "    [NOTE] Link ${GITHUB_OWNER}/${GITHUB_REPO} under Cloud Build -> Repositories (2nd gen) in region ${REGION}, then re-run this script."
else
  MAIN_SUBS="_REGION=${REGION},_AR_REPO=${AR_REPO},_SERVICE_NAME=datealex-app-main,_ENV=production,_BASE_URL=https://${PROD_DOMAIN},_FIRESTORE_COLLECTION=threads"
  STAGING_SUBS="_REGION=${REGION},_AR_REPO=${AR_REPO},_SERVICE_NAME=datealex-app-staging,_ENV=staging,_BASE_URL=https://${STAGING_DOMAIN},_FIRESTORE_COLLECTION=staging_threads"
  if [[ -n "${TURNSTILE_SITE_KEY}" ]]; then
    MAIN_SUBS="${MAIN_SUBS},_TURNSTILE_SITE_KEY=${TURNSTILE_SITE_KEY}"
    STAGING_SUBS="${STAGING_SUBS},_TURNSTILE_SITE_KEY=${TURNSTILE_SITE_KEY}"
  fi

  if ! gcloud builds triggers describe "deploy-datealex-main" --region="${REGION}" >/dev/null 2>&1; then
    gcloud builds triggers create github \
      --name="deploy-datealex-main" \
      --region="${REGION}" \
      --repository="${REGIONAL_REPO}" \
      --branch-pattern="^main$" \
      --build-config="cloudbuild.yaml" \
      --service-account="${SA_RESOURCE}" \
      --substitutions="${MAIN_SUBS}"
  fi

  if ! gcloud builds triggers describe "deploy-datealex-staging" --region="${REGION}" >/dev/null 2>&1; then
    gcloud builds triggers create github \
      --name="deploy-datealex-staging" \
      --region="${REGION}" \
      --repository="${REGIONAL_REPO}" \
      --branch-pattern="^staging$" \
      --build-config="cloudbuild.yaml" \
      --service-account="${SA_RESOURCE}" \
      --substitutions="${STAGING_SUBS}"
  fi
fi

echo "==> Setup complete!"
