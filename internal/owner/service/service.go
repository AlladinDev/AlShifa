// Package service provides service functions for owner module
package service

import (
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"strconv"
	"time"

	"github.com/AlladinDev/AlShifa/internal/owner/dtos"
	"github.com/AlladinDev/AlShifa/internal/owner/interfaces"
	"github.com/AlladinDev/AlShifa/internal/owner/models"
	"github.com/AlladinDev/AlShifa/internal/shared/constants"
	alshifaInterfaces "github.com/AlladinDev/AlShifa/internal/shared/interfaces"
	"github.com/AlladinDev/AlShifa/internal/shared/response"
	"github.com/AlladinDev/AlShifa/internal/shared/utils"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type userProfile struct {
	Email  string             `json:"email" bson:"email"`
	UserID primitive.ObjectID `json:"userID" bson:"userID"`
	Mobile string             `json:"mobile" bson:"mobile"`
}
type Service struct {
	repo            interfaces.IRepository
	Messanger       alshifaInterfaces.ISender
	passwordMatcher func(password string, hash string) (bool, error)
	fileUploader    alshifaInterfaces.IImageUploader
	calculateHash   func(data string) (hash string, err error)
	Cache           alshifaInterfaces.Cache[string, any]
	otpGenerator    func() (int, error)
	generateJWT     func(claims *constants.JwtCustomClaims) (string, error)
	generateKey     func() string
}

func NewService(repo interfaces.IRepository, GenerateJWT func(claims *constants.JwtCustomClaims) (string, error), Cache alshifaInterfaces.Cache[string, any], HashingFn func(data string) (string, error), OTPGenerator func() (int, error), FileUploader alshifaInterfaces.IImageUploader, Messanger alshifaInterfaces.ISender, PasswordMatcher func(password string, hash string) (bool, error)) *Service {
	return &Service{
		repo:            repo,
		Messanger:       Messanger,
		passwordMatcher: PasswordMatcher,
		fileUploader:    FileUploader,
		otpGenerator:    OTPGenerator,
		calculateHash:   HashingFn,
		Cache:           Cache,
		generateJWT:     GenerateJWT,
	}
}

var _ interfaces.IService = (*Service)(nil)

func (s *Service) RegisterOwner(ctx context.Context, ownerDetails models.Owner, photoFile *multipart.FileHeader) (string, *response.IAppError) {

	//first check whether this email or mobile already exists if yes throw error
	ownerExists, searchErr := s.repo.GetOwnerDetails(ctx, bson.M{"$or": []bson.M{
		{"email": ownerDetails.Email},
		{"mobile": ownerDetails.Mobile},
		{"aadhaarNumber": ownerDetails.AadhaarNumber},
	}})

	if searchErr != nil && searchErr != mongo.ErrNoDocuments {
		return "", &response.IAppError{
			Message:    "Failed to register owner",
			Reason:     searchErr.Error(),
			ErrorObj:   searchErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	if ownerExists != nil {
		return "", &response.IAppError{
			Message:    "Owner Already Exists with this email or mobile",
			Reason:     "This Email or mobile already exists",
			ErrorObj:   nil,
			StatusCode: http.StatusConflict,
		}
	}

	//add some default things like createdAt role
	ownerDetails.Role = constants.RoleclinicOwner
	ownerDetails.CreatedAt = time.Now()
	ownerDetails.EmailVerified = false
	ownerDetails.MobileVerified = false
	ownerDetails.AadhaarVerified = false
	ownerDetails.AccountOpeningAmountPaid = false
	ownerDetails.ID = primitive.NewObjectID()

	//hash the password now
	hashedPassword, hashingErr := utils.HashPasswordArgon2id(ownerDetails.Password)
	if hashingErr != nil {
		return "", &response.IAppError{
			Message:    "Failed to register owner",
			Reason:     hashingErr.Error(),
			ErrorObj:   hashingErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now update the raw password with this hashedpassword
	ownerDetails.Password = hashedPassword

	//now here open the file
	url, fileKey, err := s.fileUploader.Upload(ctx, photoFile, constants.BucketDoctorProfiles, ownerDetails.ID)
	if err != nil {
		return "", &response.IAppError{
			Message:    "Failed to register owner",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//update the ownerDetails with profile url and unique id of profile photo form uploader
	ownerDetails.Photo = url
	ownerDetails.PhotoID = fileKey

	//now here generate a unique otp and also expiry tume for otp
	otpExpiryTime := time.Now().Add(constants.OTPExpiry)
	otp, otpError := s.otpGenerator()
	if otpError != nil {
		return "", &response.IAppError{
			Message:    "Registration Failed",
			Reason:     otpError.Error(),
			ErrorObj:   otpError,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now create payload
	payload := dtos.OwnerRegistrationOtpPayload{
		OTP:          otp,
		ExpiresAt:    otpExpiryTime,
		OwnerDetails: ownerDetails,
	}

	///now in order to save this payload into cache with a key generate a strong random key
	randomStrongCacheKey := s.generateKey()

	//now save this payload in cache with this randomStrongKey as cache key
	if err := s.Cache.Set(ctx, randomStrongCacheKey, payload, constants.OTPExpiry); err != nil {
		return "", &response.IAppError{
			Message:    "Registration Failed",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now send otp to user
	_, otpSendingErr := s.Messanger.Send(ctx, alshifaInterfaces.MessageRequest{
		To:           ownerDetails.Email,
		Type:         constants.MessageTypeOTP,
		Medium:       constants.MessageMediumEmail,
		TemplateName: constants.TemplateNameEmailOTPAUTH,
		LanguageCode: "en",
		BodyParams:   []alshifaInterfaces.MessageBodyParams{},
	})

	if otpSendingErr != nil {
		return "", &response.IAppError{
			Message:    "Failed to register owner",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now send the cacheRandomStrongKey back to user and user will submit it back with otp
	return randomStrongCacheKey, nil
}

func (s *Service) GetOwnerByID(ctx context.Context, ownerID primitive.ObjectID) (*models.Owner, *response.IAppError) {
	owner, err := s.repo.GetOwnerByID(ctx, ownerID)
	if err != nil {
		errMsg := "Failed to Fetch OwnerDetails"
		errStatusCode := http.StatusInternalServerError
		if err == mongo.ErrNoDocuments {
			errMsg = "Owner Doesnt Exist"
			errStatusCode = http.StatusNotFound
		}
		return nil, &response.IAppError{
			Message:    errMsg,
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: errStatusCode,
		}
	}

	//hide owner password dont sent it to frontend
	owner.Password = ""
	return owner, nil
}

func (s *Service) GetOwnerDetails(ctx context.Context, filters bson.M) (*models.Owner, *response.IAppError) {
	owner, err := s.repo.GetOwnerDetails(ctx, filters)
	if err != nil {
		return nil, &response.IAppError{
			Message:    "Failed to fetch ownerdetails",
			Reason:     err.Error(),
			StatusCode: http.StatusInternalServerError,
		}
	}

	return owner, nil
}

func (s *Service) VerifyOwnerRegisterOtp(ctx context.Context, otp int, otpAuthToken string) (string, *response.IAppError) {
	//now based on this otpAuthToken lookup the redis for otpPayload
	payloadAny, err := s.Cache.GetAndDelete(ctx, otpAuthToken)
	if err != nil {
		return "", &response.IAppError{
			Message:    "OTP Expired request for new otp",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now convert this payloadAny into otpPayload type  to access its content
	otpPayload, ok := payloadAny.(dtos.OwnerRegistrationOtpPayload)
	if !ok {
		return "", &response.IAppError{
			Message:    "Registration Failed",
			Reason:     "otp payload is invalid",
			ErrorObj:   nil,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//in cache we already have cache ttl so expired tokens case will be handled in preceeding code lines but dont trust cache ttl only here also manually
	// check for otp expiration because maybe we have not set the ttl or is not accurate
	if time.Now().After(otpPayload.ExpiresAt) {
		return "", &response.IAppError{
			Message:    "OTP expired request for a new otp",
			Reason:     "otp is expired",
			ErrorObj:   nil,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now check here if email aadhaar mobile number already exists for another safety check
	findQuery := bson.M{"$or": []bson.M{
		{"email": otpPayload.OwnerDetails.Email},
		{"mobile": otpPayload.OwnerDetails.Mobile},
		{"aadhaarNumber": otpPayload.OwnerDetails.AadhaarNumber},
	}}

	existingOwner, err := s.repo.GetOwnerDetails(ctx, findQuery)
	if err != nil {
		if err != mongo.ErrNoDocuments {
			return "", &response.IAppError{
				Message:    "Failed to authenticate User",
				ErrorObj:   err,
				Reason:     err.Error(),
				StatusCode: http.StatusInternalServerError,
			}
		}
	}

	if existingOwner != nil {
		return "", &response.IAppError{
			Message:    "Email or mobile or aadhaar number already exists ,login instead",
			ErrorObj:   nil,
			Reason:     "Duplicate unique fields login instead",
			StatusCode: http.StatusConflict,
		}
	}

	//now here set email verified as true as
	otpPayload.OwnerDetails.EmailVerified = true

	//now as here as everything is correct save the user
	if err := s.repo.RegisterOwner(ctx, otpPayload.OwnerDetails); err != nil {
		return "", &response.IAppError{
			Message:    "Failed to authenticate User",
			ErrorObj:   err,
			Reason:     err.Error(),
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now as everything is ok user has also been created so generate jwt token
	jwtToken, err := utils.GenerateJWT(&constants.JwtCustomClaims{
		UserID:     otpPayload.OwnerDetails.ID.Hex(),
		Mobile:     strconv.FormatUint(otpPayload.OwnerDetails.Mobile, 10),
		Email:      otpPayload.OwnerDetails.Email,
		IsVerified: true,
		Role:       otpPayload.OwnerDetails.Role,
	})

	if err != nil {
		return "", &response.IAppError{
			Message:    "Failed to authenticate User",
			ErrorObj:   err,
			Reason:     err.Error(),
			StatusCode: http.StatusInternalServerError,
		}
	}

	return jwtToken, nil

}

func (s *Service) InitiateLogin(ctx context.Context, email string, password string) (temporaryLoginToken string, err *response.IAppError) {
	//first check whether this email exists or not
	owner, ownerSearchErr := s.repo.GetOwnerDetails(ctx, bson.M{"email": email})
	if ownerSearchErr != nil {
		if errors.Is(ownerSearchErr, mongo.ErrNoDocuments) {
			return "", &response.IAppError{
				Message:    "this email doesnt exist",
				Reason:     ownerSearchErr.Error(),
				ErrorObj:   ownerSearchErr,
				StatusCode: http.StatusNotFound,
			}
		} else {
			return "", &response.IAppError{
				Message:    "Login Failed",
				Reason:     ownerSearchErr.Error(),
				ErrorObj:   ownerSearchErr,
				StatusCode: http.StatusInternalServerError,
			}
		}
	}

	//now check whether the password matches or not
	passwordMatches, matchingErr := s.passwordMatcher(password, owner.Password)
	if matchingErr != nil {
		return "", &response.IAppError{
			Message:    "Login Failed",
			Reason:     matchingErr.Error(),
			ErrorObj:   matchingErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	if !passwordMatches {
		return "", &response.IAppError{
			Message:    "invalid email or password",
			Reason:     "password or email is incorrect",
			ErrorObj:   nil,
			StatusCode: http.StatusBadRequest,
		}
	}

	//now here generate a unique otp which can be sent to user
	otp, otpErr := s.otpGenerator()
	if otpErr != nil {
		return "", &response.IAppError{
			Message:    "Login Failed",
			Reason:     otpErr.Error(),
			ErrorObj:   otpErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now for this otp create expirytime for this otp
	otpExpiryTime := time.Now().Add(constants.OTPExpiry)

	//now here as everything is correct make a payload containing this ownerid and also an otp hashed with expiry time
	otpPayload := dtos.OTPPayload{
		OTP:       otp,
		UserID:    owner.ID,
		ExpiresAt: otpExpiryTime,
	}

	//now to save this otppayload in cache we need a strong random key generate it and save otpPayload in cache with this key
	cacheKey := s.generateKey()

	//now save this  otpPayload in cache with this cacheKey
	if err := s.Cache.Set(ctx, cacheKey, otpPayload, constants.OTPExpiry); err != nil {
		return "", &response.IAppError{
			Message:    "Login Failed",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now here send the otp to owner through messanger
	_, otpSendingErr := s.Messanger.Send(ctx, alshifaInterfaces.MessageRequest{
		To:           owner.Email,
		Type:         constants.MessageTypeOTP,
		Medium:       constants.MessageMediumEmail,
		TemplateName: "",
		LanguageCode: "en",
		BodyParams:   []alshifaInterfaces.MessageBodyParams{},
	})

	if otpSendingErr != nil {
		return "", &response.IAppError{
			Message:    "Login Failed",
			Reason:     otpSendingErr.Error(),
			ErrorObj:   otpSendingErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now send this otpPayload back
	return cacheKey, nil
}

func (s *Service) VerifyLogin(ctx context.Context, temporaryLoginToken string, otp int) (jwtToken string, err *response.IAppError) {
	//now using this temporaryLoginToken lookup the cache to fetch otpPayload
	otpPayloadAny, otpPayloadFetchingErr := s.Cache.GetAndDelete(ctx, temporaryLoginToken)
	if otpPayloadFetchingErr != nil {
		return "", &response.IAppError{
			Message:    "OTP has expired request a fresh otp",
			Reason:     otpPayloadFetchingErr.Error(),
			ErrorObj:   otpPayloadFetchingErr,
			StatusCode: http.StatusBadRequest,
		}
	}

	//now convert this otpPayloadAny into correct otpPayload to access its contents
	otpPayload, ok := otpPayloadAny.(dtos.OTPPayload)
	if !ok {
		return "", &response.IAppError{
			Message:    "Login Failed",
			Reason:     "otp payload is  invalid",
			StatusCode: http.StatusInternalServerError,
			ErrorObj:   nil,
		}
	}

	//now  we already have handled otp expiry in redis cache but still check here also maybe the ttl has not been set
	if time.Now().After(otpPayload.ExpiresAt) {
		return "", &response.IAppError{
			Message:    "OTP Expired request a fresh otp",
			Reason:     "this otp has expired",
			ErrorObj:   nil,
			StatusCode: http.StatusBadRequest,
		}
	}

	//now compare otp here
	if otpPayload.OTP != otp {
		return "", &response.IAppError{
			Message:    "Invalid otp submit correct otp",
			Reason:     "otp is incorrect",
			ErrorObj:   nil,
			StatusCode: http.StatusInternalServerError,
		}
	}

	///now based on otpPayload.userID get the user id details to make the jwt payload
	user, userFetchingErr := s.repo.GetOwnerByID(ctx, otpPayload.UserID)
	if userFetchingErr != nil {
		return "", &response.IAppError{
			Message:    "Login failed",
			Reason:     userFetchingErr.Error(),
			ErrorObj:   userFetchingErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	jwtPayload := constants.JwtCustomClaims{
		UserID: user.ID.Hex(),
		Email:  user.Email,
		Mobile: strconv.FormatUint(user.Mobile, 10),
		Role:   constants.RoleclinicOwner,
	}

	jwt, jwtErr := s.generateJWT(&jwtPayload)
	if jwtErr != nil {
		return "", &response.IAppError{
			Message:    "Login failed",
			Reason:     jwtErr.Error(),
			ErrorObj:   jwtErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	return jwt, nil
}
