terraform {
  required_providers {
    local = {
      source = "hashicorp/local"
      version = "~> 2.4"
    }
  }
}

provider "local" {}

resource "local_file" "app_drift" {
  content  = "This file is managed by Terraform for app_infra."
  filename = "${path.module}/app_file.txt"
}

resource "local_file" "test_drift2" {
  content  = "This file is managed by Terraform 2"
  filename = "${path.module}/managed_file2.txt" 
}
