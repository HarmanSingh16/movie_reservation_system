package email

import (
	"context"
	"github.com/resend/resend-go/v2"
)

func (c *Client) SendWelcomeEmail(to, firstName string) error {
	data := map[string]string{
		"UserFirstName": firstName,
	}

	return c.SendEmail(
		to,
		"Welcome to the Movie Reservation System!",
		TemplateWelcome,
		data,
	)
}

func (c *Client) SendCommerceNotice(ctx context.Context, to, id, kind string) error {
	subject, content := "Movie reservation confirmed", "Your group booking is confirmed. Sign in to view your ticket."
	reference := " Booking reference: " + id
	switch kind {
	case "cancellation":
		subject, content = "Movie reservation cancelled", "Your booking was cancelled. Sign in to view refund status."
	case "show_hold_cancelled":
		subject, content = "Screening cancelled", "A screening you were checking out for was cancelled. Sign in to view your payment and refund status."
		reference = " Reservation reference: " + id
	}
	_, err := c.client.Emails.SendWithContext(ctx, &resend.SendEmailRequest{
		From: "Movie Reservation System <onboarding@resend.dev>",
		To:   []string{to}, Subject: subject, Text: content + reference,
	})
	return err
}
