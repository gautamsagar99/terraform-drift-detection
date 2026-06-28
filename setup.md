# 🛠️ DriftSense Enterprise Setup & Usage Guide

This guide walks you through setting up DriftSense for local testing and explains how to integrate it into real-world enterprise infrastructure.

---

## 1. Local Testing Setup (No Cloud Required)

DriftSense ships with a mock infrastructure setup (`mock_infra` and `app_infra`) that uses the `hashicorp/local` provider. This allows you to test drift detection by managing local files rather than spinning up actual cloud resources.

### Prerequisites
- [Go](https://golang.org/doc/install) (1.20+) installed on your machine.
- Optional: A `.env` file with an `SMTP_PASSWORD` if you want to test email notifications.

### Step-by-Step Local Test

#### 1. Configure Settings
Open `driftsense.yaml` and configure your targets and email settings. By default, it targets the local `mock_infra` and `app_infra` directories.

```yaml
targets:
  - name: "core-infra"
    directory: "./mock_infra"
  - name: "app-infra"
    directory: "./app_infra"

notifications:
  email:
    enabled: true
    smtp_server: "smtp.gmail.com"
    smtp_port: 587
    from_address: "your.email@gmail.com"
    to_addresses: 
      - "devops-team@gmail.com"
```

#### 2. Create the `.env` File (Optional)
If you enabled email notifications, create a `.env` file in the root directory with your SMTP app password:
```env
SMTP_PASSWORD="your-app-password-no-spaces"
```

#### 3. Apply the Baseline Infrastructure
Run the included baseline script to create the initial Terraform state files:
```powershell
go run apply_baseline.go
```
*This simulates your CI/CD pipeline successfully applying your infrastructure code.*

#### 4. Run DriftSense (Clean State)
Run the tool to verify there is no drift:
```powershell
go run .
# Or build it first: go build -o driftsense.exe && .\driftsense.exe
```
*You should see "🎉 No drift detected!"*

#### 5. Simulate Drift
Simulate a rogue developer making manual changes in production by modifying the generated files:
```powershell
echo "Someone changed this in production!" > mock_infra\managed_file.txt
```

#### 6. Detect Drift
Run DriftSense again:
```powershell
go run .
```
*You should now see drift detected, JSON/Markdown reports generated in the `reports/` folder, and an email notification sent.*

---

## 2. Enterprise Real-World Usage

In a production enterprise environment, DriftSense acts as an automated auditor. It runs on a schedule (e.g., via cron or CI/CD schedules) and reports unauthorized manual changes.

### Common Industry Architectures

#### Architecture A: Scheduled CI/CD Pipeline (GitHub Actions / GitLab CI)
This is the most common setup for enterprises. 

1. **Setup**: Create a scheduled GitHub Action that runs every night at 2:00 AM.
2. **Execution**: The pipeline pulls your Terraform repositories and runs the DriftSense binary.
3. **Authentication**: The pipeline injects cloud credentials (AWS/GCP/Azure) and the `SMTP_PASSWORD` as secure environment variables.
4. **Action**: If DriftSense exits with drift detected, the pipeline fails, sends an email/Slack alert, and attaches the JSON/Markdown reports as pipeline artifacts.

#### Architecture B: Cron Job on a Jump Server
For on-premise or highly secure air-gapped environments:

1. **Setup**: Deploy the compiled `driftsense.exe` binary to a secure management node (Jump Server).
2. **Execution**: A local cron job executes DriftSense against the target directories.
3. **Configuration**: The `driftsense.yaml` is maintained locally on the server.
4. **Action**: JSON output is ingested into a SIEM (like Splunk or Datadog) for compliance monitoring.

### Using Remote State (S3, Terraform Cloud, Azure Blob)
DriftSense natively supports remote state because it leverages standard Terraform binaries under the hood. 

If your `.tf` files contain a `backend` block (e.g., AWS S3):
1. Ensure the environment where DriftSense runs has the appropriate cloud credentials (e.g., `AWS_ACCESS_KEY_ID`).
2. Point `driftsense.yaml` to the directory containing your `.tf` files.
3. DriftSense will automatically run `terraform init` (which pulls the remote state) and `terraform plan` (which compares the remote state to the live cloud infrastructure).

### Ingesting JSON Reports
Enterprise SIEMs (Security Information and Event Management) and custom internal dashboards prefer structured data.

Point DriftSense to output JSON (`output_formats: ["json"]`). The resulting `drift-report_TARGET_TIMESTAMP.json` file contains:
- Total drifted resources count.
- Action types (Create, Update, Delete, Replace).
- Exact attribute diffs, with sensitive values automatically redacted.

You can use tools like `jq` to parse this in shell scripts, or feed it directly into Elasticsearch/Splunk to track "Drift-Free Days" metrics.
