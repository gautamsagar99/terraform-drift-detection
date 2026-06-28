package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hashicorp/hc-install/product"
	"github.com/hashicorp/hc-install/releases"
	"github.com/hashicorp/terraform-exec/tfexec"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/joho/godotenv"
)

func main() {
	fmt.Println("🚀 Starting DriftSense Enterprise...")

	// Load .env if it exists
	_ = godotenv.Load()

	// Parse CLI flags
	configPath := flag.String("config", "driftsense.yaml", "Path to the configuration file")
	targetDir := flag.String("dir", "", "Override config and scan a specific directory")
	outputFormats := flag.String("output", "", "Comma-separated output formats (e.g., console,markdown,json)")
	flag.Parse()

	// Load configuration
	cfg, err := LoadConfig(*configPath)
	if err != nil {
		fmt.Printf("⚠️  Config file not found or invalid: %s. Using defaults.\n", err)
		cfg = DefaultConfig()
	}

	// Apply CLI overrides
	if *outputFormats != "" {
		cfg.Global.OutputFormats = strings.Split(*outputFormats, ",")
	}

	targets := cfg.Targets
	if *targetDir != "" {
		// Override targets if --dir is provided
		targets = []TargetConfig{{Name: "cli-override", Directory: *targetDir}}
	}

	if len(targets) == 0 {
		// Default to current directory if nothing specified
		targets = []TargetConfig{{Name: "default", Directory: "./mock_infra"}}
	}

	tfInstallDir := filepath.Join(cfg.Global.CacheDir, "terraform")
	if err := os.MkdirAll(tfInstallDir, 0755); err != nil {
		log.Fatalf("Error creating terraform cache directory: %s", err)
	}

	// 1. Install/Cache Terraform automatically
	fmt.Println("📦 Ensuring Terraform is installed (Caching enabled)...")
	installer := &releases.LatestVersion{
		Product:    product.Terraform,
		InstallDir: tfInstallDir, // <--- Caching magic here
	}

	execPath, err := installer.Install(context.Background())
	if err != nil {
		log.Fatalf("Error installing Terraform: %s", err)
	}
	fmt.Printf("✅ Terraform installed at: %s\n", execPath)

	// Scan all targets
	for _, target := range targets {
		fmt.Printf("\n======================================================\n")
		fmt.Printf("🎯 Scanning Target: %s (%s)\n", target.Name, target.Directory)
		fmt.Printf("======================================================\n")

		scanTarget(target, cfg, execPath)
	}

	fmt.Println("\nPress Enter to exit...")
	bufio.NewReader(os.Stdin).ReadBytes('\n')
}

func scanTarget(target TargetConfig, cfg *Config, execPath string) {
	// 2. Initialize Terraform in the target directory
	tf, err := tfexec.NewTerraform(target.Directory, execPath)
	if err != nil {
		log.Printf("⚠️  Error initializing tfexec for %s: %s", target.Name, err)
		return
	}

	fmt.Println("🔄 Running 'terraform init'...")
	err = tf.Init(context.Background(), tfexec.Upgrade(true))
	if err != nil {
		log.Printf("⚠️  Error running init for %s: %s", target.Name, err)
		return
	}
	fmt.Println("✅ Environment Initialized.")

	// 3. Run Plan to detect drift
	fmt.Println("\n🔍 Checking for Drift...")
	hasChanges, err := tf.Plan(context.Background(), tfexec.Out("tfplan"))
	if err != nil {
		log.Printf("⚠️  Error running plan for %s: %s", target.Name, err)
		return
	}

	wantsJSON := contains(cfg.Global.OutputFormats, "json")
	wantsMD := contains(cfg.Global.OutputFormats, "markdown")
	wantsConsole := contains(cfg.Global.OutputFormats, "console")

	// 4. No drift
	if !hasChanges {
		fmt.Println("🎉 No drift detected! Your infrastructure matches your code perfectly.")

		if wantsMD {
			reportPath, reportErr := generateNoDriftReport(target.Directory, target.Name, cfg.Global.ReportDir)
			if reportErr != nil {
				log.Printf("⚠️  Could not save markdown report: %s", reportErr)
			} else {
				fmt.Printf("📄 Markdown report saved to: %s\n", reportPath)
			}
		}

		if wantsJSON {
			reportPath, reportErr := generateJSONReport(nil, target, cfg.Global.ReportDir, false)
			if reportErr != nil {
				log.Printf("⚠️  Could not save json report: %s", reportErr)
			} else {
				fmt.Printf("📄 JSON report saved to: %s\n", reportPath)
			}
		}
		return
	}

	// 5. Drift detected — parse the plan
	fmt.Println("⚠️  DRIFT DETECTED! Manual changes were made outside of Terraform.")

	plan, err := tf.ShowPlanFile(context.Background(), "tfplan")
	if err != nil {
		log.Printf("⚠️  Error showing plan for %s: %s", target.Name, err)
		return
	}

	// 6. Output Generation
	if wantsConsole {
		printConsoleSummary(plan)
	}

	var mdReportPath string
	if wantsMD {
		reportPath, reportErr := generateDriftReport(plan, target.Directory, target.Name, cfg.Global.ReportDir)
		if reportErr != nil {
			log.Printf("⚠️  Could not save markdown report: %s", reportErr)
		} else {
			mdReportPath = reportPath
			fmt.Printf("\n📄 Full markdown drift report saved to: %s\n", reportPath)
		}
	}

	if wantsJSON {
		reportPath, reportErr := generateJSONReport(plan, target, cfg.Global.ReportDir, true)
		if reportErr != nil {
			log.Printf("⚠️  Could not save json report: %s", reportErr)
		} else {
			fmt.Printf("📄 Full JSON drift report saved to: %s\n", reportPath)
		}
	}

	// 7. Email Notification
	if cfg.Notifications.Email.Enabled {
		fmt.Println("📧 Sending email notification...")
		err := sendEmailAlert(cfg.Notifications.Email, target.Name, mdReportPath)
		if err != nil {
			log.Printf("⚠️  Failed to send email: %s", err)
		} else {
			fmt.Println("✅ Email notification sent successfully.")
		}
	}
}

// contains checks if a string slice contains a specific value.
func contains(slice []string, val string) bool {
	for _, item := range slice {
		if strings.TrimSpace(item) == val {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Console Summary
// ---------------------------------------------------------------------------

// printConsoleSummary prints a brief drift overview to stdout.
func printConsoleSummary(plan *tfjson.Plan) {
	fmt.Println("\n📋 DRIFT SUMMARY:")

	driftCount := 0
	for _, rc := range plan.ResourceChanges {
		if rc.Change.Actions.NoOp() || rc.Change.Actions.Read() {
			continue
		}

		driftCount++
		fmt.Printf("  • %-40s → %s\n", rc.Address, describeActions(rc.Change.Actions))
	}

	fmt.Printf("\n  Total drifted resources: %d\n", driftCount)
	fmt.Println("\n💡 Quick Remediation:")
	fmt.Println("   terraform apply    — overwrite manual changes, sync infra to code")
	fmt.Println("   terraform plan     — preview what Terraform will change")
}

// describeActions returns a concise human-readable label for a set of actions.
func describeActions(actions tfjson.Actions) string {
	switch {
	case actions.Replace():
		return "REPLACE (destroy + recreate)"
	case actions.Create():
		return "CREATE (missing from state)"
	case actions.Update():
		return "UPDATE (attributes drifted)"
	case actions.Delete():
		return "DELETE (removed from config)"
	case actions.Forget():
		return "FORGET (removed from state only)"
	default:
		return fmt.Sprintf("%v", []tfjson.Action(actions))
	}
}

// ---------------------------------------------------------------------------
// Report Generation — No Drift
// ---------------------------------------------------------------------------

func generateNoDriftReport(workingDir, targetName, reportDir string) (string, error) {
	if err := os.MkdirAll(reportDir, 0755); err != nil {
		return "", fmt.Errorf("create report directory: %w", err)
	}

	now := time.Now()
	prefix := "drift-report"
	if targetName != "" {
		prefix = fmt.Sprintf("%s_drift-report", targetName)
	}
	filename := fmt.Sprintf("%s_%s.md", prefix, now.Format("2006-01-02_15-04-05"))
	reportPath := filepath.Join(reportDir, filename)

	var sb strings.Builder
	writeHeader(&sb, now, targetName, workingDir, false)

	sb.WriteString("## ✅ Result\n\n")
	sb.WriteString("Your infrastructure matches your Terraform configuration perfectly.\n")
	sb.WriteString("No remediation is required.\n")

	return reportPath, os.WriteFile(reportPath, []byte(sb.String()), 0644)
}

// ---------------------------------------------------------------------------
// Report Generation — Drift Detected
// ---------------------------------------------------------------------------

func generateDriftReport(plan *tfjson.Plan, workingDir, targetName, reportDir string) (string, error) {
	if err := os.MkdirAll(reportDir, 0755); err != nil {
		return "", fmt.Errorf("create report directory: %w", err)
	}

	now := time.Now()
	prefix := "drift-report"
	if targetName != "" {
		prefix = fmt.Sprintf("%s_drift-report", targetName)
	}
	filename := fmt.Sprintf("%s_%s.md", prefix, now.Format("2006-01-02_15-04-05"))
	reportPath := filepath.Join(reportDir, filename)

	// Categorize drifted resources.
	var drifted []*tfjson.ResourceChange
	totalResources := 0
	counts := map[string]int{"create": 0, "update": 0, "delete": 0, "replace": 0}

	for _, rc := range plan.ResourceChanges {
		totalResources++
		actions := rc.Change.Actions
		if actions.NoOp() || actions.Read() {
			continue
		}

		drifted = append(drifted, rc)

		switch {
		case actions.Replace():
			counts["replace"]++
		case actions.Create():
			counts["create"]++
		case actions.Update():
			counts["update"]++
		case actions.Delete():
			counts["delete"]++
		}
	}

	var sb strings.Builder

	// ── Header ──────────────────────────────────────────────────────────────
	writeHeader(&sb, now, targetName, workingDir, true)

	// ── Summary Table ───────────────────────────────────────────────────────
	sb.WriteString("## 📊 Summary\n\n")
	sb.WriteString("| Metric | Count |\n")
	sb.WriteString("|---|---:|\n")
	sb.WriteString(fmt.Sprintf("| Total Resources Scanned | %d |\n", totalResources))
	sb.WriteString(fmt.Sprintf("| **Resources with Drift** | **%d** |\n", len(drifted)))
	if counts["create"] > 0 {
		sb.WriteString(fmt.Sprintf("| ➕ Create (missing from state) | %d |\n", counts["create"]))
	}
	if counts["update"] > 0 {
		sb.WriteString(fmt.Sprintf("| ✏️ Update (attributes drifted) | %d |\n", counts["update"]))
	}
	if counts["delete"] > 0 {
		sb.WriteString(fmt.Sprintf("| 🗑️ Delete (removed from config) | %d |\n", counts["delete"]))
	}
	if counts["replace"] > 0 {
		sb.WriteString(fmt.Sprintf("| 🔄 Replace (destroy + recreate) | %d |\n", counts["replace"]))
	}
	sb.WriteString("\n---\n\n")

	// ── Per-Resource Detailed Sections ───────────────────────────────────────
	sb.WriteString("## 📋 Drifted Resources — Detailed Breakdown\n\n")

	for i, rc := range drifted {
		actions := rc.Change.Actions
		writeResourceSection(&sb, i+1, rc, actions)
	}

	// ── Global Remediation ──────────────────────────────────────────────────
	sb.WriteString("## 💡 Remediation Commands\n\n")
	sb.WriteString("### Option A — Sync infrastructure to match your Terraform code (recommended)\n\n")
	sb.WriteString("```bash\n")
	sb.WriteString(fmt.Sprintf("cd %s\n", workingDir))
	sb.WriteString("terraform plan    # Review the changes first\n")
	sb.WriteString("terraform apply   # Apply to overwrite manual changes\n")
	sb.WriteString("```\n\n")
	sb.WriteString("### Option B — Update Terraform code to match live infrastructure\n\n")
	sb.WriteString("If the manual changes were intentional, update your `.tf` files to reflect the ")
	sb.WriteString("current infrastructure state. Refer to the **\"Current Value\"** column in each ")
	sb.WriteString("resource section above.\n\n")
	sb.WriteString("```bash\n")
	sb.WriteString("# After updating .tf files:\n")
	sb.WriteString(fmt.Sprintf("cd %s\n", workingDir))
	sb.WriteString("terraform plan    # Should show 'No changes' if code matches infra\n")
	sb.WriteString("```\n\n")
	sb.WriteString("### Option C — Import existing infrastructure into Terraform state\n\n")
	sb.WriteString("If a resource was created manually and you want Terraform to manage it:\n\n")
	sb.WriteString("```bash\n")
	sb.WriteString("terraform import <resource_address> <resource_id>\n")
	sb.WriteString("```\n\n")

	sb.WriteString("---\n\n")
	sb.WriteString(fmt.Sprintf("*Report generated by DriftSense at %s*\n", now.Format("2006-01-02 15:04:05 MST")))

	return reportPath, os.WriteFile(reportPath, []byte(sb.String()), 0644)
}

// ---------------------------------------------------------------------------
// Report Helpers
// ---------------------------------------------------------------------------

func writeHeader(sb *strings.Builder, now time.Time, targetName, workingDir string, hasDrift bool) {
	sb.WriteString("# 🔍 DriftSense — Drift Report\n\n")
	sb.WriteString(fmt.Sprintf("| | |\n"))
	sb.WriteString(fmt.Sprintf("|---|---|\n"))
	sb.WriteString(fmt.Sprintf("| **Generated** | %s |\n", now.Format("2006-01-02 15:04:05 MST")))
	if targetName != "" {
		sb.WriteString(fmt.Sprintf("| **Target Name** | `%s` |\n", targetName))
	}
	sb.WriteString(fmt.Sprintf("| **Terraform Directory** | `%s` |\n", workingDir))
	if hasDrift {
		sb.WriteString("| **Status** | ⚠️ **DRIFT DETECTED** |\n")
	} else {
		sb.WriteString("| **Status** | 🎉 No Drift Detected |\n")
	}
	sb.WriteString("\n---\n\n")
}

func writeResourceSection(sb *strings.Builder, index int, rc *tfjson.ResourceChange, actions tfjson.Actions) {
	beforeMap := toStringMap(rc.Change.Before)
	afterMap := toStringMap(rc.Change.After)
	afterUnknownMap := toStringMap(rc.Change.AfterUnknown)
	beforeSensitiveMap := toStringMap(rc.Change.BeforeSensitive)
	afterSensitiveMap := toStringMap(rc.Change.AfterSensitive)

	// Resource header
	sb.WriteString(fmt.Sprintf("### %d. `%s`\n\n", index, rc.Address))
	sb.WriteString("| Property | Value |\n")
	sb.WriteString("|---|---|\n")
	sb.WriteString(fmt.Sprintf("| **Resource Type** | `%s` |\n", rc.Type))
	sb.WriteString(fmt.Sprintf("| **Resource Name** | `%s` |\n", rc.Name))
	sb.WriteString(fmt.Sprintf("| **Provider** | `%s` |\n", rc.ProviderName))
	sb.WriteString(fmt.Sprintf("| **Action** | %s |\n", describeActions(actions)))
	sb.WriteString("\n")

	switch {
	case actions.Create():
		writeCreateSection(sb, rc, afterMap, afterUnknownMap, afterSensitiveMap)
	case actions.Update():
		writeUpdateSection(sb, rc, beforeMap, afterMap, afterUnknownMap, beforeSensitiveMap, afterSensitiveMap)
	case actions.Delete():
		writeDeleteSection(sb, rc, beforeMap, beforeSensitiveMap)
	case actions.Replace():
		writeReplaceSection(sb, rc, beforeMap, afterMap, afterUnknownMap, beforeSensitiveMap, afterSensitiveMap)
	default:
		sb.WriteString(fmt.Sprintf("Terraform will perform action(s): `%v`\n\n", []tfjson.Action(actions)))
	}

	sb.WriteString("---\n\n")
}

func writeCreateSection(sb *strings.Builder, rc *tfjson.ResourceChange, afterMap, afterUnknownMap, afterSensitiveMap map[string]interface{}) {
	sb.WriteString("#### 🔎 What Happened\n\n")
	sb.WriteString("This resource exists in your Terraform configuration but is **missing from the infrastructure state**.\n")
	sb.WriteString("Terraform will **create** it to match your configuration.\n\n")

	if len(afterMap) > 0 {
		sb.WriteString("#### Attributes Terraform Will Create\n\n")
		sb.WriteString("| Attribute | Value |\n")
		sb.WriteString("|---|---|\n")
		for _, key := range sortedKeys(afterMap) {
			val := formatValueSafe(afterMap[key], key, afterUnknownMap, afterSensitiveMap)
			sb.WriteString(fmt.Sprintf("| `%s` | %s |\n", key, val))
		}
		sb.WriteString("\n")
	}

	sb.WriteString("#### 🛠️ Remediation\n\n")
	sb.WriteString("**Option A — Create the resource (sync infra to code):**\n")
	sb.WriteString("```bash\nterraform apply\n```\n\n")
	sb.WriteString("**Option B — Remove from Terraform code (if not needed):**\n")
	sb.WriteString(fmt.Sprintf("Delete the `resource \"%s\" \"%s\"` block from your `.tf` files.\n\n", rc.Type, rc.Name))
}

func writeUpdateSection(sb *strings.Builder, rc *tfjson.ResourceChange, beforeMap, afterMap, afterUnknownMap, beforeSensitiveMap, afterSensitiveMap map[string]interface{}) {
	sb.WriteString("#### 🔎 What Changed\n\n")
	sb.WriteString("This resource exists but its attributes have been **manually changed** outside of Terraform.\n")
	sb.WriteString("The table below shows the **current live values** vs. the **expected values** from your Terraform code.\n\n")

	diffs := diffAttributes(beforeMap, afterMap, afterUnknownMap, beforeSensitiveMap, afterSensitiveMap)
	if len(diffs) > 0 {
		sb.WriteString("| Attribute | Current Value (Live Infra) | Expected Value (Terraform Code) | Status |\n")
		sb.WriteString("|---|---|---|---|\n")
		for _, d := range diffs {
			sb.WriteString(fmt.Sprintf("| `%s` | %s | %s | %s |\n", d.Key, d.CurrentVal, d.ExpectedVal, d.Status))
		}
		sb.WriteString("\n")
	}

	sb.WriteString("#### 🛠️ Remediation\n\n")
	sb.WriteString("**Option A — Revert manual changes, sync infra to Terraform code (recommended):**\n")
	sb.WriteString("```bash\nterraform apply\n```\n")
	sb.WriteString("This will overwrite the manual changes and restore attributes to match your `.tf` files.\n\n")

	sb.WriteString("**Option B — Accept manual changes, update Terraform code to match infra:**\n")
	sb.WriteString("Update your `.tf` file with the current live values:\n\n")
	sb.WriteString("```hcl\n")
	sb.WriteString(fmt.Sprintf("resource \"%s\" \"%s\" {\n", rc.Type, rc.Name))
	for _, d := range diffs {
		if d.Status == "⚠️ CHANGED" {
			sb.WriteString(fmt.Sprintf("  # Changed: was %s, now set to match live infra:\n", d.ExpectedVal))
			sb.WriteString(fmt.Sprintf("  %s = %s\n", d.Key, d.CurrentVal))
		}
	}
	sb.WriteString("}\n")
	sb.WriteString("```\n\n")
}

func writeDeleteSection(sb *strings.Builder, rc *tfjson.ResourceChange, beforeMap, beforeSensitiveMap map[string]interface{}) {
	sb.WriteString("#### 🔎 What Happened\n\n")
	sb.WriteString("This resource exists in the Terraform state but its configuration block has been **removed** from the `.tf` files.\n")
	sb.WriteString("Terraform will **destroy** this resource.\n\n")

	if len(beforeMap) > 0 {
		sb.WriteString("#### Attributes of Resource to be Destroyed\n\n")
		sb.WriteString("| Attribute | Current Value |\n")
		sb.WriteString("|---|---|\n")
		for _, key := range sortedKeys(beforeMap) {
			val := formatValueSafe(beforeMap[key], key, nil, beforeSensitiveMap)
			sb.WriteString(fmt.Sprintf("| `%s` | %s |\n", key, val))
		}
		sb.WriteString("\n")
	}

	sb.WriteString("#### 🛠️ Remediation\n\n")
	sb.WriteString("**Option A — Destroy the resource (if intentionally removed):**\n")
	sb.WriteString("```bash\nterraform apply\n```\n\n")
	sb.WriteString("**Option B — Keep the resource, re-add the config block:**\n")
	sb.WriteString(fmt.Sprintf("Re-add the `resource \"%s\" \"%s\"` block to your `.tf` files.\n\n", rc.Type, rc.Name))
}

func writeReplaceSection(sb *strings.Builder, rc *tfjson.ResourceChange, beforeMap, afterMap, afterUnknownMap, beforeSensitiveMap, afterSensitiveMap map[string]interface{}) {
	sb.WriteString("#### 🔎 What Changed\n\n")
	sb.WriteString("An **immutable attribute** was changed, forcing Terraform to **destroy and recreate** this resource.\n\n")

	sb.WriteString("> ⚠️ **WARNING:** This operation will cause downtime! The resource will be destroyed first, then recreated.\n\n")

	diffs := diffAttributes(beforeMap, afterMap, afterUnknownMap, beforeSensitiveMap, afterSensitiveMap)
	if len(diffs) > 0 {
		sb.WriteString("| Attribute | Current Value (Live Infra) | Expected Value (Terraform Code) | Status |\n")
		sb.WriteString("|---|---|---|---|\n")
		for _, d := range diffs {
			sb.WriteString(fmt.Sprintf("| `%s` | %s | %s | %s |\n", d.Key, d.CurrentVal, d.ExpectedVal, d.Status))
		}
		sb.WriteString("\n")
	}

	sb.WriteString("#### 🛠️ Remediation\n\n")
	sb.WriteString("**Option A — Apply the replacement:**\n")
	sb.WriteString("```bash\nterraform apply\n```\n\n")
	sb.WriteString("**Option B — Update Terraform code to match current state:**\n")
	sb.WriteString("Update the `.tf` file to match the current infrastructure values, then run `terraform plan`.\n\n")
}

// ---------------------------------------------------------------------------
// Attribute Diffing
// ---------------------------------------------------------------------------

type attrDiff struct {
	Key         string `json:"key"`
	CurrentVal  string `json:"current_val"`  // Before (what's live in infra)
	ExpectedVal string `json:"expected_val"` // After (what Terraform code says)
	Status      string `json:"status"`
}

// diffAttributes compares Before (live infra) and After (Terraform code) maps
// and returns only the attributes that differ.
func diffAttributes(before, after, afterUnknown, beforeSensitive, afterSensitive map[string]interface{}) []attrDiff {
	allKeys := make(map[string]bool)
	for k := range before {
		allKeys[k] = true
	}
	for k := range after {
		allKeys[k] = true
	}

	keys := sortedKeysFromSet(allKeys)
	var diffs []attrDiff

	for _, k := range keys {
		bv, bOk := before[k]
		av, aOk := after[k]

		// Format values, handling sensitive and unknown markers.
		bStr := formatValueSafe(bv, k, nil, beforeSensitive)
		aStr := formatValueSafe(av, k, afterUnknown, afterSensitive)

		if !bOk {
			diffs = append(diffs, attrDiff{Key: k, CurrentVal: "_(not set)_", ExpectedVal: aStr, Status: "➕ ADDED"})
		} else if !aOk {
			diffs = append(diffs, attrDiff{Key: k, CurrentVal: bStr, ExpectedVal: "_(will be removed)_", Status: "➖ REMOVED"})
		} else if bStr != aStr {
			diffs = append(diffs, attrDiff{Key: k, CurrentVal: bStr, ExpectedVal: aStr, Status: "⚠️ CHANGED"})
		}
		// If both exist and are equal, skip — no diff to report.
	}

	return diffs
}

// ---------------------------------------------------------------------------
// Value Formatting Helpers
// ---------------------------------------------------------------------------

// toStringMap safely converts an interface{} to map[string]interface{}.
func toStringMap(v interface{}) map[string]interface{} {
	if v == nil {
		return nil
	}
	if m, ok := v.(map[string]interface{}); ok {
		return m
	}
	return nil
}

// formatValueSafe formats a value for display, handling sensitive and unknown markers.
func formatValueSafe(v interface{}, key string, unknownMap, sensitiveMap map[string]interface{}) string {
	// Check if value is sensitive.
	if isFlagged(sensitiveMap, key) {
		return "_(sensitive — redacted)_"
	}

	// Check if value is unknown (known after apply).
	if isFlagged(unknownMap, key) {
		return "_(known after apply)_"
	}

	return formatValue(v)
}

// isFlagged checks if a key is set to true in a marker map (e.g., sensitive or unknown).
func isFlagged(markerMap map[string]interface{}, key string) bool {
	if markerMap == nil {
		return false
	}
	if v, ok := markerMap[key]; ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return false
}

// formatValue converts an arbitrary value to a readable Markdown string.
func formatValue(v interface{}) string {
	if v == nil {
		return "_(null)_"
	}

	switch val := v.(type) {
	case string:
		// Escape pipe characters for Markdown tables.
		escaped := strings.ReplaceAll(val, "|", "\\|")
		if len(escaped) > 120 {
			return fmt.Sprintf("`%s…`", escaped[:120])
		}
		return fmt.Sprintf("`%s`", escaped)
	case bool:
		return fmt.Sprintf("`%t`", val)
	case float64:
		// JSON numbers are float64. Show integers without decimals.
		if val == float64(int64(val)) {
			return fmt.Sprintf("`%d`", int64(val))
		}
		return fmt.Sprintf("`%g`", val)
	case map[string]interface{}:
		b, err := json.Marshal(val)
		if err != nil {
			return fmt.Sprintf("`%v`", val)
		}
		s := string(b)
		if len(s) > 80 {
			return fmt.Sprintf("`%s…`", s[:80])
		}
		return fmt.Sprintf("`%s`", s)
	case []interface{}:
		b, err := json.Marshal(val)
		if err != nil {
			return fmt.Sprintf("`%v`", val)
		}
		s := string(b)
		if len(s) > 80 {
			return fmt.Sprintf("`%s…`", s[:80])
		}
		return fmt.Sprintf("`%s`", s)
	default:
		return fmt.Sprintf("`%v`", val)
	}
}

// ---------------------------------------------------------------------------
// Utility
// ---------------------------------------------------------------------------

func sortedKeys(m map[string]interface{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sortedKeysFromSet(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
