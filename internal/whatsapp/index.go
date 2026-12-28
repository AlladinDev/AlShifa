package whatsapp

import (
	"context"

	"github.com/AlladinDev/AlShifa/internal/shared/constants"
	"github.com/AlladinDev/AlShifa/internal/shared/interfaces"
)

// Main whatsapp struct serving as a class blueprint
type Whatsapp struct {
}

// /response of whatsapp this is what whatsapp replies back
type WhatsappResponse struct {
	Messages []struct {
		ID            string `json:"id"`
		MessageStatus string `json:"message_status"`
	} `json:"messages"`
}

func NewWhatsappMessanger() interfaces.ISender {
	return &Whatsapp{}
}

func (w *Whatsapp) Send(ctx context.Context, req interfaces.MessageRequest) (res *interfaces.SendResponse, err error) {
	//now here based on req.Type call the appropriate function from above defined functions so that different template logic resides in its own function
	// instead of cluttering all template logic inside here
	if req.Type == constants.MessageTypeAppointmentConfirmation {
		return w.sendBookingConfirmation(ctx, req)
	} else if req.Type == constants.MessageTypeOTP {
		return w.sendOTP(ctx, req)
	}

	return nil, nil
}
