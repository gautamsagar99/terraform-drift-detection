package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hashicorp/hc-install/product"
	"github.com/hashicorp/hc-install/releases"
	"github.com/hashicorp/terraform-exec/tfexec"
)

func main() {
	installer := &releases.LatestVersion{
		Product: product.Terraform,
	}

	execPath, err := installer.Install(context.Background())
	if err != nil {
		log.Fatalf("Error installing Terraform: %s", err)
	}

	tf, err := tfexec.NewTerraform("./mock_infra", execPath)
	if err != nil {
		log.Fatalf("Error initializing tfexec: %s", err)
	}

	err = tf.Init(context.Background(), tfexec.Upgrade(true))
	if err != nil {
		log.Fatalf("Error running init: %s", err)
	}

	fmt.Println("Applying baseline...")
	err = tf.Apply(context.Background())
	if err != nil {
		log.Fatalf("Error running apply: %s", err)
	}
	fmt.Println("Baseline applied.")
}
