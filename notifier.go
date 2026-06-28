package main

import (
	"fmt"
	"net/smtp"
	"os"
)

// sendEmailAlert sends an email via SMTP if drift is detected.
// The password should be passed in via the SMTP_PASSWORD environment variable.
func sendEmailAlert(cfg EmailConfig, targetName, reportPath string) error {
	if !cfg.Enabled {
		return nil
	}

	password := os.Getenv("SMTP_PASSWORD")
	if password == "" {
		return fmt.Errorf("email is enabled but SMTP_PASSWORD environment variable is not set")
	}

	auth := smtp.PlainAuth("", cfg.FromAddress, password, cfg.SMTPServer)

	subject := fmt.Sprintf("Subject: ⚠️ DriftSense Alert: Drift Detected in %s\r\n", targetName)
	if targetName == "" {
		subject = "Subject: ⚠️ DriftSense Alert: Drift Detected\r\n"
	}

	body := fmt.Sprintf("DriftSense detected unauthorized manual changes in your infrastructure.\r\n\r\n")
	body += fmt.Sprintf("Please review the attached/generated report for details on the drifted attributes and remediation steps.\r\n")
	body += fmt.Sprintf("Report path (on runner): %s\r\n\r\n", reportPath)
	body += "Run `terraform apply` to reconcile the state.\r\n"

	msg := []byte(subject + "\r\n" + body)

	addr := fmt.Sprintf("%s:%d", cfg.SMTPServer, cfg.SMTPPort)
	err := smtp.SendMail(addr, auth, cfg.FromAddress, cfg.ToAddresses, msg)
	if err != nil {
		return fmt.Errorf("failed to send email: %w", err)
	}

	return nil
}
