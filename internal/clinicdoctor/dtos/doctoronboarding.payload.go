package dtos

import (
	"github.com/AlladinDev/AlShifa/internal/clinicdoctor/models"
)

type DoctorOnboardingOTPPayload struct {
	Channel string
	Payload *models.ClinicDoctorMapping
}
