package interfaces

import (
	"context"
)

type EmailOTPSender interface {
	SendOTP(ctx context.Context, channelToSend string, msg string) (bool, error)
}
