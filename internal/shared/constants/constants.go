// Package constants provides constants
package constants

import (
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type contextKey string

// JwtCustomClaims struct with userID, role, and expiration
type JwtCustomClaims struct {
	UserID     string `json:"userID"`
	Role       string `json:"role"`
	Email      string `json:"email"`
	Mobile     string `json:"mobile"`
	IsVerified bool   `json:"isVerified"`
	jwt.RegisteredClaims
}

const (
	KeyUserID                contextKey = "UserID"
	KeyUserRole              contextKey = "Role"
	KeyEmail                 contextKey = "Email"
	KeyMobile                contextKey = "Mobile"
	StatusAppointmentPending            = "pending"

	TemplateNameEmailOTPAUTH                    = "Template_EmailOTPAUTH"
	TemplateNameWhatsappOTPAuth                 = "otp_template"
	TemplateNameWhatsappAppointmentConfirmation = "appointment_confirmation"
	NameOTPToken                                = "OTP_TOKEN"
	KeyCredientialsID                           = "CREDIENTIALS_ID"
	NameAuthToken                               = "AUTH_TOKEN"
	NameAppStore                                = "AppStore"
	NameTextBeeURL                              = "TEXTBEE_URL"
	NameTextBeeApiKey                           = "TEXTBEE_APIKEY"
	NameDISystem                                = "DISystem"
	NameUserModule                              = "UserModule"
	NamePlanModule                              = "PlanModule"
	NamePaymentsModule                          = "PaymentModule"
	NameClinicModule                            = "ClinicModule"
	NameAppointmentModule                       = "AppointmentModule"
	NameDoctorModule                            = "DoctorModule"
	NameDoctorClinicMappingModule               = "DoctorClinicMappingModule"
	NameOwnerModule                             = "OwnerModule"
	NameAdminModule                             = "AdminModule"
	FrontendDomainName                          = "AlShifa.com"
	ProductName                                 = "Alshifa Healthcare"

	AppointmentBookingFeesPending      = "APPOINTMENT_BOOKING_FEES-PENDING"
	AppointmentBookingFeesPaid         = "Appointment_Booking_Fees_Paid"
	AppointmentBookingOrderCreated     = "AppointmentBookingOrderCreated"
	NameAppointmentBookingPaymentToken = "AppointmentBookingToken"
	AppointmentInitiated               = "AppointmentInitiated"
	IndianCurrencyCode                 = "INR"
	MinimothURLForSendingOTP           = "MinimothURLForSendingOTP"
	MinimothURLForVerifyingOTP         = "MiniMothURLForVerification"
	MinimothApiKey                     = "MinimothApiKey"
	WhatsappMessagingURL               = "WHATSAPP_MESSAGING_URL"
	WhatsappMessagingApiKey            = "META_WHATSAPP_APIKEY"
	LavinMqURL                         = "LavinMqURL"
	AppointmentPending                 = "Appointment_Pending"
	AppointmentCompleted               = "Appointment_Completed"
	AppointmentCancelled               = "Appointment_Cancelled"
	AppointmentRejected                = "Appointment_Rejected"
	AppointmentConfirmed               = "Appointment_Confirmed"

	//message broker related constants
	NameEventManager          = "Event_Manager"
	QueueAppointmentInitiated = "appointment_initiated"
	QueueAppointmentSucceded  = "appointment_succeded"
	QueueAppointmentFailed    = "appointment_failed"
	QueueAppointmentCancelled = "appointment_cancelled"
	ExchangeAppointmentEvents = "appointment_events"
	RKAppointmentInitiated    = "appointment.initiated"
	RKAppointmentSucceded     = "appointment.succeded"
	RKAppointmentFailed       = "appointment.failed"
	RKAppointmentCancelled    = "appointment.cancelled"
	RKAppointmentWildCard     = "appointment.*"
	QueueAllAppointments      = "all_appointments"

	//Messanger message typings
	MessageTypeOTP                     = "otp"
	MessageTypeAppointmentConfirmation = "appointmentConfirmation"
	MessageMediumEmail                 = "email"
	MessageMediumWhatsapp              = "whatsapp"

	//appointmentfeespending or appointmentfeespaid represents clinic or doctor fees like rs 500 paid when patient visits clinic and pays them it goes to clinic
	AppointmentFeesPending = "APPOINTMENT_FEES-PENDING"
	AppointmentFeesPaid    = "Appointment_Fees_Paid"

	//it means appointment was booked or confirmed but patient didnt came so appointment became stale
	NoShowAppointment = "NoShowAppointment"

	EmailSendingURL    = "BREVO_EMAIL_SENDING_URL"
	EmailSendingAPIKey = "BREVO_EMAIL_API_KEY"
	EncryptionKey      = "ENCRYPTION_KEY"

	NameUserService        = "UserService"
	NameClinicService      = "ClinicService"
	NameDoctorService      = "DoctorService"
	NameAppointmentService = "AppointmentService"
	NamePlanService        = "PlanService"

	//clinic plans
	ClinicPlanBasic   = "basic"
	ClinicSilverPlan  = "silver"
	ClinicPlanPremium = "premium"
	ClinicPlanGold    = "gold"

	//appointment plan
	PlanAppointment = "AppointmentPlan"

	FreeWalletBalance = 100

	RequestTimeout = 5 * time.Second
	APIVERSION     = "/v1"
	JwtExpiryTime  = time.Hour * 24 * 7

	//otp expiry time
	OTPExpiry                           = 5 * time.Minute
	DoctorAddToclinicOTPKey             = "DoctorAddToclinicOTPKey"
	CacheTTL                            = OTPExpiry
	AppointmentBookingPaymentExpiryTime = 5 * time.Minute

	//Roles
	RoleUser               = "User"
	RoleAdmin              = "Admin"
	RoleDoctor             = "Doctor"
	RoleclinicOwner        = "ClinicOwner"
	RoleClinicReceptionist = "ClinicReceptionist"

	//errors

	//Plans
	PlanPaid = "Paid"
	PlanFree = "Free"

	//jwtprefix
	JwtPrefix = "BEARER "

	//some length constants for validation
	MaxNameLength                = 20
	MaxClinicNameLength          = 80
	MaxAddressLength             = 80
	AadhaarNumberDigits          = 12
	MobileNumberDigits           = 10
	MinAddressLength             = 5
	MaxQualificationsLength      = 100
	MinQualificationsLength      = 2
	MaxAge                       = 150
	MinAge                       = 15
	MaxPasswordLength            = 30
	MinPasswordLength            = 8
	MaxEmailLength               = 40
	MinNameLength                = 3
	MinSpecializationFieldLength = 2
	MaxSpecializationFieldLength = 40

	//constants for bucket names in upstash blob
	BucketDoctorProfiles = "BUCKET_DOCTOR_PROFILE"
	BucketAdminProfiles  = "BUCKET_ADMIN_PROFILE"
)

var RolesAllowed = []string{RoleclinicOwner, RoleDoctor, RoleUser, RoleAdmin}
