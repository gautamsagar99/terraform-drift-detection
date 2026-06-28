//go:build ignore

package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/hashicorp/hc-install/product"
	"github.com/hashicorp/hc-install/releases"
	"github.com/hashicorp/terraform-exec/tfexec"
	"gopkg.in/yaml.v3"
)

type Config struct {
	Global struct {
		CacheDir string `yaml:"cache_dir"`
	} `yaml:"global"`
	Targets []struct {
		Name      string `yaml:"name"`
		Directory string `yaml:"directory"`
	} `yaml:"targets"`
}

func main() {
	fmt.Println("Applying baseline for all targets in driftsense.yaml...")

	data, err := os.ReadFile("driftsense.yaml")
	if err != nil {
		log.Fatalf("Error reading driftsense.yaml: %v", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		log.Fatalf("Error parsing driftsense.yaml: %v", err)
	}

	if len(cfg.Targets) == 0 {
		log.Fatalf("No targets found in driftsense.yaml")
	}

	cacheDir := cfg.Global.CacheDir
	if cacheDir == "" {
		cacheDir = "~/.driftsense/cache"
	}
	if cacheDir[:2] == "~/" {
		home, _ := os.UserHomeDir()
		cacheDir = filepath.Join(home, cacheDir[2:])
	}
	tfInstallDir := filepath.Join(cacheDir, "terraform")
	if err := os.MkdirAll(tfInstallDir, 0755); err != nil {
		log.Fatalf("Error creating terraform cache directory: %s", err)
	}

	fmt.Println("📦 Ensuring Terraform is installed (Caching enabled)...")
	installer := &releases.LatestVersion{
		Product:    product.Terraform,
		InstallDir: tfInstallDir,
	}

	execPath, err := installer.Install(context.Background())
	if err != nil {
		log.Fatalf("Error installing Terraform: %s", err)
	}

	for _, t := range cfg.Targets {
		fmt.Printf("\n======================================================\n")
		fmt.Printf("🎯 Applying Target: %s (%s)\n", t.Name, t.Directory)
		fmt.Printf("======================================================\n")
		
		tf, err := tfexec.NewTerraform(t.Directory, execPath)
		if err != nil {
			log.Fatalf("Error initializing tfexec for %s: %s", t.Name, err)
		}

		err = tf.Init(context.Background(), tfexec.Upgrade(true))
		if err != nil {
			log.Fatalf("Error running init for %s: %s", t.Name, err)
		}

		fmt.Println("Applying...")
		err = tf.Apply(context.Background())
		if err != nil {
			log.Fatalf("Error running apply for %s: %s", t.Name, err)
		}
		fmt.Println("Baseline applied.")
	}
}
