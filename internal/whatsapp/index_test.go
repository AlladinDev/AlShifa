package whatsapp

import (
	"context"
	"net/http"
	"testing"

	"github.com/AlladinDev/AlShifa/internal/shared/constants"
	"github.com/AlladinDev/AlShifa/internal/shared/interfaces"
	"github.com/AlladinDev/AlShifa/internal/shared/utils"
)

func TestWhatsappAppointmentBookingConfirmation(t *testing.T) {
	//here load env file first for testing because whatsappMessanger needs env file
	utils.LoadEnvs("../../.env")
	whatsappMessanger := NewWhatsappMessanger()

	response, err := whatsappMessanger.Send(context.Background(), interfaces.MessageRequest{
		To:           "9797798243",
		TemplateName: constants.TemplateNameWhatsappAppointmentConfirmation,
		Type:         constants.MessageTypeAppointmentConfirmation,
		LanguageCode: "en",
		Medium:       constants.MessageMediumWhatsapp,
		BodyParams: []interfaces.MessageBodyParams{
			{
				Type:          "text",
				ParameterName: "patient_name",
				Text:          "Zaid",
			},
			{
				Type:          "text",
				ParameterName: "doctor_name",
				Text:          "Dr irfan",
			},
			{
				Type:          "text",
				ParameterName: "clinic_name",
				Text:          "Shifa Medical Center",
			},
			{
				Type:          "text",
				ParameterName: "date",
				Text:          "15 Dec 2026",
			},
			{
				Type:          "text",
				ParameterName: "start_time",
				Text:          "10:00 AM",
			},
			{
				Type:          "text",
				ParameterName: "end_time",
				Text:          "05:00 PM",
			},
		},
	})

	if err != nil {
		t.Fatalf("expected no error but got %v", err)
	}

	if response.StatusCode != http.StatusOK {
		t.Fatalf("expected http statuscode for message sent to be 200 but got %d", response.StatusCode)
	}

}

func TestWhatsappOTPFunction(t *testing.T) {
	whatsappMessanger := NewWhatsappMessanger()
	response, err := whatsappMessanger.Send(context.Background(), interfaces.MessageRequest{
		To:           "9797798243",
		Type:         constants.MessageTypeOTP,
		TemplateName: constants.TemplateNameWhatsappOTPAuth,
		LanguageCode: "en",
		Medium:       constants.MessageMediumWhatsapp,
		BodyParams: []interfaces.MessageBodyParams{
			{
				Type: "text",
				Text: "12345698655",
			},
		},
	})

	if err != nil {
		t.Errorf("expected no error but got %v", err)
	}

	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusCreated {
		t.Fatalf("expected status to be ok or created but got %d", response.StatusCode)
	}

}
