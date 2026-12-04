package email

import (
	"context"

	"auth.ngelmak.org/pkg/logger"
)

// Frontend configuration
const (
	FRONTEND_API_URL = "https://ngelmak.org"
	// Frontend Auth Routes
	FRONTEND_AUTH_ACTIVATION        = "/activate"
	FRONTEND_AUTH_RESET_PASSWORD    = "/password-reset-finish"
	FRONTEND_AUTH_VERIFY_EMAIL      = "/verify-email"
	FRONTEND_AUTH_RESEND_ACTIVATION = "/resend-activation"
	FRONTEND_MODERATION_APPEAL      = "/moderation/appeal"
)

func (m *Mailer) SendWelcome(
	ctx context.Context,
	email,
	lang,
	firstName,
	login string,
) error {
	return m.Send(ctx, Message{
		To:         email,
		Lang:       lang,
		Template:   "welcome",
		SubjectKey: "email.welcome.subject",
		Data: map[string]any{
			"FirstName": firstName,
			"LoginURL":  FRONTEND_API_URL + "/login",
		},
	})
}
func (m *Mailer) SendActivate(
	ctx context.Context,
	email,
	lang,
	firstName,
	username,
	activationURL string,
) error {
	return m.Send(ctx, Message{
		To:         email,
		Lang:       lang,
		Template:   "activate",
		SubjectKey: "email.activation.subject",
		Data: map[string]any{
			"FirstName":     firstName,
			"Username":      username,
			"ActivationURL": activationURL,
		},
	})
}

func (m *Mailer) SendResetPassword(
	ctx context.Context,
	email,
	lang,
	firstName,
	resetURL string,
) error {
	return m.Send(ctx, Message{
		To:         email,
		Lang:       lang,
		Template:   "reset_password",
		SubjectKey: "email.reset_password.subject",
		Data: map[string]any{
			"FirstName": firstName,
			"ResetURL":  resetURL,
		},
	})
}

func (m *Mailer) SendPasswordResetSuccess(
	ctx context.Context,
	email,
	lang,
	firstName,
	loginURL string,
) error {
	return m.Send(ctx, Message{
		To:         email,
		Lang:       lang,
		Template:   "password_reset_success",
		SubjectKey: "email.password.reset.success.subject",
		Data: map[string]any{
			"FirstName": firstName,
			"LoginURL":  loginURL,
		},
	})
}

func (m *Mailer) SendModeration(
	ctx context.Context,
	email,
	lang,
	firstName,
	contentType,
	decisionReason,
	decisionAction,
	additionalNotes,
	appealURL string,
) error {
	return m.Send(ctx, Message{
		To:         email,
		Lang:       lang,
		Template:   "moderation",
		SubjectKey: "email.moderation.subject",
		Data: map[string]any{
			"FirstName":       firstName,
			"ContentType":     contentType,
			"DecisionReason":  decisionReason,
			"DecisionAction":  decisionAction,
			"AdditionalNotes": additionalNotes,
			"AppealURL":       appealURL,
		},
	})
}

func (m *Mailer) SendModerationAcceptance(
	ctx context.Context,
	email,
	lang,
	firstName,
	additionalNotes,
	moderationPanelURL string,
) error {

	return m.Send(ctx, Message{
		To:         email,
		Lang:       lang,
		Template:   "moderation_acceptance",
		SubjectKey: "email.moderation.acceptance.subject",
		Data: map[string]any{
			"FirstName":          firstName,
			"AdditionalNotes":    additionalNotes,
			"ModerationPanelURL": moderationPanelURL,
		},
	})
}

func (m *Mailer) SendModerationRequest(
	ctx context.Context,
	email,
	lang,
	firstName string,
) error {
	return m.Send(ctx, Message{
		To:         email,
		Lang:       lang,
		Template:   "moderation_request",
		SubjectKey: "email.moderation.request.subject",
		Data: map[string]any{
			"FirstName": firstName,
		},
	})
}

func (m *Mailer) SendTestMail(ctx context.Context) error {
	err := m.SendWelcome(ctx, "youssouph.faye@gmail.com", "fr", "Youssouph", "ngelmak")
	logger.Log.Warn("Sending test email to verify configuration...")
	return err
}
