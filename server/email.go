package server

import (
	"fmt"

	resend "github.com/resend/resend-go/v2"
)

func sendPasswordResetEmail(to, resetURL string) error {
	client := resend.NewClient(resendAPIKey)
	params := &resend.SendEmailRequest{
		From:    "password-reset@kopke.pl",
		To:      []string{to},
		Subject: "Reset your Garnish password",
		Html: fmt.Sprintf(`
<p>You requested a password reset for your Garnish account.</p>
<p><a href="%s">Click here to reset your password</a></p>
<p>This link expires in 1 hour. If you didn't request this, you can ignore this email.</p>
`, resetURL),
	}
	_, err := client.Emails.Send(params)
	if err != nil {
		return fmt.Errorf("resend: %w", err)
	}
	return nil
}
