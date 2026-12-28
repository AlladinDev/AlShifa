// package doctordtos provides dtos for doctor module
package doctordtos

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type OTPPayload struct {
	OTP       int
	ExpiresAt time.Time
	UserID    primitive.ObjectID
}
