package dtos

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type OTPPayload struct {
	UserID    primitive.ObjectID
	ExpiresAt time.Time
	OTP       int
}
