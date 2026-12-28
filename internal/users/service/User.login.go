package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/AlladinDev/AlShifa/internal/shared/constants"
	appInterfaces "github.com/AlladinDev/AlShifa/internal/shared/interfaces"
	"github.com/AlladinDev/AlShifa/internal/shared/response"
	"github.com/AlladinDev/AlShifa/internal/users/dtos"
	interfaces "github.com/AlladinDev/AlShifa/internal/users/interfaces"
	"github.com/AlladinDev/AlShifa/internal/users/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type Service struct {
	Cache        appInterfaces.Cache[string, any]
	Repo         interfaces.IRepository
	Notifier     appInterfaces.ISender
	OTPGenerator func() (randomNumber int, err error)
	JwtGenerator func(clams *constants.JwtCustomClaims) (jwt string, err error)
	KeyGenerator func(length uint8) (key string, err error)
}

func NewService(cache appInterfaces.Cache[string, any],
	repo interfaces.IRepository,
	keyGenerator func(length uint8) (key string, err error),
	otpGenerator func() (randomNumber int, err error),
	notifier appInterfaces.ISender,
	jwtGenerator func(claims *constants.JwtCustomClaims) (jwt string, err error),
) interfaces.IService {
	return &Service{
		Cache:        cache,
		Repo:         repo,
		Notifier:     notifier,
		JwtGenerator: jwtGenerator,
		OTPGenerator: otpGenerator,
		KeyGenerator: keyGenerator,
	}
}

// function SendWhatsappOTP is a helper function just give it the number and it will send otp otp this is for reducing code lines
func (s *Service) sendWhatsappOTP(ctx context.Context, mobileNumber uint64, otp int) (*appInterfaces.SendResponse, error) {
	//prepare the msg and send it to mobile number
	whatsappRes, whatsappErr := s.Notifier.Send(ctx, appInterfaces.MessageRequest{
		To:     strconv.FormatUint(mobileNumber, 10),
		Type:   constants.MessageTypeOTP,
		Medium: constants.MessageMediumWhatsapp,
		BodyParams: []appInterfaces.MessageBodyParams{
			{Type: "string",
				Text: fmt.Sprintf("%d", otp),
			},
		},
		TemplateName: constants.TemplateNameWhatsappOTPAuth,
		LanguageCode: "en",
	})

	return whatsappRes, whatsappErr
}

func (s *Service) BeginRegistration(ctx context.Context, mobileNumber uint64, optionalOTPToken string) (authToken string, err *response.IAppError) {
	fmt.Println(optionalOTPToken)
	//using this optionalOTPToken see if user already has otp issued in redis and is not expired then return the same otp back
	//this ensures even if user receives new and old otp withing same expiry range user can submit any of two instead of
	// getting confused which one to submit top otp or bottom otp in message section so it is good for user experience
	// but make sure to send otp to that mobile number inside redis payload not this curren passed otp in this case to prevent account hijacking attemtp
	if optionalOTPToken != "" {
		//do redis lookup
		otpPayloadAny, err := s.Cache.Get(ctx, optionalOTPToken)
		//err nil means otp payload exists in cache
		if err == nil {
			otpPayload, ok := otpPayloadAny.(dtos.OTPPayload)
			if !ok {
				return "", &response.IAppError{
					Message:    "Failed to login",
					Reason:     "otp payload is invalid",
					ErrorObj:   nil,
					StatusCode: http.StatusInternalServerError,
				}
			}

			//now at this point it means otp payload exists but check its expiry and if not expired then send otp to payload.mobileNumber
			// if otp is expired no worris then this function will work as fresh attempt to generate otp
			if time.Now().Before(otpPayload.ExpiresAt) {
				//here it means otp has not expired so send the otp now to payload.mobileNumber
				// first parse otpPayload.Data into uint64 mobile number format
				payloadMobileNumber, ok := otpPayload.Data.(uint64)
				if !ok {
					return "", &response.IAppError{
						Message:    "Failed to login",
						Reason:     "otp payload is invalid",
						ErrorObj:   nil,
						StatusCode: http.StatusInternalServerError,
					}
				}
				//make sure to send otp to payload.MobileNumber instead of using mobileNumber passed to this function otherwise there is possibility of account hijacking
				// by stoling otpToken of any user and passing own number to get otp and getting his account access
				_, whatsappErr := s.sendWhatsappOTP(ctx, payloadMobileNumber, int(otpPayload.OTP))
				if whatsappErr != nil {
					return "", &response.IAppError{
						Message:    "Failed to verify your number",
						Reason:     whatsappErr.Error(),
						ErrorObj:   whatsappErr,
						StatusCode: http.StatusInternalServerError,
					}
				}

				//now as everything is ok return the otpToken back
				return optionalOTPToken, nil
			}
		}
	}

	//here first we have to check whether this mobile already exists if yes then throw error account already exists
	userExists, existingCheck := s.Repo.GetUserDetails(ctx, bson.M{"mobile": mobileNumber})
	if existingCheck != nil {
		//if this is some other db error then throw it back , but if it mongo.ErrNoDocuments means user doesnt exist then proceed as it means user doesnt exist
		if !errors.Is(existingCheck, mongo.ErrNoDocuments) {
			return "", &response.IAppError{
				Message:    "Failed to create your account",
				Reason:     existingCheck.Error(),
				ErrorObj:   userExists,
				StatusCode: http.StatusInternalServerError,
			}
		}
	}

	//reuse some things like otp expiry time otppayload to reduce code lines but update intent accordingly
	otp, otpError := s.OTPGenerator()
	if otpError != nil {
		return "", &response.IAppError{
			Message:    "Failed to verify your number",
			Reason:     otpError.Error(),
			ErrorObj:   otpError,
			StatusCode: http.StatusInternalServerError,
		}
	}
	expiryTime := time.Now().Add(constants.OTPExpiry)

	//now prepare the otp payload
	otpPayload := dtos.OTPPayload{
		OTP:                uint64(otp),
		Data:               mobileNumber,
		ExpiresAt:          expiryTime,
		IntentRegistration: false,
	}

	fmt.Println(otpPayload.OTP)

	//now prepare the cache key for that use random key generator to generate secure cache key
	uniqueKey, keyError := s.KeyGenerator(20)
	if keyError != nil {
		return "", &response.IAppError{
			Message:    "Failed to Login user",
			Reason:     keyError.Error(),
			ErrorObj:   keyError,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//logic for when user exists means this function will work as begin login instead of creating the user account
	if userExists != nil {
		//now save this payload in Cache
		if err := s.Cache.Set(ctx, uniqueKey, otpPayload, constants.OTPExpiry); err != nil {
			return "", &response.IAppError{
				Message:    "Failed to login",
				Reason:     err.Error(),
				ErrorObj:   err,
				StatusCode: http.StatusInternalServerError,
			}
		}

		//prepare the msg and send it to mobile number
		_, whatsappErr := s.sendWhatsappOTP(ctx, mobileNumber, otp)
		if whatsappErr != nil {
			///since whatsapp error delete the cache entry also
			s.Cache.Delete(ctx, uniqueKey)

			return "", &response.IAppError{
				Message:    "Failed to Login user",
				Reason:     whatsappErr.Error(),
				ErrorObj:   whatsappErr,
				StatusCode: http.StatusInternalServerError,
			}
		}

		//now as everything is done in cache we stored the otp payload and also otp is sent now send 200 status to user telling it to submit the otp received
		return uniqueKey, nil
	}

	//here at this step it means user doesnt exist so update the intent in otp payload as true means intent is registration and save it in cache
	otpPayload.IntentRegistration = true

	if err := s.Cache.Set(ctx, uniqueKey, otpPayload, constants.OTPExpiry); err != nil {
		return "", &response.IAppError{
			Message:    "Failed to register the mobile number",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//prepare the msg and send it to mobile number
	_, whatsappErr := s.sendWhatsappOTP(ctx, mobileNumber, otp)
	if whatsappErr != nil {
		///since whatsapp error delete the cache entry also
		s.Cache.Delete(ctx, uniqueKey)
		return "", &response.IAppError{
			Message:    "Failed to Login user",
			Reason:     whatsappErr.Error(),
			ErrorObj:   whatsappErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now at this stage as everything is ok send this unique key to user in readonly js protected cookie which user will send back with otp to verify the mobileNumber
	//here at this stage means user doesnt exist we have send the otp and saved the otp payload in cache also so now send 200 response back
	//telling the user to submit the otp sent
	return uniqueKey, nil

}

func (s *Service) FinishRegistration(ctx context.Context, uniqueKey string, otp uint64) (resp *response.IAppSuccess, err *response.IAppError) {
	//here using the uniquekey find the otp payload from Cache  compare the otp and also check if its expired or not and also check this otp
	otpPayloadAny, payloadFetchingErr := s.Cache.GetAndDelete(ctx, uniqueKey)
	if payloadFetchingErr != nil {
		return nil, &response.IAppError{
			Message:    "Failed to verify the number",
			Reason:     payloadFetchingErr.Error(),
			ErrorObj:   payloadFetchingErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	fmt.Printf("%+v", otpPayloadAny)

	//now convert this otppayloadany into otppayload type by type casting it
	otpPayload, ok := otpPayloadAny.(dtos.OTPPayload)
	if !ok {
		return nil, &response.IAppError{
			Message:    "Failed to verify the number",
			Reason:     "Invalid otp payload",
			ErrorObj:   nil,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now as we have otppayload from cache verify the otp send with otp stored against this unique key
	if otpPayload.OTP != otp {
		return nil, &response.IAppError{
			Message:    "Invalid otp plz try again with correct one",
			Reason:     "otp send is invalid",
			ErrorObj:   nil,
			StatusCode: http.StatusBadRequest,
		}
	}

	//now here check for otp expiry time
	if time.Now().After(otpPayload.ExpiresAt) {
		return nil, &response.IAppError{
			Message:    "otp expired regenerate new otp",
			Reason:     "otp has expired",
			ErrorObj:   nil,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//extract the mobile number from payload we need it
	mobileNumber, ok := otpPayload.Data.(uint64)

	//now as everything is ok now based on intent register or login the user first deal with intent for login
	if !otpPayload.IntentRegistration {
		//as intent is for login get the user from  db using above mobileNumber
		user, userFetchingErr := s.Repo.GetUserDetails(ctx, bson.M{"mobile": mobileNumber})
		if userFetchingErr != nil {
			return nil, &response.IAppError{
				Message:    "Login Failed",
				Reason:     userFetchingErr.Error(),
				ErrorObj:   userFetchingErr,
				StatusCode: http.StatusInternalServerError,
			}
		}

		//now as we have fetched the user using its values like role mobile number prepare the jwt payload
		jwtToken, jwtError := s.JwtGenerator(&constants.JwtCustomClaims{
			Role:       user.Role,
			UserID:     user.ID.String(),
			Mobile:     strconv.FormatUint(user.Mobile, 10),
			IsVerified: true,
		})

		if jwtError != nil {
			return nil, &response.IAppError{
				Message:    "Login Failed",
				Reason:     jwtError.Error(),
				ErrorObj:   jwtError,
				StatusCode: http.StatusInternalServerError,
			}
		}

		//now as jwt token has been created so send it back as data
		return &response.IAppSuccess{
			Message:    "Logged in Successfully",
			Data:       jwtToken,
			StatusCode: http.StatusOK,
		}, nil
	}

	//now here it means intent is registration means user doesnt exist so create user and send the jwt back
	creationTime := time.Now()
	userID := primitive.NewObjectID()
	newUser := models.User{
		Mobile:    mobileNumber,
		Role:      constants.RoleUser,
		CreatedAt: creationTime,
		UpdatedAt: creationTime,
		ID:        userID,
	}

	if registrationErr := s.Repo.CreateUser(ctx, &newUser); err != nil {
		return nil, &response.IAppError{
			Message:    "Failed to register user",
			Reason:     registrationErr.Error(),
			ErrorObj:   registrationErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//here it means user was registered successfully so send jwt token from here also so user doesnt need to login at registration step for better user experience
	jwtToken, tokenError := s.JwtGenerator(&constants.JwtCustomClaims{
		Role:       constants.RoleUser,
		UserID:     userID.String(),
		Mobile:     strconv.FormatUint(mobileNumber, 10),
		IsVerified: true,
	})

	if tokenError != nil {
		return nil, &response.IAppError{
			Message:    "Failed to register mobile number",
			Reason:     tokenError.Error(),
			ErrorObj:   tokenError,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//here it means everything is ok so send the token back as data
	return &response.IAppSuccess{
		Message:    "Registered and Logged in successfully",
		Data:       jwtToken,
		StatusCode: http.StatusCreated,
	}, nil
}
