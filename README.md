# 🔍 DriftSense — Enterprise Terraform Drift Detection CLI

> Detect unauthorized infrastructure changes before they become incidents.

DriftSense is a zero-dependency Go CLI that automatically detects manual changes ("drift") made to your Terraform-managed infrastructure. It compares the live state of your infrastructure against your Terraform code and produces a human-readable drift report with actionable remediation steps.

---

## 📑 Table of Contents

- [Why DriftSense?](#-why-driftsense)
- [Architecture & Enterprise Features](#-architecture--enterprise-features)
- [Prerequisites](#-prerequisites)
- [Project Structure](#-project-structure)
- [Configuration](#️-configuration)
- [Quick Start (Local Demo)](#-quick-start-local-demo)
- [Building the Executable](#-building-the-executable)
- [Real-World Usage with Cloud Providers](#-real-world-usage-with-cloud-providers)
- [CI/CD Integration](#-cicd-integration)
- [Drift Report Reference](#-drift-report-reference)
- [Testing Guide](#-testing-guide)
- [Known Limitations & Caveats](#-known-limitations--caveats)
- [Enterprise Roadmap](#-enterprise-roadmap)
- [License](#-license)

---

## 💡 Why DriftSense?

In enterprise environments, infrastructure drift is a **silent killer**:

| Problem | Impact |
|---|---|
| An engineer SSHs into prod and changes a security group rule | Compliance violation, untracked attack surface |
| Someone modifies an S3 bucket policy via AWS Console | Data exposure risk, audit failure |
| A load balancer config is tweaked during an incident and never reverted | Inconsistency between environments |

DriftSense catches these by running `terraform plan` programmatically and parsing the JSON output to produce clear, actionable reports — before these changes snowball into outages or security incidents.

---

## 🏗 Architecture

```
┌──────────────────────────────────────────────────────┐
│                    DriftSense CLI                    │
│                     (main.go)                        │
├──────────────────────────────────────────────────────┤
│                                                      │
│  1. Auto-install Terraform binary (hc-install)       │
│  2. terraform init (tfexec)                          │
│  3. terraform plan -out=tfplan (tfexec)              │
│  4. Parse plan JSON (terraform-json)                 │
│  5. Generate human-readable drift report             │
│                                                      │
├──────────────────────────────────────────────────────┤
│              HashiCorp Official SDKs                 │
│  ┌─────────────┐ ┌────────────┐ ┌────────────────┐  │
│  │  hc-install  │ │  tf-exec   │ │ terraform-json │  │
│  └─────────────┘ └────────────┘ └────────────────┘  │
└──────────────────────────────────────────────────────┘
         │                │                │
         ▼                ▼                ▼
   Auto-downloads    Runs terraform    Parses plan
   terraform binary  init/plan/apply   output as JSON
```

**Key design decisions:**
- **Zero external dependencies** — The CLI auto-downloads the Terraform binary at runtime using HashiCorp's official `hc-install` SDK. No need to pre-install Terraform on CI runners or developer machines.
- **Read-only by default** — DriftSense only runs `terraform plan`. It never modifies infrastructure.
- **Structured output** — The plan is parsed as structured JSON (via `terraform-json`), not scraped from CLI text output. This is stable across Terraform versions.

---

## ✅ Prerequisites

| Tool | Version | Required |
|---|---|---|
| Go | 1.21+ | Yes |
| Terraform | Any | No — auto-installed at runtime |
| Git | Any | Optional — for version control |

---

## 📁 Project Structure

```
terraform-drift-detection/
├── main.go              # Core CLI entrypoint
├── config.go            # YAML configuration parsing
├── notifier.go          # SMTP Email alerting
├── report_json.go       # Structured JSON generation
├── driftsense.yaml      # Default Configuration File
├── apply_baseline.go    # Helper — applies Terraform to create initial state
├── go.mod               # Go module definition
├── go.sum               # Dependency checksums
├── .gitignore           # Excludes generated/temporary files
├── README.md            # This documentation
├── mock_infra/          # Local test environment (Target 1)
└── app_infra/           # Local test environment (Target 2)
```

**Generated at runtime (git-ignored):**
```
reports/                         # Drift report output directory
├── drift-report_TARGET_TIMESTAMP.md     # Markdown reports
├── drift-report_TARGET_TIMESTAMP.json   # Structured JSON reports

mock_infra/
├── .terraform/              # Provider cache
├── .terraform.lock.hcl      # Dependency lock
├── terraform.tfstate        # State file
├── tfplan                   # Binary plan output
```

---

## ⚙️ Configuration

DriftSense is configured via a `driftsense.yaml` file, which allows you to define multiple targets, specify output formats, and configure email alerts.

**Example `driftsense.yaml`**:
```yaml
global:
  cache_dir: "~/.driftsense/cache"
  output_formats: 
    - console
    - markdown
    - json
  report_dir: "./reports"

targets:
  - name: "core-infra"
    directory: "./mock_infra"
  - name: "app-infra"
    directory: "./app_infra"

notifications:
  email:
    enabled: true
    smtp_server: "smtp.example.com"
    smtp_port: 587
    from_address: "driftsense@example.com"
    to_addresses: 
      - "devops-alerts@example.com"
```
*(Note: When email alerts are enabled, ensure the `SMTP_PASSWORD` environment variable is set).*

**CLI Overrides**:
You can override the configuration for ad-hoc checks using CLI flags:
```powershell
# Specify a different config file
driftsense --config ./custom.yaml

# Run against a specific directory (ignores targets in YAML)
driftsense --dir ./my_infra

# Override output formats
driftsense --output json,console
```

---

## 🚀 Quick Start (Local Demo)

This demo uses the `hashicorp/local` provider so you can test drift detection **without any cloud accounts**.

### Step 1: Clone & Install Dependencies

```powershell
cd d:\PROJECTS\2026\terraform-drift-detection
go mod download
```

### Step 2: Apply the Baseline

This creates the initial Terraform state and managed files:

```powershell
go run apply_baseline.go
```

**Expected output:**
```
Applying baseline...
Baseline applied.
```

### Step 3: Verify No Drift Exists

```powershell
go run main.go
```

**Expected output:**
```
🚀 Starting DriftSense...
📦 Ensuring Terraform is installed...
✅ Terraform installed at: C:\Users\...\terraform.exe
🔄 Running 'terraform init'...
✅ Environment Initialized.

🔍 Checking for Drift...
🎉 No drift detected! Your infrastructure matches your code perfectly.
📄 Report saved to: reports\drift-report_2026-06-27_20-14-29.md
```

### Step 4: Simulate Drift (The "Manual Change")

Manually tamper with a Terraform-managed file:

```powershell
echo "Someone changed this in production!" > mock_infra\managed_file.txt
```

### Step 5: Detect the Drift

```powershell
go run main.go
```

**Expected output:**
```
🚀 Starting DriftSense...
...
🔍 Checking for Drift...
⚠️  DRIFT DETECTED! Manual changes were made outside of Terraform.

📋 DRIFT SUMMARY:
  • local_file.test_drift                    → CREATE (missing from state)

  Total drifted resources: 1

💡 Quick Remediation:
   terraform apply    — overwrite manual changes, sync infra to code
   terraform plan     — preview what Terraform will change

📄 Full drift report saved to: reports\drift-report_2026-06-27_20-13-36.md
   Open the report file for attribute-level changes and remediation steps.
```

The generated Markdown report contains:
- **Summary table** — total resources scanned, count by action type
- **Per-resource breakdown** — attribute-level before/after diffs
- **Sensitive value redaction** — automatically hides sensitive attributes
- **Two-way remediation** — instructions to sync infra-to-code OR code-to-infra

### Step 6: Fix the Drift

Re-apply baseline to restore the correct state:

```powershell
go run apply_baseline.go
```

---

## 🔨 Building the Executable

Compile DriftSense into a standalone binary that can be distributed without requiring Go:

### Windows

```powershell
go build -o driftsense.exe
```

### Linux / macOS

```bash
# Linux
GOOS=linux GOARCH=amd64 go build -o driftsense main.go

# macOS (Apple Silicon)
GOOS=darwin GOARCH=arm64 go build -o driftsense main.go

# macOS (Intel)
GOOS=darwin GOARCH=amd64 go build -o driftsense main.go
```

### Cross-compile all platforms from Windows PowerShell

```powershell
# Linux
$env:GOOS="linux"; $env:GOARCH="amd64"; go build -o driftsense-linux main.go

# macOS
$env:GOOS="darwin"; $env:GOARCH="arm64"; go build -o driftsense-macos main.go

# Reset to Windows
$env:GOOS="windows"; $env:GOARCH="amd64"; go build -o driftsense.exe main.go
```

### Run the compiled binary

```powershell
.\driftsense.exe
```

> **Note:** The compiled binary still auto-downloads Terraform at runtime via `hc-install`. The target machine needs internet access on first run.

---

## ☁️ Real-World Usage with Cloud Providers

The `mock_infra/` directory uses the `hashicorp/local` provider for safe local testing. To use DriftSense with **real cloud infrastructure**, replace the Terraform configuration with your actual provider.

### Example: AWS

Create or replace `mock_infra/main.tf` with:

```hcl
terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.0"
    }
  }

  # IMPORTANT: Use a remote backend for real-world usage
  backend "s3" {
    bucket = "my-company-terraform-state"
    key    = "prod/terraform.tfstate"
    region = "us-east-1"
  }
}

provider "aws" {
  region = "us-east-1"
}

resource "aws_instance" "web_server" {
  ami           = "ami-0c02fb55956c7d316"  # Amazon Linux 2
  instance_type = "t3.micro"

  tags = {
    Name        = "WebServer"
    ManagedBy   = "Terraform"
    Environment = "Production"
  }
}

resource "aws_s3_bucket" "data_lake" {
  bucket = "my-company-data-lake-prod"

  tags = {
    Name        = "DataLake"
    ManagedBy   = "Terraform"
    Environment = "Production"
  }
}
```

### Example: Azure

```hcl
terraform {
  required_providers {
    azurerm = {
      source  = "hashicorp/azurerm"
      version = "~> 3.0"
    }
  }

  backend "azurerm" {
    resource_group_name  = "terraform-state-rg"
    storage_account_name = "tfstatestorage"
    container_name       = "tfstate"
    key                  = "prod.terraform.tfstate"
  }
}

provider "azurerm" {
  features {}
}

resource "azurerm_resource_group" "main" {
  name     = "production-rg"
  location = "East US"
}
```

### Example: GCP

```hcl
terraform {
  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 5.0"
    }
  }

  backend "gcs" {
    bucket = "my-company-terraform-state"
    prefix = "prod"
  }
}

provider "google" {
  project = "my-gcp-project-id"
  region  = "us-central1"
}

resource "google_compute_instance" "web_server" {
  name         = "web-server"
  machine_type = "e2-medium"
  zone         = "us-central1-a"

  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-11"
    }
  }

  network_interface {
    network = "default"
  }
}
```

### Authentication

| Provider | How to authenticate |
|---|---|
| **AWS** | Set `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY` env vars, or use `aws configure` |
| **Azure** | Run `az login`, or set `ARM_CLIENT_ID`, `ARM_CLIENT_SECRET`, `ARM_TENANT_ID`, `ARM_SUBSCRIPTION_ID` |
| **GCP** | Run `gcloud auth application-default login`, or set `GOOGLE_APPLICATION_CREDENTIALS` |

### Testing Drift with AWS (Real-World Example)

```powershell
# 1. Apply baseline
go run apply_baseline.go

# 2. Make a manual change via AWS Console
#    e.g., add a tag to the EC2 instance, change a security group rule

# 3. Detect drift
go run main.go
#    Expected: action [update] — "Resource exists but its attributes have drifted"

# 4. Fix the drift
go run apply_baseline.go
```

---

## 🔄 CI/CD Integration

### GitHub Actions — Nightly Drift Check

Create `.github/workflows/drift-check.yml`:

```yaml
name: "Nightly Drift Check"

on:
  schedule:
    - cron: "0 6 * * *"  # Every day at 6:00 AM UTC (midnight CST)
  workflow_dispatch:       # Allow manual triggers

permissions:
  issues: write            # To create issues on drift

jobs:
  drift-check:
    name: "Check for Infrastructure Drift"
    runs-on: ubuntu-latest

    steps:
      - name: Checkout code
        uses: actions/checkout@v4

      - name: Set up Go
        uses: actions/setup-go@v5
        with:
          go-version: "1.21"

      - name: Build DriftSense
        run: go build -o driftsense main.go

      - name: Configure Cloud Credentials
        # Example for AWS - adjust for your provider
        env:
          AWS_ACCESS_KEY_ID: ${{ secrets.AWS_ACCESS_KEY_ID }}
          AWS_SECRET_ACCESS_KEY: ${{ secrets.AWS_SECRET_ACCESS_KEY }}
          AWS_REGION: us-east-1
        run: echo "Credentials configured"

      - name: Run Drift Detection
        id: drift
        run: |
          OUTPUT=$(./driftsense 2>&1) || true
          echo "$OUTPUT"
          if echo "$OUTPUT" | grep -q "DRIFT DETECTED"; then
            echo "drift_found=true" >> $GITHUB_OUTPUT
            echo "$OUTPUT" > drift_report.txt
          else
            echo "drift_found=false" >> $GITHUB_OUTPUT
          fi

      - name: Create GitHub Issue on Drift
        if: steps.drift.outputs.drift_found == 'true'
        uses: actions/github-script@v7
        with:
          script: |
            const fs = require('fs');
            const report = fs.readFileSync('drift_report.txt', 'utf8');
            await github.rest.issues.create({
              owner: context.repo.owner,
              repo: context.repo.repo,
              title: 'Infrastructure Drift Detected',
              body: '## Drift Report\n\n```\n' + report + '\n```\n\n**Action Required:** Review and run `terraform apply` to reconcile.',
              labels: ['drift', 'infrastructure', 'urgent']
            });
```

### Slack / Teams Webhook (Future Enhancement)

```powershell
# Future: Run with webhook notification
.\driftsense.exe --webhook-url https://hooks.slack.com/services/T.../B.../xxx
```

---

## 📋 Drift Report Reference

DriftSense detects and clearly explains every type of Terraform action:

| Action | Meaning | Example Cause |
|---|---|---|
| `[create]` | Resource missing from state | File deleted, resource removed from console, provider uses content-based IDs (e.g., `local_file`) |
| `[update]` | Attributes drifted, will update in-place | Tag changed via console, security group rule modified manually |
| `[delete]` | Resource in state but removed from config | Resource block deleted from `.tf` file |
| `[delete, create]` | Resource must be replaced | Immutable attribute changed (e.g., AMI ID on EC2) |

### Understanding `[create]` vs `[update]` with the Local Provider

The `hashicorp/local` provider uses the **SHA1 hash of file content** as the resource ID. When you manually edit a file:

1. The content hash changes, so the resource ID changes
2. Terraform can't find the resource with the old ID during state refresh
3. Terraform plans to **create** (not update) the resource

**With real cloud providers** (AWS, Azure, GCP), resource IDs are stable (e.g., `i-abc123`), so modifying attributes shows as `[update]` — which is the behavior you would expect in production.

---

## 🧪 Testing Guide

### Local Testing (No Cloud Required)

These tests use the bundled `mock_infra/` with the `hashicorp/local` provider.

#### Test 1: Clean State — No Drift

```powershell
go run apply_baseline.go
go run main.go
# Expected: "No drift detected!"
```

#### Test 2: Content Drift — File Modified

```powershell
go run apply_baseline.go
echo "unauthorized change" > mock_infra\managed_file.txt
go run main.go
# Expected: "DRIFT DETECTED!" with action [create] for local_file.test_drift
```

#### Test 3: File Deleted — Resource Destroyed

```powershell
go run apply_baseline.go
del mock_infra\managed_file.txt
go run main.go
# Expected: "DRIFT DETECTED!" with action [create] for local_file.test_drift
```

#### Test 4: New Resource Added to Config

```powershell
# Add a new resource block to mock_infra/main.tf, then:
go run main.go
# Expected: Drift detected for the new resource (needs to be created)
go run apply_baseline.go   # Apply to create it
go run main.go
# Expected: "No drift detected!"
```

#### Test 5: Resource Removed from Config

```powershell
# Remove a resource block from mock_infra/main.tf, then:
go run main.go
# Expected: Drift detected with action [delete]
```

### Real-World Cloud Testing

#### Pre-Requisites

1. A cloud account (AWS/Azure/GCP) with Terraform-managed resources
2. Cloud CLI authenticated (`aws configure`, `az login`, or `gcloud auth`)
3. Update `mock_infra/main.tf` with your cloud provider config (see [Real-World Usage](#-real-world-usage-with-cloud-providers))

#### Test A: Tag Drift (AWS)

```powershell
# 1. Apply baseline
go run apply_baseline.go

# 2. Go to AWS Console > EC2 > Find your instance > Edit tags
#    Change the "Name" tag from "WebServer" to "WebServer-MODIFIED"

# 3. Detect drift
go run main.go
# Expected: action [update] — "Resource exists but its attributes have drifted"
```

#### Test B: Security Group Drift (AWS)

```powershell
# 1. Apply baseline with a security group resource
go run apply_baseline.go

# 2. Go to AWS Console > VPC > Security Groups
#    Add an inbound rule: allow TCP 9999 from 0.0.0.0/0

# 3. Detect drift
go run main.go
# Expected: action [update] — in-place update to remove the unauthorized rule
```

#### Test C: Resource Deletion (Any Cloud)

```powershell
# 1. Apply baseline
go run apply_baseline.go

# 2. Delete a resource via the cloud console

# 3. Detect drift
go run main.go
# Expected: action [create] — resource missing, Terraform will recreate it
```

---

## ⚠️ Known Limitations & Caveats

| Limitation | Detail | Workaround |
|---|---|---|
| **No webhook notifications** | Cannot post to Slack/Teams automatically | Future: Add webhook integration |
| **`local_file` ID behavior** | Content changes show as `[create]` not `[update]` | Expected — cloud providers show `[update]` correctly |
| **No auto-remediation** | Only detects drift, does not fix it | By design — remediation should be a deliberate human action |

---

## 🗺 Enterprise Roadmap

### Phase 3 — Advanced CI/CD & Filtering
- `--severity-threshold` — Only alert on high-severity drift
- `--var-file` — Pass Terraform variable files dynamically
- `--webhook-url` — Post drift reports to Slack or Microsoft Teams
- Exit code `2` on drift for strict CI/CD pipeline gating

### Phase 4 — Dashboard & History (Future)
- SQLite/PostgreSQL storage for drift history
- Web dashboard showing drift trends over time
- Compliance reporting (drift-free days, SLA tracking)

---

## 📄 License

This project is proprietary. All rights reserved.
