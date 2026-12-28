package interfaces

import (
	"context"

	"github.com/AlladinDev/AlShifa/internal/shared/response"
)

type IService interface {
	BeginRegistration(ctx context.Context, mobileNumber uint64, optionalOTPToken string) (authToken string, err *response.IAppError)
	FinishRegistration(ctx context.Context, uniqueKey string, OTP uint64) (resp *response.IAppSuccess, err *response.IAppError)
}
