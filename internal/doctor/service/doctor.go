// Package doctorservice provides the core business logic for doctor registration,
// verification, and profile-related operations.
package doctorservice

import (
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"strconv"
	"time"

	doctorDtos "github.com/AlladinDev/AlShifa/internal/doctor/dtos"
	doctorinterfaces "github.com/AlladinDev/AlShifa/internal/doctor/interfaces"
	doctormodels "github.com/AlladinDev/AlShifa/internal/doctor/models"
	"github.com/AlladinDev/AlShifa/internal/shared/constants"
	"github.com/AlladinDev/AlShifa/internal/shared/customerrors"
	appInterface "github.com/AlladinDev/AlShifa/internal/shared/interfaces"
	"github.com/AlladinDev/AlShifa/internal/shared/response"
	"github.com/AlladinDev/AlShifa/internal/shared/utils"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type IService struct {
	repo          doctorinterfaces.IRepository
	OTPGenerator  func() (int, error)
	keyGenerator  func() string
	imageUploader appInterface.IImageUploader
	messanger     appInterface.ISender
	decryptionFn  func(token string) ([]byte, error)
	clinicModule  doctorinterfaces.IClinic
	encryptionFn  func(data any) (string, error)
	jwtGenerator  func(claims *constants.JwtCustomClaims) (string, error)
	calculateHash func(data string) (string, error)
	hashVerifier  func(rawString string, hash string) (bool, error)
	cache         appInterface.Cache[string, any]
}

func NewService(Repo doctorinterfaces.IRepository,
	OTPGenerator func() (int, error),
	ImageUploader appInterface.IImageUploader,
	Messanger appInterface.ISender,
	HashingFn func(data string) (string, error),
	ClinicModule doctorinterfaces.IClinic,
	GenerateJWT func(claims *constants.JwtCustomClaims) (string, error),
	HashVerifier func(rawString string, hash string) (bool, error),
	KeyGenerator func() string,
	Cache appInterface.Cache[string, any],
) doctorinterfaces.IService {
	return &IService{
		repo:          Repo,
		OTPGenerator:  OTPGenerator,
		imageUploader: ImageUploader,
		messanger:     Messanger,
		clinicModule:  ClinicModule,
		hashVerifier:  HashVerifier,
		jwtGenerator:  GenerateJWT,
		calculateHash: HashingFn,
		keyGenerator:  KeyGenerator,
		cache:         Cache,
	}
}

func (s *IService) GetDoctorDetails(ctx context.Context, ID primitive.ObjectID) (*doctormodels.Doctor, *response.IAppError) {
	doctor, err := s.repo.FetchDoctor(ctx, bson.M{"_id": ID})
	if err != nil {
		return nil, &response.IAppError{
			Message:    "Failed To fetch Doctor details",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	return doctor, nil
}

func (s *IService) RegisterDoctor(ctx context.Context, doctorDetails *doctormodels.Doctor, profilePhotoFile *multipart.FileHeader, certificates []*multipart.FileHeader) (string, *response.IAppError) {
	//check if this doctor already exists
	existingDoctor, err := s.repo.FetchDoctor(ctx, bson.M{"$or": []bson.M{
		{"email": doctorDetails.Email},
		{"aadhaarNumber": doctorDetails.AadhaarNumber},
		{"mobile": doctorDetails.Mobile},
	}})
	if err != nil {
		if err != mongo.ErrNoDocuments {
			return "", &response.IAppError{
				Message:    "Doctor Registration Failed",
				Reason:     err.Error(),
				ErrorObj:   err,
				StatusCode: http.StatusInternalServerError,
			}
		}
	}

	if existingDoctor != nil {
		return "", &response.IAppError{
			Message:    "Email or mobile already exists",
			Reason:     "Email or mobile Already Exists",
			ErrorObj:   errors.New("doctor already exists"),
			StatusCode: http.StatusConflict,
		}
	}

	doctorDetails.ID = primitive.NewObjectID()

	// Upload profile photo
	if profilePhotoFile != nil {
		profilePhotoURL, photoKey, uploadErr := s.imageUploader.Upload(ctx, profilePhotoFile, constants.BucketDoctorProfiles, doctorDetails.ID)
		if uploadErr != nil {
			return "", &response.IAppError{
				Message:    "Doctor Registration Failed",
				Reason:     uploadErr.Error(),
				ErrorObj:   uploadErr,
				StatusCode: http.StatusInternalServerError,
			}
		}
		doctorDetails.ProfilePhotoURL = profilePhotoURL
		doctorDetails.ProfilePhotoKey = photoKey
	}

	//upload certificates to cloudinary to get url and public id
	for _, certificate := range certificates {
		if certificate == nil {
			continue
		}
		fileURL, fileKey, err := s.imageUploader.Upload(ctx, certificate, constants.BucketDoctorProfiles, doctorDetails.ID)
		if err != nil {
			return "", &response.IAppError{
				Message:    "Doctor Registration Failed",
				Reason:     err.Error(),
				ErrorObj:   err,
				StatusCode: http.StatusInternalServerError,
			}
		}

		certificatesStruct := doctormodels.TSpecializationCertificates{
			Key: fileKey,
			URL: fileURL,
		}
		doctorDetails.SpecializationCertificates = append(doctorDetails.SpecializationCertificates, certificatesStruct)
	}

	//hash the password first
	hashedPassword, hashingErr := utils.HashPasswordArgon2id(doctorDetails.Password)
	if hashingErr != nil {
		return "", &response.IAppError{
			Message:    "Doctor Registration Failed",
			Reason:     hashingErr.Error(),
			ErrorObj:   hashingErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//set password to hashed one
	doctorDetails.Password = hashedPassword

	//here add some defaults like id createdAt role
	doctorDetails.CreatedAt = time.Now()
	doctorDetails.Role = constants.RoleDoctor

	//now add some boolean fields
	doctorDetails.AadhaarVerified = false
	doctorDetails.EmailVerified = false
	doctorDetails.ProfessionalDegreesVerified = false
	doctorDetails.MobileVerified = false
	doctorDetails.AccountOpeningAmountPaid = false
	doctorDetails.ClinicsAllowedToOnboard = []primitive.ObjectID{}

	//first send otp
	_, notifierErr := s.messanger.Send(ctx, appInterface.MessageRequest{
		To:           doctorDetails.Email,
		Type:         constants.MessageTypeOTP,
		TemplateName: "",
		LanguageCode: "en",
		Medium:       constants.MessageMediumEmail,
		BodyParams:   []appInterface.MessageBodyParams{},
	})
	if notifierErr != nil {
		return "", &response.IAppError{
			Message:    "Doctor Registration Failed",
			Reason:     notifierErr.Error(),
			ErrorObj:   notifierErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now here generate an otp and also create expiry time for it
	otp, otpError := s.OTPGenerator()
	if otpError != nil {
		return "", &response.IAppError{
			Message:    "Doctor Registration Failed",
			Reason:     otpError.Error(),
			ErrorObj:   otpError,
			StatusCode: http.StatusInternalServerError,
		}
	}

	otpCacheKey := s.keyGenerator()
	expiryTime := time.Now().Add(constants.OTPExpiry)

	//now prepare  payload to be saved in cache with randomKey generated be used as cache key
	authPayload := doctorDtos.RegistrationOTPDTO{
		DoctorModel: doctorDetails,
		OTP:         otp,
		ExpiresAt:   expiryTime,
	}

	//now here save this authPayload in cache with this otpCacheKey as key
	if cacheErr := s.cache.Set(ctx, otpCacheKey, authPayload, constants.OTPExpiry); err != nil {
		return "", &response.IAppError{
			Message:    "Failed to register doctor",
			Reason:     cacheErr.Error(),
			ErrorObj:   cacheErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//send this otpcache key back and store it in cookie so that otppayload can fetched again to verify the otp
	return otpCacheKey, nil
}

func (s *IService) VerifyDoctorRegistrationOtp(ctx context.Context, otp int, otpCacheKey string) (string, *response.IAppError) {

	//from this otpToken get the otpPayload from the cache
	otpPayloadAny, err := s.cache.GetAndDelete(ctx, otpCacheKey)
	if err != nil {
		return "", &response.IAppError{
			Message:    "OTP Expired request for new fresh otp",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusBadRequest,
		}
	}

	otpPayload, ok := otpPayloadAny.(doctorDtos.RegistrationOTPDTO)
	if !ok {
		return "", &response.IAppError{
			Message:    "Failed to verify doctor registration",
			Reason:     "otp payload invalid",
			ErrorObj:   nil,
			StatusCode: http.StatusBadRequest,
		}
	}

	//now here check for otp comparison and also for expiry first check expiry because we cant just trust cache ttl
	if time.Now().After(otpPayload.ExpiresAt) {
		return "", &response.IAppError{
			Message:    "OTP expired request a fresh otp again",
			Reason:     "otp has expired",
			StatusCode: http.StatusBadRequest,
			ErrorObj:   nil,
		}
	}

	//now compare otp
	if otp != otpPayload.OTP {
		return "", &response.IAppError{
			Message:    "invalid otp plz enter correct otp",
			Reason:     "otp is incorrect",
			ErrorObj:   nil,
			StatusCode: http.StatusBadRequest,
		}
	}

	//now at this point both otp is valid and is not expired also

	doctor := otpPayload.DoctorModel

	//now here again verify if this doctor is already registered because if doctor hits same api again it will be again registered
	doctorExists, existenceCheckErr := s.repo.DoctorExists(ctx, bson.M{"$or": []bson.M{
		{"email": doctor.Email},
		{"aadhaarNumber": doctor.AadhaarNumber},
		{"mobile": doctor.Mobile},
	}})

	if existenceCheckErr != nil {
		return "", &response.IAppError{
			Message:    "Failed to verify doctor",
			Reason:     existenceCheckErr.Error(),
			ErrorObj:   existenceCheckErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	if doctorExists {
		return "", &response.IAppError{
			Message:    "Doctor is already registered with this email or mobile or aadhaar",
			Reason:     "duplicate entry is not possible",
			ErrorObj:   nil,
			StatusCode: http.StatusConflict,
		}
	}

	//as email is verified now so update the bool value
	doctor.EmailVerified = true

	if err := s.repo.RegisterDoctor(ctx, *doctor); err != nil {
		return "", &response.IAppError{
			Message:    "Failed to verify doctor",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now prepare jwt payload
	jwtPayload, err := utils.GenerateJWT(&constants.JwtCustomClaims{
		UserID:     doctor.ID.Hex(),
		Email:      doctor.Email,
		Mobile:     strconv.FormatInt(doctor.Mobile, 10),
		Role:       doctor.Role,
		IsVerified: true,
	})
	if err != nil {
		return "", &response.IAppError{
			Message:    "Failed to verify doctor",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	return jwtPayload, nil
}

func (s *IService) DoctorExists(ctx context.Context, filter bson.M) (bool, error) {
	return s.repo.DoctorExists(ctx, filter)
}

func (s *IService) FetchDoctors(ctx context.Context, filters bson.M) ([]doctormodels.Doctor, *response.IAppError) {
	doctors, err := s.repo.FetchDoctors(ctx, filters)
	if err != nil {
		return nil, &response.IAppError{
			Message:    "Failed to fetch doctors",
			StatusCode: http.StatusInternalServerError,
			ErrorObj:   err,
			Reason:     err.Error(),
		}
	}

	return doctors, nil
}

func (s *IService) IsClinicAllowedToOnboardDoctor(ctx context.Context, clinicID primitive.ObjectID, doctorID primitive.ObjectID) (bool, error) {
	return s.repo.CheckClinicAllowedToOnboard(ctx, clinicID, doctorID)
}

func (s *IService) GetDoctorEmail(ctx context.Context, doctorID primitive.ObjectID) (string, error) {
	doctor, err := s.repo.FetchDoctor(ctx, bson.M{"_id": doctorID})
	if err != nil {
		return "", err
	}
	return doctor.Email, nil
}

func (s *IService) AllowClinicToOnboardDoctor(ctx context.Context, doctorID primitive.ObjectID, clinicID primitive.ObjectID) *response.IAppError {
	//first thing here we have to check whether this clinic exists or not for that clinic module interface to communicate with clinic module
	clinicExists, clinicCheckingErr := s.clinicModule.ClinicExists(ctx, bson.M{"_id": clinicID})
	if clinicCheckingErr != nil {
		return &response.IAppError{
			Message:    "Failed to allow clinic to onboard doctor",
			Reason:     clinicCheckingErr.Error(),
			ErrorObj:   clinicCheckingErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	if !clinicExists {
		return &response.IAppError{
			Message:    "No clinic exits with this clinic id",
			Reason:     "clinic not found",
			ErrorObj:   nil,
			StatusCode: http.StatusNotFound,
		}
	}

	if err := s.repo.AllowClinicToOnboard(ctx, clinicID, doctorID); err != nil {
		//now errors can be of three types it can be either no document found,no document modified due to some issues,or some other error
		if err == mongo.ErrNoDocuments {
			return &response.IAppError{
				Message:    "No record found with this doctor id",
				Reason:     err.Error(),
				ErrorObj:   err,
				StatusCode: http.StatusInternalServerError,
			}
		}

		//document was found but failed to update
		if err == customerrors.ErrNoDocumentModified {
			return &response.IAppError{
				Message:    "Failed to update doctor document",
				Reason:     err.Error(),
				ErrorObj:   err,
				StatusCode: http.StatusInternalServerError,
			}
		}

		//some other error
		return &response.IAppError{
			Message:    "Failed to update doctor document",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}

	}

	return nil
}

func (s *IService) InitiateLogin(ctx context.Context, loginPayload doctorDtos.LoginDTO) (string, *response.IAppError) {
	//here first check whether this email exists or not
	doctor, existenceCheckErr := s.repo.FetchDoctor(ctx, bson.M{"email": loginPayload.Email})
	if existenceCheckErr != nil {
		if errors.Is(existenceCheckErr, mongo.ErrNoDocuments) {
			return "", &response.IAppError{
				Message:    "This email doesnt exist",
				Reason:     existenceCheckErr.Error(),
				ErrorObj:   existenceCheckErr,
				StatusCode: http.StatusBadRequest,
			}
		}
		return "", &response.IAppError{
			Message:    "Login Failed",
			Reason:     existenceCheckErr.Error(),
			ErrorObj:   existenceCheckErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now check for whether the password matches or not
	passwordMatches, verificationErr := s.hashVerifier(loginPayload.Password, doctor.Password)
	if verificationErr != nil {
		return "", &response.IAppError{
			Message:    "Login Failed",
			Reason:     verificationErr.Error(),
			ErrorObj:   verificationErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	if !passwordMatches {
		return "", &response.IAppError{
			Message:    "Invalid email or password",
			Reason:     "credientials are not matching",
			ErrorObj:   nil,
			StatusCode: http.StatusBadRequest,
		}
	}

	//now here generate otp for sending to doctor
	otp, otpError := s.OTPGenerator()
	if otpError != nil {
		return "", &response.IAppError{
			Message:    "Login Failed",
			Reason:     otpError.Error(),
			ErrorObj:   otpError,
			StatusCode: http.StatusInternalServerError,
		}
	}

	otpExpiryTime := time.Now().Add(constants.OTPExpiry)
	otpPayload := doctorDtos.OTPPayload{
		UserID:    doctor.ID,
		OTP:       otp,
		ExpiresAt: otpExpiryTime,
	}

	///now generate a random strong key for redis key for this otp loginPayload
	redisRandomStrongKey := s.keyGenerator()

	//now save this otp payload in redis with this redis randomStrong key as key and as ttl use this otp expiry time
	if err := s.cache.Set(ctx, redisRandomStrongKey, otpPayload, constants.OTPExpiry); err != nil {
		return "", &response.IAppError{
			Message:    "Login Failed",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now at this point send the otp to doctor email
	_, otpSendingErr := s.messanger.Send(ctx, appInterface.MessageRequest{
		To:           loginPayload.Email,
		Type:         constants.MessageTypeOTP,
		TemplateName: "",
		LanguageCode: "en",
		Medium:       constants.MessageMediumEmail,
		BodyParams:   []appInterface.MessageBodyParams{},
	})

	if otpSendingErr != nil {
		return "", &response.IAppError{
			Message:    "Login failed",
			Reason:     otpSendingErr.Error(),
			ErrorObj:   otpSendingErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now send this randomkey of redis back so user will supply this and otp next time and we will use this key for redis lookup
	// we would have directly used otp or mobile as redis key and but mobile and otp can be brute forced to have cross account access but this randomkey is crypto generated so safe from brute force guesses
	return redisRandomStrongKey, nil
}

func (s *IService) VerifyLogin(ctx context.Context, otp int, otpToken string) (jwtToken string, err *response.IAppError) {
	//now using this otpToken do redis loopkup to fetch opt payload
	otpPayloadAny, otpPayloadFetchingErr := s.cache.GetAndDelete(ctx, otpToken)
	if otpPayloadFetchingErr != nil {
		if errors.Is(otpPayloadFetchingErr, customerrors.ErrKeyNotFound) {
			return "", &response.IAppError{
				Message:    "OTP has expired,request for new otp",
				Reason:     otpPayloadFetchingErr.Error(),
				ErrorObj:   otpPayloadFetchingErr,
				StatusCode: http.StatusInternalServerError,
			}
		}

		return "", &response.IAppError{
			Message:    "Failed to verify otp",
			Reason:     otpPayloadFetchingErr.Error(),
			ErrorObj:   otpPayloadFetchingErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now here convert this otpPayloadAny into otpayloadDTO type for accessing the data contents inside it
	otpPayload, ok := otpPayloadAny.(doctorDtos.OTPPayload)
	if !ok {
		return "", &response.IAppError{
			Message:    "Login Failed",
			Reason:     "otp payload is invalid",
			ErrorObj:   nil,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now here compare the otp if wrong return error otp is invalid and also check for expiry here also dont just trust the redis ttl maybe we missed it
	if time.Now().After(otpPayload.ExpiresAt) {
		return "", &response.IAppError{
			Message:    "OTP expired ,request for fresh otp",
			Reason:     "this otp has expired so request for fresh new otp",
			ErrorObj:   nil,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now here compare the otp we received with otp stored to check if it is valid or not
	if otpPayload.OTP != otp {
		return "", &response.IAppError{
			Message:    "OTP invalid submit correct otp",
			Reason:     "otp is invalid",
			ErrorObj:   nil,
			StatusCode: http.StatusBadRequest,
		}
	}

	//now using this doctormongodb id get the doctor details
	doctor, doctorFetchingErr := s.repo.FetchDoctor(ctx, bson.M{"_id": otpPayload.UserID})
	if doctorFetchingErr != nil {
		return "", &response.IAppError{
			Message:    "Failed to verify otp",
			Reason:     doctorFetchingErr.Error(),
			ErrorObj:   doctorFetchingErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now generate jwt for the doctor
	token, tokenErr := s.jwtGenerator(&constants.JwtCustomClaims{
		UserID:     doctor.ID.Hex(),
		Email:      doctor.Email,
		Role:       doctor.Role,
		Mobile:     strconv.FormatInt(doctor.Mobile, 10),
		IsVerified: true,
	})
	if tokenErr != nil {
		return "", &response.IAppError{
			Message:    "Failed to verify otp",
			Reason:     tokenErr.Error(),
			ErrorObj:   tokenErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	//now send this jwt token to doctor back
	return token, nil
}
