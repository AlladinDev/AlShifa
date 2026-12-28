package dtos

import (
	"time"

	"github.com/AlladinDev/AlShifa/internal/owner/models"
)

type OwnerRegistrationOtpPayload struct {
	OTP          int
	OwnerDetails models.Owner
	ExpiresAt    time.Time
}
