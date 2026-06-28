package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	tfjson "github.com/hashicorp/terraform-json"
)

// JSONReport represents the structure of the JSON drift report.
type JSONReport struct {
	GeneratedAt time.Time          `json:"generated_at"`
	TargetName  string             `json:"target_name"`
	Directory   string             `json:"directory"`
	HasDrift    bool               `json:"has_drift"`
	Summary     JSONSummary        `json:"summary"`
	Drifted     []JSONDriftedItem  `json:"drifted_resources,omitempty"`
}

// JSONSummary contains high-level metrics.
type JSONSummary struct {
	TotalResources int `json:"total_resources"`
	TotalDrifted   int `json:"total_drifted"`
	CreateCount    int `json:"create_count"`
	UpdateCount    int `json:"update_count"`
	DeleteCount    int `json:"delete_count"`
	ReplaceCount   int `json:"replace_count"`
}

// JSONDriftedItem represents a single resource with drift.
type JSONDriftedItem struct {
	Address      string   `json:"address"`
	Type         string   `json:"type"`
	Name         string   `json:"name"`
	ProviderName string   `json:"provider_name"`
	Action       []string `json:"action"`
	ActionDesc   string   `json:"action_description"`
	Diffs        []attrDiff `json:"diffs,omitempty"`
}

func generateJSONReport(plan *tfjson.Plan, target TargetConfig, reportDir string, hasDrift bool) (string, error) {
	if err := os.MkdirAll(reportDir, 0755); err != nil {
		return "", fmt.Errorf("create report directory: %w", err)
	}

	now := time.Now()
	// Use target name if available, otherwise just use timestamp
	prefix := "drift-report"
	if target.Name != "" {
		prefix = fmt.Sprintf("%s_drift-report", target.Name)
	}
	filename := fmt.Sprintf("%s_%s.json", prefix, now.Format("2006-01-02_15-04-05"))
	reportPath := filepath.Join(reportDir, filename)

	report := JSONReport{
		GeneratedAt: now,
		TargetName:  target.Name,
		Directory:   target.Directory,
		HasDrift:    hasDrift,
		Summary:     JSONSummary{},
		Drifted:     []JSONDriftedItem{},
	}

	if plan != nil {
		for _, rc := range plan.ResourceChanges {
			report.Summary.TotalResources++
			actions := rc.Change.Actions
			if actions.NoOp() || actions.Read() {
				continue
			}

			report.Summary.TotalDrifted++

			switch {
			case actions.Replace():
				report.Summary.ReplaceCount++
			case actions.Create():
				report.Summary.CreateCount++
			case actions.Update():
				report.Summary.UpdateCount++
			case actions.Delete():
				report.Summary.DeleteCount++
			}

			item := JSONDriftedItem{
				Address:      rc.Address,
				Type:         rc.Type,
				Name:         rc.Name,
				ProviderName: rc.ProviderName,
				Action:       []string{},
				ActionDesc:   describeActions(actions),
			}
			
			for _, a := range actions {
				item.Action = append(item.Action, string(a))
			}

			beforeMap := toStringMap(rc.Change.Before)
			afterMap := toStringMap(rc.Change.After)
			afterUnknownMap := toStringMap(rc.Change.AfterUnknown)
			beforeSensitiveMap := toStringMap(rc.Change.BeforeSensitive)
			afterSensitiveMap := toStringMap(rc.Change.AfterSensitive)

			item.Diffs = diffAttributes(beforeMap, afterMap, afterUnknownMap, beforeSensitiveMap, afterSensitiveMap)

			report.Drifted = append(report.Drifted, item)
		}
	}

	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal json report: %w", err)
	}

	return reportPath, os.WriteFile(reportPath, data, 0644)
}
