package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/hashicorp/hc-install/product"
	"github.com/hashicorp/hc-install/releases"
	"github.com/hashicorp/terraform-exec/tfexec"
)

func main() {
	fmt.Println("🚀 Starting DriftSense...")
	
	// 1. Install Terraform automatically if it's not present
	fmt.Println("📦 Ensuring Terraform is installed...")
	installer := &releases.LatestVersion{
		Product: product.Terraform,
	}

	execPath, err := installer.Install(context.Background())
	if err != nil {
		log.Fatalf("Error installing Terraform: %s", err)
	}
	fmt.Printf("✅ Terraform installed at: %s\n", execPath)

	// 2. Initialize Terraform in the mock_infra directory
	workingDir := "./mock_infra"
	tf, err := tfexec.NewTerraform(workingDir, execPath)
	if err != nil {
		log.Fatalf("Error initializing tfexec: %s", err)
	}

	fmt.Println("🔄 Running 'terraform init'...")
	err = tf.Init(context.Background(), tfexec.Upgrade(true))
	if err != nil {
		log.Fatalf("Error running init: %s", err)
	}

	// 3. We assume infrastructure is already applied, so we just run Plan.
	// If it's not applied, Terraform will detect that it needs to be created.
	fmt.Println("✅ Environment Initialized.")

	// 4. Now, if we manually mess with the infrastructure, a plan will show drift!
	fmt.Println("\n🔍 Checking for Drift...")
	
	// We run plan and capture the exit code. 
	// Exit code 0 = Succeeded, diff is empty (no changes)
	// Exit code 1 = Errored
	// Exit code 2 = Succeeded, there is a diff (drift detected!)
	hasChanges, err := tf.Plan(context.Background(), tfexec.Out("tfplan"))
	if err != nil {
		log.Fatalf("Error running plan: %s", err)
	}

	if !hasChanges {
		fmt.Println("🎉 No drift detected! Your infrastructure matches your code perfectly.")
		os.Exit(0)
	}

	fmt.Println("⚠️  DRIFT DETECTED! Manual changes were made outside of Terraform.")
	
	// 5. Parse the plan to show what changed
	plan, err := tf.ShowPlanFile(context.Background(), "tfplan")
	if err != nil {
		log.Fatalf("Error showing plan: %s", err)
	}

	fmt.Println("\n📋 DRIFT REPORT:")
	for _, resourceChange := range plan.ResourceChanges {
		actions := resourceChange.Change.Actions

		// If actions are "no-op", nothing changed for this resource.
		if len(actions) == 1 && actions[0] == "no-op" {
			continue
		}

		// Also skip "read" actions — these are data sources, not drift.
		if len(actions) == 1 && actions[0] == "read" {
			continue
		}

		fmt.Printf("- Resource: %s\n", resourceChange.Address)
		fmt.Printf("  Action: %v\n", actions)

		// Give a human-readable explanation based on the action type.
		switch {
		case len(actions) == 2 && actions[0] == "delete" && actions[1] == "create":
			fmt.Println("  Details: The resource must be REPLACED (destroyed and recreated) due to a change in an immutable attribute.")
		case len(actions) == 1 && actions[0] == "create":
			// "create" can mean either a new resource OR a resource whose state
			// was lost (e.g., local_file uses content hash as ID — changing the
			// file content causes the old ID to disappear from state).
			if resourceChange.Change.Before == nil {
				fmt.Println("  Details: Resource is missing from state. It will be created to match your Terraform configuration.")
			} else {
				fmt.Println("  Details: Resource will be recreated because its identity changed (e.g., content hash drift).")
			}
		case len(actions) == 1 && actions[0] == "update":
			fmt.Println("  Details: Resource exists but its attributes have drifted from the Terraform configuration. It will be UPDATED in-place.")
		case len(actions) == 1 && actions[0] == "delete":
			fmt.Println("  Details: Resource exists in state but is no longer in the Terraform configuration. It will be DESTROYED.")
		default:
			fmt.Printf("  Details: Terraform will perform action(s): %v\n", actions)
		}
	}
	
	fmt.Println("\n💡 Remediation:")
	fmt.Println("Run 'terraform apply' to reconcile your infrastructure with the Terraform configuration.")
}
