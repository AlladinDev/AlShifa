package emailnotifier

import (
	"context"
	"os"

	"github.com/AlladinDev/AlShifa/internal/shared/constants"
	"github.com/AlladinDev/AlShifa/internal/shared/interfaces"
)

type EmailNotifier struct {
}

func NewEmailNotifier() interfaces.IOTPSender {
	//return &EmailNotifier{}
	return nil
}

func (client *EmailNotifier) SendNotification(ctx context.Context, channel string, msg string) error {
	url := os.Getenv(constants.EmailSendingURL)
	if url == "" {
		panic("email sending url absent in env")
	}

	apiKey := os.Getenv(constants.EmailSendingAPIKey)
	if apiKey == "" {
		panic("email sending api key is not present in env")
	}

	//request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	return nil
}
