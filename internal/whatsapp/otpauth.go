package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"

	"github.com/AlladinDev/AlShifa/internal/shared/constants"
	"github.com/AlladinDev/AlShifa/internal/shared/customerrors"
	"github.com/AlladinDev/AlShifa/internal/shared/interfaces"
)

type optTemplateParams struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type otpTemplateComponent struct {
	SubType    string              `json:"sub_type,omitempty"`
	Index      string              `json:"index,omitempty"`
	Type       string              `json:"type"`
	Parameters []optTemplateParams `json:"parameters"`
}

type otpWhatsAppTemplateLanguage struct {
	Code string `json:"code"`
}

type otpWhatsAppTemplatePayload struct {
	Name       string                      `json:"name"`
	Language   otpWhatsAppTemplateLanguage `json:"language"`
	Components []otpTemplateComponent      `json:"components,omitempty"`
}

type whatsappOTP struct {
	MessagingProduct string                     `json:"messaging_product"`
	To               string                     `json:"to"`
	Type             string                     `json:"type"`
	Template         otpWhatsAppTemplatePayload `json:"template"`
}

// function SendOTP function to handle otp template and sending it to user
func (w *Whatsapp) sendOTP(ctx context.Context, req interfaces.MessageRequest) (res *interfaces.SendResponse, err error) {
	whatsappUrl := os.Getenv(constants.WhatsappMessagingURL)
	if whatsappUrl == "" {
		return nil, customerrors.ErrNoENVFound
	}

	//now  get the api key from env file
	authKey := os.Getenv(constants.WhatsappMessagingApiKey)
	if authKey == "" {
		return nil, customerrors.ErrNoENVFound
	}

	//now we have to build the payload using  whatsappAppointmentBookingConfirmation struct and then marshall it and send it to request
	payload := whatsappOTP{}
	payload.MessagingProduct = "whatsapp"
	payload.To = req.To
	payload.Type = "template"
	payload.Template = otpWhatsAppTemplatePayload{
		Name: req.TemplateName,
		Language: otpWhatsAppTemplateLanguage{
			Code: req.LanguageCode,
		},
		Components: []otpTemplateComponent{
			{
				Type: "body",
				Parameters: []optTemplateParams{
					{
						Type: "text",
						Text: req.BodyParams[0].Text,
					},
				},
			},
			{
				Type:    "button",
				SubType: "url",
				Index:   "0",
				Parameters: []optTemplateParams{
					{
						Type: "text",
						Text: req.BodyParams[0].Text,
					},
				},
			},
		},
	}

	jsonData, jsonErr := json.Marshal(payload)
	if jsonErr != nil {
		return nil, jsonErr
	}

	request, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, whatsappUrl, bytes.NewReader(jsonData))
	if reqErr != nil {
		return nil, reqErr
	}

	request.Header.Set("Authorization", authKey)
	request.Header.Set("Content-Type", "application/json")

	response, respErr := http.DefaultClient.Do(request)

	if respErr != nil {
		return nil, respErr
	}

	defer func() {
		if err := response.Body.Close(); err != nil {
			fmt.Println(err)
		}
	}()

	//if response.StatusCode is neither 200 or 201 it means error from whatsapp so parse the body it will contain the error object and return it as error
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusCreated {
		errorObj := interfaces.MessangerErrorResponse{}
		if err := json.NewDecoder(response.Body).Decode(&errorObj); err != nil {
			return nil, err
		}
		return nil, errors.New(errorObj.Error.Message)
	}

	//now try to parse the response into whatsappresponse type
	whatsappResponse := WhatsappResponse{}

	if err := json.NewDecoder(response.Body).Decode(&whatsappResponse); err != nil {
		return nil, err
	}

	//here we need to get the first element of the whatsappResponse  so check  its length and also its individual fields if the whatsappResponse length is 0 return error
	if whatsappResponse.Messages == nil {
		return nil, errors.New("response payload sent is nill")
	}

	//now check if message payload is empty
	if len(whatsappResponse.Messages) == 0 {
		return nil, errors.New("response payload send is empty")
	}

	//now safely check if both fields are present or not
	if whatsappResponse.Messages[0].ID == "" || whatsappResponse.Messages[0].MessageStatus == "" {
		return nil, errors.New("incomplete response payload")
	}

	return &interfaces.SendResponse{
		ProviderMessageID: whatsappResponse.Messages[0].ID,
		Status:            whatsappResponse.Messages[0].MessageStatus,
		StatusCode:        response.StatusCode,
	}, nil
}
