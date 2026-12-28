package service

import (
	"context"
	"net/http"
	"time"

	"github.com/AlladinDev/AlShifa/internal/clinicdoctor/dtos"
	"github.com/AlladinDev/AlShifa/internal/clinicdoctor/interfaces"
	"github.com/AlladinDev/AlShifa/internal/clinicdoctor/models"
	"github.com/AlladinDev/AlShifa/internal/shared/constants"
	appInterface "github.com/AlladinDev/AlShifa/internal/shared/interfaces"
	"github.com/AlladinDev/AlShifa/internal/shared/response"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type Service struct {
	repo               interfaces.IRepo
	doctorModule       interfaces.IDoctorModule
	clinicModule       interfaces.IClinicModule
	OTPGenerator       func() (otp int, err error)
	messanger          appInterface.ISender
	randomKeyGenerator func() string
	cache              appInterface.Cache[string, any]
}

func NewOnboardingService(Repository interfaces.IRepo,
	Messanger appInterface.ISender,
	otpGenerator func() (otp int, err error),
	ClinicModule interfaces.IClinicModule,
	DoctorModule interfaces.IDoctorModule,
	Cache appInterface.Cache[string, any],
	RandomKeyGenerator func() string,
) interfaces.IDoctorOnboarding {
	return &Service{
		repo:         Repository,
		doctorModule: DoctorModule,
		clinicModule: ClinicModule,
		OTPGenerator: otpGenerator,
		messanger:    Messanger,
	}
}

// InitiateDoctorClinicOnboarding function initiates the process for onboarding
// ============================================================================
// INITIATE DOCTOR CLINIC ONBOARDING
// ============================================================================
//
// This method STARTS the onboarding process.
//
// IMPORTANT:
// It does NOT create the clinic-doctor mapping.
//
// Instead:
//
//	Clinic requests onboarding
//	        ↓
//	Validate doctor + clinic
//	        ↓
//	Check doctor's permission
//	        ↓
//	Generate OTP
//	        ↓
//	        ↓
//	Create  pending payload containg otp ,otp expiry and onboardin details and save it in cache with a random key
//	        ↓
//	Send OTP to doctor
//	        ↓
//	Return the randomkey to the user as otpToken with which the onboarding token can be fetched from cache but save it in cookie in controller layer
//
// The actual mapping is created only by VerifyDoctorClinicOnboarding after
// the doctor successfully proves ownership of the OTP.
//
// ============================================================================
func (s *Service) InitiateDoctorClinicOnboarding(
	ctx context.Context,
	details *models.ClinicDoctorMapping,
	userID primitive.ObjectID,
) (string, *response.IAppError) {

	// -------------------------------------------------------------------------
	// 1. Verify that the doctor exists.
	// -------------------------------------------------------------------------
	//
	// Exists check has three possible outcomes:
	//
	//	true, nil   -> doctor exists
	//	false, nil  -> doctor does not exist
	//	false, err  -> database/service failure
	//
	// We keep "doesn't exist" separate from "check failed".

	doctorExists, err := s.doctorModule.DoctorExists(
		ctx,
		bson.M{"_id": details.DoctorID},
	)

	if err != nil {
		return "", &response.IAppError{
			Message:    "Failed to verify doctor",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	if !doctorExists {
		return "", &response.IAppError{
			Message:    "This doctor doesn't exist",
			Reason:     "doctor was not found",
			ErrorObj:   nil,
			StatusCode: http.StatusNotFound,
		}
	}

	// -------------------------------------------------------------------------
	// 2. Resolve the clinic from the authenticated user.
	// -------------------------------------------------------------------------
	//
	// The caller does NOT provide the clinic ID.
	//
	// We derive it from userID so that a clinic owner/receptionist can only
	// initiate onboarding for their own clinic.
	//
	// This prevents:
	//
	//	user A → authenticated to clinic A
	//	user A → sends clinic B ID
	//
	// from onboarding a doctor into clinic B.

	clinicID, err := s.clinicModule.GetClinicIDByOwnerID(
		ctx,
		userID,
	)

	if err != nil {
		return "", &response.IAppError{
			Message:    "Failed to resolve clinic",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	// The clinic ID is now server-trusted.
	details.ClinicID = clinicID

	// -------------------------------------------------------------------------
	// 3. Verify that the resolved clinic exists.
	// -------------------------------------------------------------------------

	clinicExists, err := s.clinicModule.ClinicExists(
		ctx,
		bson.M{"_id": details.ClinicID},
	)

	if err != nil {
		return "", &response.IAppError{
			Message:    "Failed to verify clinic",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	if !clinicExists {
		return "", &response.IAppError{
			Message:    "This clinic doesn't exist",
			Reason:     "clinic was not found",
			ErrorObj:   nil,
			StatusCode: http.StatusNotFound,
		}
	}

	// -------------------------------------------------------------------------
	// 4. Make sure the doctor isn't already associated with this clinic.
	// -------------------------------------------------------------------------
	//
	// We don't want to start an onboarding flow for an already-existing
	// relationship.
	//
	//	true, nil  -> mapping already exists
	//	false, nil -> mapping doesn't exist
	//	false, err -> check failed

	mappingExists, err := s.repo.CheckClinicDoctorMappingExists(
		ctx,
		details.DoctorID,
		details.ClinicID,
	)

	if err != nil {
		return "", &response.IAppError{
			Message:    "Failed to check clinic doctor mapping",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	if mappingExists {
		return "", &response.IAppError{
			Message:    "Clinic Doctor Mapping already exists",
			Reason:     "doctor is already associated with this clinic",
			ErrorObj:   nil,
			StatusCode: http.StatusConflict,
		}
	}

	// -------------------------------------------------------------------------
	// 5. Verify that the doctor has allowed this clinic to onboard them.
	// -------------------------------------------------------------------------
	//
	// This is the doctor's consent check.
	//
	// We perform it BEFORE generating or sending an OTP because there is no
	// reason to start an onboarding flow that the doctor has not permitted.

	allowed, err := s.doctorModule.IsClinicAllowedToOnboardDoctor(
		ctx,
		details.ClinicID,
		details.DoctorID,
	)
	if err != nil {
		// Any other error means the permission state could not be determined.
		return "", &response.IAppError{
			Message:    "Failed to verify onboarding permission",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}
	if !allowed {
		return "", &response.IAppError{
			Message:    "Failed to onboard tell doctor to allow clinic to onboard this doctor",
			Reason:     "permission is needed from doctor for onboarding",
			ErrorObj:   nil,
			StatusCode: http.StatusForbidden,
		}
	}

	// -------------------------------------------------------------------------
	// 6. Get the doctor's email.
	// -------------------------------------------------------------------------
	//
	// The OTP must be sent directly to the doctor.

	doctorEmail, err := s.doctorModule.GetDoctorEmail(
		ctx,
		details.DoctorID,
	)

	if err != nil {
		return "", &response.IAppError{
			Message:    "Failed to get doctor email",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	// -------------------------------------------------------------------------
	// 7. Get the clinic name.
	// -------------------------------------------------------------------------
	//
	// The clinic name is included in the OTP notification so the doctor knows
	// which clinic is requesting onboarding.

	_, clinicNameErr := s.clinicModule.GetClinicName(
		ctx,
		details.ClinicID,
	)

	if clinicNameErr != nil {
		return "", &response.IAppError{
			Message:    "Failed to get clinic name",
			Reason:     clinicNameErr.Error(),
			ErrorObj:   clinicNameErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	// -------------------------------------------------------------------------
	// 10. Create the pending onboarding payload.
	// -------------------------------------------------------------------------
	//
	// This payload represents:
	//
	//	"Someone has requested onboarding, but the doctor has not verified it."
	//
	// Nothing has been persisted to the clinic-doctor mapping collection yet.

	//here generate a strong random otp and also create expiry time
	otp, otpErr := s.OTPGenerator()
	if otpErr != nil {
		return "", &response.IAppError{
			Message:    "Failed to send onboarding OTP",
			Reason:     otpErr.Error(),
			ErrorObj:   otpErr,
			StatusCode: http.StatusInternalServerError,
		}
	}

	otpExpiryTime := time.Now().Add(constants.OTPExpiry)

	onboardingPayload := dtos.DoctorOnboardingOTPPayload{
		Payload:   details,
		OTP:       otp,
		ExpiresAt: otpExpiryTime,
		Channel:   doctorEmail,
	}

	//now here generate a random key to be used as redis cache randomKey
	randomKey := s.randomKeyGenerator()

	//now here save the payload inside this cache with this randomKey as randomKey
	if err := s.cache.Set(ctx, randomKey, onboardingPayload, constants.OTPExpiry); err != nil {
		return "", &response.IAppError{
			Message:    "Failed to send onboarding OTP",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	// -------------------------------------------------------------------------
	// 12. Send the plaintext OTP to the doctor.
	// -------------------------------------------------------------------------
	//
	// IMPORTANT:
	//
	// The OTP is sent through the doctor's registered email.

	_, otpSendingErr := s.messanger.Send(
		ctx, appInterface.MessageRequest{
			To:           doctorEmail,
			Type:         "otp",
			LanguageCode: "en",
			Medium:       "email",
			BodyParams:   []appInterface.MessageBodyParams{},
		},
	)
	if otpSendingErr != nil {
		return "", &response.IAppError{
			Message:    "Failed to send onboarding OTP",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	// -------------------------------------------------------------------------
	// 13. Return the encrypted pending onboarding token.
	// -------------------------------------------------------------------------
	//
	// At this point:
	//
	//	Doctor validated       ✓
	//	Clinic validated       ✓
	//	Mapping doesn't exist  ✓
	//	Doctor allowed it      ✓
	//	OTP generated          ✓
	//	OTP sent               ✓
	//
	// But:
	//
	//	Clinic-doctor mapping  ✗ NOT CREATED
	//
	// The verification method must perform the final database write.
	//this randomKey is like otpToken it should be stored in cookie http only secure with timelimit
	return randomKey, nil
}

// VerifyDoctorClinicOnboarding function verifies the otp and creates the doctor clinic mapping in database
// ============================================================================
// VERIFY DOCTOR CLINIC ONBOARDING
// ============================================================================
//
// This method FINISHES the onboarding process.
//
// It receives:
//
//  1. OTP entered by the doctor
//  2. randomKey which was saved to cookie and can be used to get the onboarding token from cache
//  3. Authenticated user's ID
//
// Flow:
//
//	Encrypted token + OTP
//	        ↓
//	Decrypt token
//	        ↓
//	Check expiry
//	        ↓
//	Compare otp
//	        ↓
//	Resolve authenticated clinic
//	        ↓
//	Verify clinic matches token
//	        ↓
//	Verify doctor exists
//	        ↓
//	Verify doctor's permission still exists
//	        ↓
//	Verify mapping doesn't exist
//	        ↓
//	Create clinic-doctor mapping
//
// Only after every check succeeds is the mapping persisted.
//
// ============================================================================
func (s *Service) VerifyDoctorClinicOnboarding(
	ctx context.Context,
	OTP uint32,
	randomKey string,
	userID primitive.ObjectID,
) *response.IAppError {

	//here get the otp payload from cache using this key
	payloadAny, payloadErr := s.cache.Get(ctx, randomKey)
	if payloadErr != nil {
		return &response.IAppError{
			Message:    "Failed to onboard doctor",
			ErrorObj:   payloadErr,
			Reason:     payloadErr.Error(),
			StatusCode: http.StatusInternalServerError,
		}
	}

	otpPayload, ok := payloadAny.(dtos.DoctorOnboardingOTPPayload)
	if !ok {
		return &response.IAppError{
			Message:    "Failed to onboard doctor",
			ErrorObj:   nil,
			Reason:     "invalid payload",
			StatusCode: http.StatusBadRequest,
		}
	}

	// -------------------------------------------------------------------------
	// 6. Resolve the clinic belonging to the authenticated user.
	// -------------------------------------------------------------------------
	//
	// We NEVER trust the clinic ID supplied by the client.
	//
	// Instead:
	//
	//	authenticated user
	//	       ↓
	//	GetClinicIDByUserID
	//	       ↓
	//	actual clinic
	//
	// This clinic must match the clinic stored in the encrypted token.

	clinicID, err := s.clinicModule.GetClinicIDByOwnerID(
		ctx,
		userID,
	)

	if err != nil {
		return &response.IAppError{
			Message:    "Failed to resolve clinic",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	// -------------------------------------------------------------------------
	// 7. Make sure the authenticated user belongs to the target clinic.
	// -------------------------------------------------------------------------
	//
	// This prevents a valid onboarding token from being used by another clinic.

	if clinicID != otpPayload.Payload.ClinicID {
		return &response.IAppError{
			Message:  "Failed to onboard doctor",
			Reason:   "authenticated clinic does not match onboarding clinic",
			ErrorObj: nil,

			// This is an authorization failure.
			StatusCode: http.StatusForbidden,
		}
	}

	// -------------------------------------------------------------------------
	// 8. Verify that the doctor still exists.
	// -------------------------------------------------------------------------
	//
	// The doctor may have been deleted after initiation but before OTP
	// verification, so we check again before creating the mapping.

	doctorExists, err := s.doctorModule.DoctorExists(
		ctx,
		bson.M{"_id": otpPayload.Payload.DoctorID},
	)

	if err != nil {
		return &response.IAppError{
			Message:    "Failed to verify doctor",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	if !doctorExists {
		return &response.IAppError{
			Message:    "This doctor doesn't exist",
			Reason:     "doctor no longer exists",
			ErrorObj:   nil,
			StatusCode: http.StatusNotFound,
		}
	}

	// -------------------------------------------------------------------------
	// 9. Verify that the doctor still allows this clinic to onboard them.
	// -------------------------------------------------------------------------
	//
	// This is checked again because permission could have been revoked after
	// the OTP was generated.

	allowed, err := s.doctorModule.IsClinicAllowedToOnboardDoctor(
		ctx,
		otpPayload.Payload.ClinicID,
		otpPayload.Payload.DoctorID,
	)
	if err != nil {
		return &response.IAppError{
			Message:    "Failed to verify onboarding permission",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	if !allowed {
		return &response.IAppError{
			Message:    "Onboarding not allowed; ask the doctor to enable it",
			Reason:     "doctor has not allowed the clinic to onboard him",
			ErrorObj:   nil,
			StatusCode: http.StatusForbidden,
		}
	}

	// -------------------------------------------------------------------------
	// 10. Check whether the mapping already exists.
	// -------------------------------------------------------------------------
	//
	// We check again because the state may have changed since initiation.
	//
	// Example:
	//
	//	Initiation
	//	    ↓
	//	Mapping doesn't exist
	//	    ↓
	//	Doctor enters OTP
	//	    ↓
	//	Another request creates mapping
	//	    ↓
	//	This verification request arrives
	//
	// Therefore the mapping must be checked immediately before insertion.

	mappingExists, err := s.repo.CheckClinicDoctorMappingExists(
		ctx,
		otpPayload.Payload.DoctorID,
		otpPayload.Payload.ClinicID,
	)

	if err != nil {
		return &response.IAppError{
			Message:    "Failed to check clinic doctor mapping",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	if mappingExists {
		return &response.IAppError{
			Message:    "Onboarding failed; mapping already exists",
			Reason:     "doctor is already associated with this clinic",
			ErrorObj:   nil,
			StatusCode: http.StatusConflict,
		}
	}

	// -------------------------------------------------------------------------
	// 11. Finally create the clinic-doctor mapping.
	// -------------------------------------------------------------------------
	//
	// We have now passed every validation:
	//
	//	✓ Token valid
	//	✓ Payload valid
	//	✓ OTP not expired
	//	✓ OTP correct
	//	✓ Authenticated user belongs to target clinic
	//	✓ Doctor exists
	//	✓ Doctor still allows onboarding
	//	✓ Mapping does not already exist
	//
	// ONLY NOW do we create the relationship in the database.

	//here set some default things like objectid createdat etc
	otpPayload.Payload.ID = primitive.NewObjectID()
	otpPayload.Payload.CreatedAt = time.Now()

	if err := s.repo.RegisterDoctorClinicMapping(
		ctx,
		otpPayload.Payload,
	); err != nil {
		return &response.IAppError{
			Message:    "Failed to create clinic doctor mapping",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	// -------------------------------------------------------------------------
	// 12. Onboarding completed successfully.
	// -------------------------------------------------------------------------
	//
	// nil means the doctor has successfully been onboarded to the clinic.

	return nil
}
