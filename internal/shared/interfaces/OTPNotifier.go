package interfaces

import (
	"context"
	"time"
)

type IOTPSender interface {
	SendOTP(ctx context.Context, channelToSend string, expiryTime time.Time) (bool, error)
	VerifyOTP(ctx context.Context, channelToSend string, plainOTP uint32) (otpVerified bool, err error)
}
