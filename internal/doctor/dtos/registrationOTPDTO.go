package doctordtos

import (
	"time"

	doctormodels "github.com/AlladinDev/AlShifa/internal/doctor/models"
)

type RegistrationOTPDTO struct {
	DoctorModel *doctormodels.Doctor
	OTP         int
	ExpiresAt   time.Time
}
