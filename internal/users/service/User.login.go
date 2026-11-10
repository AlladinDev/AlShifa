// Package service provides service layer functions for user module
package service

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/AlladinDev/AlShifa/internal/shared/constants"
	appInterfaces "github.com/AlladinDev/AlShifa/internal/shared/interfaces"
	"github.com/AlladinDev/AlShifa/internal/shared/response"
	"github.com/AlladinDev/AlShifa/internal/users/interfaces"
	"github.com/AlladinDev/AlShifa/internal/users/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type Service struct {
	otpGenerator func() string
	hashingFn    func(data string) (string, error)
	encryptionFn func(data any) (string, error)
	otpNotifier  appInterfaces.IOTPSender
	decryptionFn func(token string) ([]byte, error)
	verifyHash   func(input string, hash string) (bool, error)
	generateJWT  func(token *constants.JwtCustomClaims) (string, error)
	repo         interfaces.IRepository
}

var _ interfaces.IService = (*Service)(nil)

func ReturnNewService(
	OTPGenerator func() string,
	HashingFn func(data string) (string, error),
	DecryptionFn func(token string) ([]byte, error),
	EncryptionFn func(data any) (string, error),
	OTPNotifier appInterfaces.IOTPSender,
	VerifyHash func(input string, hash string) (bool, error),
	GenerateJWT func(claims *constants.JwtCustomClaims) (string, error),
	Repository interfaces.IRepository,
) *Service {
	return &Service{
		otpGenerator: OTPGenerator,
		hashingFn:    HashingFn,
		decryptionFn: DecryptionFn,
		encryptionFn: EncryptionFn,
		otpNotifier:  OTPNotifier,
		verifyHash:   VerifyHash,
		generateJWT:  GenerateJWT,
		repo:         Repository,
	}
}

// InitiateLoginOTP generates and sends a one-time password (OTP) to the
// provided mobile number and returns an encrypted payload that can later be
// used to verify the OTP.
//
// The complete flow is:
//
//  1. Generate a new OTP.
//  2. Hash the generated OTP.
//  3. Create an OTP payload containing:
//     - the hashed OTP,
//     - the expiration time,
//     - the user's mobile number.
//  4. Encrypt the OTP payload.
//  5. Send the plain OTP to the user's mobile number through the notifier.
//  6. Return the encrypted payload.
//
// The plain OTP itself is never returned to the caller. It is only included
// in the notification sent to the user's mobile number.
//
// The encrypted payload contains the information required by the subsequent
// OTP verification process. Since the OTP is stored only in hashed form
// inside the payload, the verification process can later compare the OTP
// supplied by the user against the stored hash.
//
// The method follows a fail-fast approach. If any operation fails, the
// remaining operations are not executed and an IAppError is returned.
//
// Error flow:
//
//	OTP generation
//	    │
//	    ▼
//	OTP hashing ────────── failure ──► return error
//	    │
//	    ▼
//	Create OTP payload
//	    │
//	    ▼
//	Encrypt payload ────── failure ──► return error
//	    │
//	    ▼
//	Send OTP notification ─ failure ─► return error
//	    │
//	    ▼
//	Return encrypted payload
//
// The context is accepted so that the method follows the service-layer
// convention for request-scoped operations. Currently, the context is not
// directly used by the operations inside this method because the configured
// OTP generator, hashing function, encryption function, and notifier do not
// require it.
//
// Parameters:
//
//	ctx
//	    Context associated with the current request or operation.
//
//	mobileNumber
//	    Mobile number to which the OTP should be sent. This value is also
//	    stored inside the encrypted OTP payload so that the subsequent
//	    verification process can associate the OTP with the same mobile
//	    number.
//
// Returns:
//
//	string
//	    The encrypted OTP payload when all operations succeed. An empty
//	    string is returned when any operation fails.
//
//	*response.IAppError
//	    nil when the operation succeeds. Otherwise, an IAppError containing:
//	    - a generic failure message,
//	    - the underlying reason,
//	    - the original error object,
//	    - HTTP 500 Internal Server Error status.
//
// Security considerations:
//
//   - The plain OTP is never returned from the service.
//   - Only the hash of the OTP is placed inside the OTP payload.
//   - The OTP payload is encrypted before being returned.
//   - The plain OTP is sent only through the configured notification
//     mechanism.
//   - If encryption fails, the OTP is not sent.
//   - If notification fails, the encrypted payload is not returned.
//
// The ordering of encryption before notification is intentional. This
// ensures that the caller receives a usable verification payload only when
// both payload creation and OTP delivery have succeeded.
func (s *Service) InitiateLoginOTP(
	ctx context.Context,
	mobileNumber string,
) (string, *response.IAppError) {
	// Encrypt the OTP payload before returning it to the caller.
	//encrypted payload will contain the mobile number on which the otp is sent
	// The encrypted payload will later be provided during OTP verification
	//in verify function we use this encrypted payload to get the number back and use passed otp to do verification using inbuilt verify otp function of otp module
	encryptedPayload, encryptionErr := s.encryptionFn(mobileNumber)

	if encryptionErr != nil {
		return "", &response.IAppError{
			Message:    "failed to login user",
			Reason:     encryptionErr.Error(),
			ErrorObj:   encryptionErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	// // Construct the notification message containing the plain OTP.
	// //
	// // The plain OTP is intentionally used only here. It is not included in
	// // the encrypted payload in plain form and is not returned to the caller.
	// message := fmt.Sprintf(
	// 	"otp to verify your mobile number is %s valid for %s minutes",
	// 	otp,
	// 	constants.OTPExpiry,
	// )

	// Send the OTP to the user's mobile number.
	//
	// If notification fails, do not return the encrypted payload because
	// the user has not successfully received the OTP required to verify
	// the login request.
	_, err := s.otpNotifier.SendOTP(
		ctx,
		mobileNumber,
		time.Now().Add(constants.OTPExpiry),
	)
	if err != nil {
		return "", &response.IAppError{
			Message:    "failed to login user",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	// All operations completed successfully:
	//
	// Return the encrypted payload to the caller.
	return encryptedPayload, nil
}

func (s *Service) VerifyLoginOTP(
	ctx context.Context,
	loginCookie string,
	OTP uint32,
) (string, *response.IAppError) {

	// First decrypt the login cookie.
	//
	// The cookie contains the encrypted OTP payload generated during
	// the OTP initiation process.
	decryptedToken, decryptionErr := s.decryptionFn(loginCookie)

	if decryptionErr != nil {
		return "", &response.IAppError{
			Message:    "failed to verify otp",
			Reason:     decryptionErr.Error(),
			ErrorObj:   decryptionErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	// Convert the decrypted data into its OTPPayload representation.
	// OTPPayload contains
	//	MobileNumber on which otp was sent
	mobileNumber := ""

	if err := json.Unmarshal(decryptedToken, &mobileNumber); err != nil {
		return "", &response.IAppError{
			Message:    "failed to verify otp",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now call the otpnotifier for verifying the otp because minimoth which we are using is itself generating otp so it will auto verify it we cant do it
	otpMatches, err := s.otpNotifier.VerifyOTP(ctx, mobileNumber, OTP)
	if err != nil {
		return "", &response.IAppError{
			Message:    "otp verification failed",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusBadRequest,
		}
	}
	if !otpMatches {
		return "", &response.IAppError{
			Message:    "OTP Verification failed",
			Reason:     "otp is invalid",
			ErrorObj:   "otp doesnt match",
			StatusCode: http.StatusBadRequest,
		}
	}

	// At this point the mobile number has been successfully verified.
	//
	// Create the initial JWT claims. The ID and email will be populated
	// after checking whether the user already exists.
	jwtPayload := &constants.JwtCustomClaims{
		Role:       constants.RoleUser,
		Mobile:     mobileNumber,
		Email:      "",
		IsVerified: true,
	}

	// Search for an existing user using the verified mobile number.
	existingUser, userFetchingErr := s.repo.GetUserDetails(
		ctx,
		bson.M{
			"mobile": mobileNumber,
		},
	)

	if userFetchingErr != nil {

		// If no user exists, create a new user.
		if userFetchingErr == mongo.ErrNoDocuments {

			// Create a minimal user account.
			//
			// The mobile number has already been verified through the OTP
			// process, so it can safely be associated with the new account.
			newUser := models.User{
				Name:      "",
				Role:      constants.RoleUser,
				Email:     "",
				ID:        primitive.NewObjectID(),
				CreatedAt: time.Now(),
				Mobile:    mobileNumber,
				Password:  "",
			}

			// Persist the newly created user.
			if err := s.repo.CreateUser(ctx, &newUser); err != nil {
				return "", &response.IAppError{
					Message:    "Failed to verify user",
					Reason:     err.Error(),
					ErrorObj:   err,
					StatusCode: http.StatusInternalServerError,
				}
			}

			// Store the newly created user's ID in the JWT claims.
			//
			// Email remains empty because the new user has not completed
			// their profile yet.
			jwtPayload.ID = newUser.ID.String()

		} else {

			// Any repository error other than "user not found" means
			// that the user could not be safely retrieved.
			return "", &response.IAppError{
				Message:    "Failed to verify user",
				Reason:     userFetchingErr.Error(),
				ErrorObj:   userFetchingErr,
				StatusCode: http.StatusInternalServerError,
			}
		}
	}

	// If the JWT ID is still empty, the user already existed.
	//
	// Use the existing user's ID and email in the JWT payload.
	//
	// For a newly created user, jwtPayload.ID was already populated above,
	// so this block is skipped.
	if jwtPayload.ID == "" {
		jwtPayload.ID = existingUser.ID.Hex()
		jwtPayload.Email = existingUser.Email
	}

	// Generate the actual signed JWT from the completed claims.
	token, err := s.generateJWT(jwtPayload)

	if err != nil {
		return "", &response.IAppError{
			Message:    "failed to verify otp",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	// OTP verification and user authentication are complete.
	//
	// Return the JWT login token to the caller.
	return token, nil
}
