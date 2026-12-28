package interfaces

import (
	"context"
)

// MessageType tells the provider adapter which template category & button structure to build.
type MessageType string
type Channel string

const (
	TypeWhatsappOTP                 MessageType = "otp"          // Authentication template (requires copy-code button)
	TypeWhatsappBookingConfirmation MessageType = "confirmation" // Utility template (text variables only)
	TypeWhatsappBookingLink         MessageType = "booking_link" // Utility template (text variables + dynamic URL button)
	TypeEmailOTPAuth                MessageType = "email_otp_auth"
)

const (
	ChannelWhatsapp Channel = "whatsapp"
	ChannelEmail    Channel = "email"
)

type MessageBodyParams struct {
	Type          string `json:"type"`
	ParameterName string `json:"parameter_name,omitempty"`
	Text          string `json:"text,omitempty"`
}

// MessageRequest is the universal payload for OTPs, confirmations, and booking links.
type MessageRequest struct {
	To           string      // E.164 phone number, e.g., "+919876543210"
	Type         MessageType // Determines how the provider maps params & buttons
	TemplateName string      // Approved template name/ID on the provider
	LanguageCode string      // e.g., "en" or "en_US" (defaults to "en" if empty)
	Medium       Channel     // on what to send whether to use whatsapp or email
	// Ordered positional variables ({{1}}, {{2}}, {{3}}...) injected into the message body.
	// - For TypeOTP: pass []string{"482910"}
	// - For TypeConfirmation: pass []string{"Aarav", "12 Dec, 10:30 AM"}
	BodyParams []MessageBodyParams

	// Optional dynamic URL suffix/slug for clickable CTA buttons (used in TypeBookingLink).
	// Example: if template button URL is "https://clinic.com{{1}}", pass "BK-8941".
	ButtonURLParam string
}

// SendResponse normalizes the provider's API response for logging and webhook tracking.
type SendResponse struct {
	ProviderMessageID string // Meta WAMID, Twilio MessageSID, or BSP request ID
	Status            string // Normalized status: "queued", "sent", or "accepted"
	StatusCode        int
}

// /error type for messangers
type MessangerErrorResponse struct {
	Error struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

// Sender is the universal contract any WhatsApp provider adapter must implement.
type ISender interface {
	Send(ctx context.Context, req MessageRequest) (*SendResponse, error)
}
