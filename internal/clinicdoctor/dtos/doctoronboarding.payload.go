package dtos

import (
	"time"

	"github.com/AlladinDev/AlShifa/internal/clinicdoctor/models"
)

type DoctorOnboardingOTPPayload struct {
	Channel   string
	OTP       int
	ExpiresAt time.Time
	Payload   *models.ClinicDoctorMapping
}
