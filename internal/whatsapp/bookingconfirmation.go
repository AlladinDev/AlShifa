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

type whatsAppTemplateComponent struct {
	Type       string                         `json:"type"`
	Parameters []interfaces.MessageBodyParams `json:"parameters"`
}

type whatsAppTemplateLanguage struct {
	Code string `json:"code"`
}

type whatsAppTemplatePayload struct {
	Name       string                      `json:"name"`
	Language   whatsAppTemplateLanguage    `json:"language"`
	Components []whatsAppTemplateComponent `json:"components,omitempty"`
}

type whatsappAppointmentBookingConfirmation struct {
	MessagingProduct string                  `json:"messaging_product"`
	To               string                  `json:"to"`
	Type             string                  `json:"type"`
	Template         whatsAppTemplatePayload `json:"template"`
}

// function SendBookingConfirmation is actually a separate function because different whatsapp templates have differen logic so instead of
// cluttering all template logic in one function make separare handler functions and a single send function which maps these functions based on template type
func (w *Whatsapp) sendBookingConfirmation(ctx context.Context, req interfaces.MessageRequest) (res *interfaces.SendResponse, err error) {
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
	payload := whatsappAppointmentBookingConfirmation{}
	payload.MessagingProduct = "whatsapp"
	payload.To = req.To
	payload.Type = "template"
	payload.Template = whatsAppTemplatePayload{
		Name: req.TemplateName,
		Language: whatsAppTemplateLanguage{
			Code: req.LanguageCode,
		},
		Components: []whatsAppTemplateComponent{
			{
				Type:       "body",
				Parameters: req.BodyParams,
			},
		},
	}
	// fmt.Printf("%+v", payload)

	jsonData, jsonErr := json.Marshal(payload)
	if jsonErr != nil {
		return nil, jsonErr
	}

	fmt.Println(string(jsonData))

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
