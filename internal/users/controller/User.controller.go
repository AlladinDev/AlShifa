// Package controller implements various handlers for user module
package controller

import (
	"time"

	"github.com/AlladinDev/AlShifa/internal/shared/constants"
	response "github.com/AlladinDev/AlShifa/internal/shared/response"
	utils "github.com/AlladinDev/AlShifa/internal/shared/utils"
	interfaces "github.com/AlladinDev/AlShifa/internal/users/interfaces"

	"encoding/json"
	"net/http"
)

type UserController struct {
	Service interfaces.IService
}

func ReturnNewController(service interfaces.IService) *UserController {
	return &UserController{
		Service: service,
	}
}

func (controller *UserController) InitiateLogin(res http.ResponseWriter, req *http.Request) {
	var mobileNumber uint64
	ctx := req.Context()
	if err := json.NewDecoder(req.Body).Decode(&mobileNumber); err != nil {
		_ = utils.WriteResponse(res, http.StatusBadRequest, response.IAppError{
			Message:    "Invalid json Details",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusBadRequest,
		})
		return
	}

	//try to get the token otp_token from cookie also so that if this user has already generated an otp but hasnot received it
	// we can give him her the same otp back which is still fresh not expired and associated with its account
	// //this will make sure even if both otps come to mobile number user wont get confused which otp to submit top or bottom it means within the otp expiry time whicih will be fixed otp can be reused for better user experience
	tokenValue := ""
	//because if token is not present accessing otpToken.value will panic so if token is not present means fresh request for otp pass empty string then service layer will handle there on
	otpToken, tokenErr := req.Cookie(constants.NameOTPToken)

	if tokenErr == nil {
		tokenValue = otpToken.Value
	}
	token, err := controller.Service.BeginRegistration(ctx, mobileNumber, tokenValue)
	if err != nil {
		_ = utils.WriteResponse(res, err.StatusCode, err)
		return
	}

	http.SetCookie(res, &http.Cookie{
		Name:     constants.NameOTPToken,
		Value:    token,
		Expires:  time.Now().Add(constants.OTPExpiry),
		Secure:   true,
		HttpOnly: true,
		MaxAge:   int(constants.OTPExpiry.Seconds()),
		Path:     "/",
	})

	_ = utils.WriteResponse(res, http.StatusOK, &response.IAppSuccess{
		Message:    "Otp has been sent to your number for verification submit it back",
		Data:       nil,
		StatusCode: http.StatusOK,
	})
}

func (controller *UserController) VerifyLogin(res http.ResponseWriter, req *http.Request) {
	//now here try to get the token from cookie
	otpCookie, err := req.Cookie(constants.NameOTPToken)
	if err != nil {
		if err != http.ErrNoCookie {
			_ = utils.WriteResponse(res, http.StatusBadRequest, &response.IAppError{
				Message:    "No registration token found",
				Reason:     err.Error(),
				ErrorObj:   err,
				StatusCode: http.StatusBadRequest,
			})
			return
		}
		_ = utils.WriteResponse(res, http.StatusInternalServerError, &response.IAppError{
			Message:    "mobile verification failed",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		})
		return
	}

	var otp uint64
	if err := json.NewDecoder(req.Body).Decode(&otp); err != nil {
		_ = utils.WriteResponse(res, http.StatusBadRequest, response.IAppError{
			Message:    "invalid otp provided",
			StatusCode: http.StatusBadRequest,
			ErrorObj:   err,
			Reason:     err.Error(),
		})
	}

	result, verificationErr := controller.Service.FinishRegistration(req.Context(), otpCookie.Value, otp)
	if verificationErr != nil {
		_ = utils.WriteResponse(res, verificationErr.StatusCode, verificationErr)
		return
	}

	jwtToken, ok := result.Data.(string)
	if !ok {
		_ = utils.WriteResponse(res, http.StatusOK, &response.IAppError{
			Message:    "Failed to verify the number",
			ErrorObj:   nil,
			Reason:     "Failed to get the auth token for the user",
			StatusCode: http.StatusInternalServerError,
		})
	}

	//now set this authtoken in cookie
	http.SetCookie(res, &http.Cookie{
		Name:     constants.NameAuthToken,
		Value:    jwtToken,
		Path:     "/",
		Expires:  time.Now().Add(constants.JwtExpiryTime),
		Secure:   true,
		MaxAge:   int(constants.JwtExpiryTime.Seconds()),
		HttpOnly: true,
	})

	_ = utils.WriteResponse(res, http.StatusOK, &response.IAppSuccess{
		Message:    "mobile verified successfully now access our services ",
		Data:       nil,
		StatusCode: http.StatusOK,
	})

}
