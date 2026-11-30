<#
.SYNOPSIS
  Idempotent native Windows PowerShell setup script for datealex.love on GCP.

.DESCRIPTION
  Provisions GCP APIs, Artifact Registry, Firestore Native Mode, GCS media bucket,
  least-privilege Service Accounts (`datealex-runner` & `cloudbuild-deployer`),
  Secret Manager secrets (with optional safe placeholder/generated values),
  Cloud Build GitHub triggers (`staging` -> `datealex-app-staging`, `main` -> `datealex-app-main`),
  and optional initial Cloud Run deploys + domain mappings.
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string]$ProjectId,

    [string]$Region = "us-west1",
    [string]$FirestoreLocation = "nam5",
    [string]$ArRepo = "datealex",
    [string]$ProdDomain = "datealex.love",
    [string]$StagingDomain = "staging.datealex.love",
    [string]$MediaBucket = "",
    [string]$GitHubOwner = "alexander-nielson",
    [string]$GitHubRepo = "date-alex",
    [string]$TurnstileSiteKey = "",

    [switch]$InitPlaceholders,
    [switch]$SkipInitialDeploy
)

$ErrorActionPreference = "Stop"

if ([string]::IsNullOrWhiteSpace($MediaBucket)) {
    $MediaBucket = "$ProjectId-datealex-media"
}

function Find-Gcloud {
    $cmd = Get-Command gcloud -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }

    $candidates = @(
        "$env:LOCALAPPDATA\Google\Cloud SDK\google-cloud-sdk\bin",
        "${env:ProgramFiles(x86)}\Google\Cloud SDK\google-cloud-sdk\bin",
        "$env:ProgramFiles\Google\Cloud SDK\google-cloud-sdk\bin"
    )
    foreach ($dir in $candidates) {
        $exe = Join-Path $dir "gcloud.cmd"
        if (Test-Path $exe) {
            $env:PATH = "$dir;$env:PATH"
            return $exe
        }
    }
    throw "gcloud CLI not found. Install Google Cloud SDK ('winget install Google.CloudSDK') and re-run."
}

function Invoke-Gcloud {
    param([Parameter(ValueFromRemainingArguments = $true)][string[]]$Args)
    & gcloud @Args
    if ($LASTEXITCODE -ne 0) {
        throw "gcloud failed (exit $LASTEXITCODE): gcloud $($Args -join ' ')"
    }
}

function Test-Gcloud {
    param([Parameter(ValueFromRemainingArguments = $true)][string[]]$Args)
    $prev = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    & gcloud @Args *> $null
    $ok = ($LASTEXITCODE -eq 0)
    $ErrorActionPreference = $prev
    return $ok
}

function Add-SecretVersionFromString {
    param(
        [string]$SecretName,
        [string]$Value
    )
    $tmp = [System.IO.Path]::GetTempFileName()
    try {
        [System.IO.File]::WriteAllText($tmp, $Value, [System.Text.UTF8Encoding]::new($false))
        Invoke-Gcloud secrets versions add $SecretName --data-file=$tmp --quiet
    } finally {
        Remove-Item -Path $tmp -Force -ErrorAction SilentlyContinue
    }
}

function New-HexSecret32 {
    $bytes = New-Object byte[] 32
    $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
    try {
        $rng.GetBytes($bytes)
    } finally {
        $rng.Dispose()
    }
    return ([System.BitConverter]::ToString($bytes)).Replace("-", "").ToLowerInvariant()
}

$null = Find-Gcloud

Write-Host "==> Checking gcloud authentication..." -ForegroundColor Cyan
$activeAccount = (& gcloud auth list --filter="status:ACTIVE" --format="value(account)") | Select-Object -First 1
if ([string]::IsNullOrWhiteSpace($activeAccount)) {
    Write-Host "No active gcloud account found; launching browser login..." -ForegroundColor Yellow
    Invoke-Gcloud auth login
}
Write-Host "    Active account: $((& gcloud auth list --filter='status:ACTIVE' --format='value(account)') | Select-Object -First 1)"

Write-Host "==> Setting project: $ProjectId (region=$Region, firestore=$FirestoreLocation)" -ForegroundColor Cyan
Invoke-Gcloud config set project $ProjectId --quiet

$RunnerSAName = "datealex-runner"
$RunnerSA = "$RunnerSAName@$ProjectId.iam.gserviceaccount.com"
$DeployerSAName = "cloudbuild-deployer"
$DeployerSA = "$DeployerSAName@$ProjectId.iam.gserviceaccount.com"

Write-Host "==> 1. Enabling required Google Cloud APIs..." -ForegroundColor Cyan
Invoke-Gcloud services enable `
    run.googleapis.com `
    firestore.googleapis.com `
    secretmanager.googleapis.com `
    storage.googleapis.com `
    artifactregistry.googleapis.com `
    cloudbuild.googleapis.com `
    iam.googleapis.com

Write-Host "==> 2. Ensuring Artifact Registry repository ($ArRepo in $Region)..." -ForegroundColor Cyan
if (-not (Test-Gcloud artifacts repositories describe $ArRepo --location=$Region)) {
    Invoke-Gcloud artifacts repositories create $ArRepo `
        --repository-format=docker `
        --location=$Region `
        --description="Container images for datealex.love"
}

Write-Host "==> 3. Ensuring Firestore Native Mode database ((default) in $FirestoreLocation)..." -ForegroundColor Cyan
if (-not (Test-Gcloud firestore databases describe --database="(default)")) {
    Invoke-Gcloud firestore databases create `
        --database="(default)" `
        --location=$FirestoreLocation `
        --type=firestore-native
}

Write-Host "==> 4. Ensuring GCS media bucket (gs://$MediaBucket)..." -ForegroundColor Cyan
if (-not (Test-Gcloud storage buckets describe "gs://$MediaBucket")) {
    Invoke-Gcloud storage buckets create "gs://$MediaBucket" `
        --location=$Region `
        --uniform-bucket-level-access
}
Invoke-Gcloud storage buckets add-iam-policy-binding "gs://$MediaBucket" `
    --member="allUsers" `
    --role="roles/storage.objectViewer" --quiet | Out-Null

Write-Host "==> 5. Ensuring least-privilege runtime SA ($RunnerSA)..." -ForegroundColor Cyan
if (-not (Test-Gcloud iam service-accounts describe $RunnerSA)) {
    Invoke-Gcloud iam service-accounts create $RunnerSAName --display-name="datealex Cloud Run Runtime SA"
}
foreach ($role in @("roles/datastore.user", "roles/secretmanager.secretAccessor")) {
    Invoke-Gcloud projects add-iam-policy-binding $ProjectId `
        --member="serviceAccount:$RunnerSA" `
        --role=$role --quiet | Out-Null
}

Write-Host "==> 6. Ensuring Cloud Build deployer SA ($DeployerSA)..." -ForegroundColor Cyan
if (-not (Test-Gcloud iam service-accounts describe $DeployerSA)) {
    Invoke-Gcloud iam service-accounts create $DeployerSAName --display-name="datealex Cloud Build Deployer SA"
}
foreach ($role in @("roles/run.admin", "roles/artifactregistry.writer", "roles/logging.logWriter")) {
    Invoke-Gcloud projects add-iam-policy-binding $ProjectId `
        --member="serviceAccount:$DeployerSA" `
        --role=$role --quiet | Out-Null
}
Invoke-Gcloud iam service-accounts add-iam-policy-binding $RunnerSA `
    --member="serviceAccount:$DeployerSA" `
    --role="roles/iam.serviceAccountUser" --quiet | Out-Null

Write-Host "==> 7. Ensuring Secret Manager secrets..." -ForegroundColor Cyan
$Secrets = @(
    "CF_ORIGIN_SECRET",
    "TURNSTILE_SECRET_KEY",
    "ADMIN_SIGNING_SECRET",
    "ALEX_PHONE_NUMBER",
    "ALEX_ALERT_EMAIL",
    "RESEND_API_KEY",
    "PUSHOVER_APP_TOKEN",
    "PUSHOVER_USER_KEY"
)

foreach ($secretName in $Secrets) {
    if (-not (Test-Gcloud secrets describe $secretName)) {
        Invoke-Gcloud secrets create $secretName --replication-policy="automatic"
    }
}

$MissingVersions = @()
foreach ($secretName in $Secrets) {
    $prev = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    $ver = (& gcloud secrets versions list $secretName --limit=1 --format="value(name)" 2>$null) | Select-Object -First 1
    $ErrorActionPreference = $prev
    if ([string]::IsNullOrWhiteSpace($ver)) {
        if ($InitPlaceholders) {
            if ($secretName -eq "CF_ORIGIN_SECRET") {
                $generatedOrigin = New-HexSecret32
                Add-SecretVersionFromString -SecretName $secretName -Value $generatedOrigin
                Write-Host ""
                Write-Host "  [GENERATED] CF_ORIGIN_SECRET (save this for Cloudflare Transform Rule):" -ForegroundColor Green
                Write-Host "  $generatedOrigin" -ForegroundColor Yellow
                Write-Host ""
            } elseif ($secretName -eq "ADMIN_SIGNING_SECRET") {
                $generatedAdmin = New-HexSecret32
                Add-SecretVersionFromString -SecretName $secretName -Value $generatedAdmin
                Write-Host "  [GENERATED] ADMIN_SIGNING_SECRET (stored safely in Secret Manager)." -ForegroundColor Green
            } else {
                Add-SecretVersionFromString -SecretName $secretName -Value "DISABLED"
                Write-Host "  [PLACEHOLDER] $secretName set to DISABLED (replace whenever ready)." -ForegroundColor DarkYellow
            }
        } else {
            $MissingVersions += $secretName
        }
    }
}

if ($MissingVersions.Count -gt 0) {
    Write-Host ""
    Write-Host "Some secrets have no versions yet: $($MissingVersions -join ', ')" -ForegroundColor Yellow
    Write-Host "Either re-run with -InitPlaceholders to auto-generate CF_ORIGIN_SECRET / ADMIN_SIGNING_SECRET and set DISABLED placeholders, OR populate them manually:" -ForegroundColor Yellow
    Write-Host '  "VALUE" | gcloud secrets versions add SECRET_NAME --data-file=-'
    return
}

Write-Host "==> 8. Creating Cloud Build GitHub triggers (staging & main)..." -ForegroundColor Cyan
$SaResource = "projects/$ProjectId/serviceAccounts/$DeployerSA"

if (-not (Test-Gcloud builds triggers describe "deploy-datealex-staging")) {
    $prev = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    & gcloud builds triggers create github `
        --name="deploy-datealex-staging" `
        --repo-owner=$GitHubOwner `
        --repo-name=$GitHubRepo `
        --branch-pattern="^staging$" `
        --build-config="cloudbuild.yaml" `
        --service-account=$SaResource `
        --substitutions="_REGION=$Region,_AR_REPO=$ArRepo,_SERVICE_NAME=datealex-app-staging,_ENV=staging,_BASE_URL=https://$StagingDomain,_FIRESTORE_COLLECTION=staging_threads,_TURNSTILE_SITE_KEY=$TurnstileSiteKey"
    $stagingTriggerExit = $LASTEXITCODE
    $ErrorActionPreference = $prev
    if ($stagingTriggerExit -ne 0) {
        Write-Host ""
        Write-Host "[ACTION NEEDED] Connect GitHub repo $GitHubOwner/$GitHubRepo in GCP Console:" -ForegroundColor Yellow
        Write-Host "  https://console.cloud.google.com/cloud-build/triggers/connect?project=$ProjectId" -ForegroundColor Cyan
        Write-Host "Select 'GitHub (Cloud Build GitHub App)', authorize $GitHubOwner/$GitHubRepo, then re-run this script!" -ForegroundColor Yellow
    }
}

if (-not (Test-Gcloud builds triggers describe "deploy-datealex-main")) {
    $prev = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    & gcloud builds triggers create github `
        --name="deploy-datealex-main" `
        --repo-owner=$GitHubOwner `
        --repo-name=$GitHubRepo `
        --branch-pattern="^main$" `
        --build-config="cloudbuild.yaml" `
        --service-account=$SaResource `
        --substitutions="_REGION=$Region,_AR_REPO=$ArRepo,_SERVICE_NAME=datealex-app-main,_ENV=production,_BASE_URL=https://$ProdDomain,_FIRESTORE_COLLECTION=threads,_TURNSTILE_SITE_KEY=$TurnstileSiteKey"
    $ErrorActionPreference = $prev
}

if ($SkipInitialDeploy) {
    Write-Host ""
    Write-Host "==> Skipping initial manual deploy (-SkipInitialDeploy set)." -ForegroundColor Cyan
    Write-Host "    Next: push 'staging' to GitHub ('git push -u origin staging') to trigger Cloud Build for datealex-app-staging!" -ForegroundColor Green
    return
}

Write-Host "==> 9. Building & deploying initial images..." -ForegroundColor Cyan
$BootstrapTag = "$Region-docker.pkg.dev/$ProjectId/$ArRepo/app:bootstrap"
Invoke-Gcloud builds submit --tag $BootstrapTag .

function Deploy-Service {
    param([string]$Service, [string]$EnvName, [string]$BaseUrl, [string]$Collection)
    Invoke-Gcloud run deploy $Service `
        --image=$BootstrapTag `
        --region=$Region `
        --platform=managed `
        --service-account=$RunnerSA `
        --min-instances=0 `
        --max-instances=3 `
        --cpu=1 `
        --memory=256Mi `
        --concurrency=80 `
        --timeout=60 `
        --allow-unauthenticated `
        --set-env-vars="ENV=$EnvName,BASE_URL=$BaseUrl,GCP_PROJECT_ID=$ProjectId,FIRESTORE_DATABASE_ID=(default),FIRESTORE_COLLECTION=$Collection,TURNSTILE_SITE_KEY=$TurnstileSiteKey" `
        --set-secrets="CF_ORIGIN_SECRET=CF_ORIGIN_SECRET:latest,TURNSTILE_SECRET_KEY=TURNSTILE_SECRET_KEY:latest,ADMIN_SIGNING_SECRET=ADMIN_SIGNING_SECRET:latest,ALEX_PHONE_NUMBER=ALEX_PHONE_NUMBER:latest,ALEX_ALERT_EMAIL=ALEX_ALERT_EMAIL:latest,RESEND_API_KEY=RESEND_API_KEY:latest,PUSHOVER_APP_TOKEN=PUSHOVER_APP_TOKEN:latest,PUSHOVER_USER_KEY=PUSHOVER_USER_KEY:latest"
}

Deploy-Service "datealex-app-staging" "staging" "https://$StagingDomain" "staging_threads"

if (-not (Test-Gcloud beta run domain-mappings describe --domain=$StagingDomain --region=$Region)) {
    Invoke-Gcloud beta run domain-mappings create --service="datealex-app-staging" --domain=$StagingDomain --region=$Region
}
Invoke-Gcloud run services update "datealex-app-staging" --region=$Region --no-default-url

Write-Host "==> Setup complete!" -ForegroundColor Green

