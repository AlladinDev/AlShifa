package minimoth

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/AlladinDev/AlShifa/internal/shared/constants"
)

func TestOTPSendingOperation(t *testing.T) {
	os.Setenv(constants.MinimothApiKey, "mm_live_c7cf1b6ec64d9065f942c5baa4861bef45b1cb7fd65df23f22983f54ec86e5c90e0424f3ead6fd7b23469d50031fefae")
	os.Setenv(constants.MinimothURLForSendingOTP, "https://api.minimoth.dev/v1/otp/send")

	minimothModule := NewOTPMessanger()
	send, err := minimothModule.SendOTP(context.Background(), "+919103110267", time.Now().Add(constants.OTPExpiry))
	if err != nil {
		t.Errorf("expected  no error for sending otp but got %v", err)
	}

	fmt.Println(send)

}

func TestVerifyOTP(t *testing.T) {
	os.Setenv(constants.MinimothApiKey, "mm_live_c7cf1b6ec64d9065f942c5baa4861bef45b1cb7fd65df23f22983f54ec86e5c90e0424f3ead6fd7b23469d50031fefae")
	os.Setenv(constants.MinimothURLForVerifyingOTP, "https://api.minimoth.dev/v1/otp/send")

	minimoth := NewOTPMessanger()

	statusCode, err := minimoth.VerifyOTP(context.Background(), "+919103110267", 765646)
	if err != nil {
		t.Errorf("expected no error but got %v", err)
	}

	fmt.Println("statusCode is ", statusCode)
}
