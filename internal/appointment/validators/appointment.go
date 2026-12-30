package validators

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AlladinDev/AlShifa/internal/appointment/models" // Replace with your actual models package path
	"github.com/AlladinDev/AlShifa/internal/shared/constants"
	// Replace with your actual constants package path
)

// ValidateAppointmentModel validates a parsed models.Appointment struct.
// It rejects zero values, enforces length bounds safely, and collects all errors.
func ValidateAppointmentModel(appt models.Appointment) map[string]string {
	errs := make(map[string]string)

	// 1. Validate ObjectIDs (must not be zero / primitive.NilObjectID)
	if appt.DoctorID.IsZero() {
		errs["doctorID"] = "doctorID is required and cannot be zero"
	}
	if appt.ClinicID.IsZero() {
		errs["clinicID"] = "clinicID is required and cannot be zero"
	}

	// 2. Validate Names & Department (length-attack resistant via byte ceiling before rune count)
	validateStringLength("clinicName", appt.ClinicName, constants.MinNameLength, constants.MaxClinicNameLength, errs)
	validateStringLength("patientName", appt.PatientName, constants.MinNameLength, constants.MaxNameLength, errs)
	validateStringLength("doctorName", appt.DoctorName, constants.MinNameLength, constants.MaxNameLength, errs)
	validateStringLength("department", appt.Department, constants.MinSpecializationFieldLength, constants.MaxSpecializationFieldLength, errs)

	// 3. Validate Addresses
	validateStringLength("clinicAddress", appt.ClinicAddress, constants.MinAddressLength, constants.MaxAddressLength, errs)
	validateStringLength("patientAddress", appt.PatientAddress, constants.MinAddressLength, constants.MaxAddressLength, errs)

	// 4. Validate Numeric Fields
	if appt.ClinicMaxAppointments <= 0 {
		errs["clinicMaxAppointments"] = "clinicMaxAppointments must be greater than 0"
	}

	amount := appt.AppointmentFeesDetails.Amount
	if math.IsNaN(amount) || math.IsInf(amount, 0) || amount <= 0 {
		errs["appointmentFeesDetails.amount"] = "amount must be a positive non-zero number"
	}

	validateMobileDigits("mobile", appt.Mobile, constants.MobileNumberDigits, errs)

	// 5. Validate Timestamps (non-zero & logical ordering)
	if appt.StartTime.IsZero() {
		errs["startTime"] = "startTime is required and cannot be zero"
	}
	if appt.EndTime.IsZero() {
		errs["endTime"] = "endTime is required and cannot be zero"
	}
	if !appt.StartTime.IsZero() && !appt.EndTime.IsZero() && !appt.EndTime.After(appt.StartTime) {
		errs["endTime"] = "endTime must be after startTime"
	}

	if appt.AppointmentDate.IsZero() {
		errs["appointmentDate"] = "appointmentDate is required and cannot be zero"
	} else {
		todayUTC := time.Now().UTC().Truncate(24 * time.Hour)
		if appt.AppointmentDate.UTC().Before(todayUTC) {
			errs["appointmentDate"] = "appointmentDate cannot be in the past"
		}
	}

	if len(errs) > 0 {
		return errs
	}
	return nil
}

// validateStringLength prevents length attacks by checking raw byte length before counting UTF-8 runes.
func validateStringLength(field, val string, minLen, maxLen int, errs map[string]string) {
	// Fast byte ceiling before calling strings.TrimSpace or utf8.RuneCountInString
	// Max 4 bytes per UTF-8 rune + generous whitespace buffer
	if len(val) > (maxLen*4)+64 {
		errs[field] = fmt.Sprintf("%s exceeds maximum allowed length of %d characters", field, maxLen)
		return
	}

	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		errs[field] = fmt.Sprintf("%s cannot be empty", field)
		return
	}

	runeCount := utf8.RuneCountInString(trimmed)
	if runeCount < minLen || runeCount > maxLen {
		errs[field] = fmt.Sprintf("%s must be between %d and %d characters", field, minLen, maxLen)
	}
}

// validateMobileDigits enforces exact digit count and rejects negative/zero values.
func validateMobileDigits(field string, mobile uint64, expectedDigits int, errs map[string]string) {
	if mobile <= 0 {
		errs[field] = fmt.Sprintf("%s must be a valid %d-digit number", field, expectedDigits)
		return
	}
	minVal := uint64(math.Pow10(expectedDigits - 1)) // 1,000,000,000 for 10 digits
	maxVal := uint64(math.Pow10(expectedDigits)) - 1 // 9,999,999,999 for 10 digits
	if mobile < minVal || mobile > maxVal {
		errs[field] = fmt.Sprintf("%s must be exactly %d digits", field, expectedDigits)
	}
}
