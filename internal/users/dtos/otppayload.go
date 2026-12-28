// Package dtos provides dtos for user module
package dtos

import "time"

type OTPPayload struct {
	OTP                uint64
	Data               any
	ExpiresAt          time.Time
	IntentRegistration bool
}
