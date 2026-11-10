package minimoth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/AlladinDev/AlShifa/internal/shared/constants"
	"github.com/AlladinDev/AlShifa/internal/shared/interfaces"
)

type ErrorResponse struct {
	Msg  string `json:"error"`
	Code string `json:"code"`
}

func (e ErrorResponse) Error() string {
	return e.Msg
}

type IHashingFn = func(data string) (hash string, err error)
type IVerifyHashFn = func(data string, hashedData string) (matches bool, err error)
type OTPMessanger struct {
	apiClient *http.Client
}

func NewOTPMessanger() interfaces.IOTPSender {
	return &OTPMessanger{
		apiClient: &http.Client{},
	}
}
func (m *OTPMessanger) SendOTP(ctx context.Context, channelToSend string, expiryTime time.Time) (bool, error) {
	url := os.Getenv(constants.MinimothURLForSendingOTP)
	secretKey := os.Getenv(constants.MinimothApiKey)

	if url == "" || secretKey == "" {
		panic("minimoth secret or  url missing from env")
	}

	body := struct {
		Phone string `json:"phone"`
	}{
		Phone: channelToSend,
	}

	jsonData, err := json.Marshal(body)
	fmt.Println(string(jsonData))
	if err != nil {
		return false, err
	}

	// 1. Construct the request object
	request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(jsonData))
	if err != nil {
		return false, err
	}

	// 2. Set headers (Note: fixed 'req' to 'request')
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Api-key", secretKey)

	// 3. EXECUTE THE REQUEST (Crucial step!)
	resp, err := m.apiClient.Do(request)
	if err != nil {
		return false, err
	}

	// 4. Always close the response body to reuse the TCP connection
	defer resp.Body.Close()

	// Optional: Check if the API returned an error status code
	if resp.Status != "200 OK" {
		return false, fmt.Errorf("api returned bad status: %s", resp.Status)
	}

	return true, nil
}

func (m *OTPMessanger) VerifyOTP(ctx context.Context, channelToSend string, plainOTP uint32) (matches bool, err error) {
	url := os.Getenv(constants.MinimothURLForVerifyingOTP)
	apiKey := os.Getenv(constants.MinimothApiKey)

	if url == "" || apiKey == "" {
		panic("apikey or url for minimoth is missing from env")
	}

	body := struct {
		Phone string `json:"phone"`
		Code  string `json:"code"`
	}{
		Phone: fmt.Sprintf("%s%s", "+91", channelToSend),
		Code:  strconv.FormatUint(uint64(plainOTP), 10),
	}
	fmt.Print(body.Code, body.Phone)

	jsonData, jsonErr := json.Marshal(body)
	if jsonErr != nil {
		return false, jsonErr
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(jsonData))
	if err != nil {
		return false, err
	}
	request.Header.Set("content-Type", "Application/json")
	request.Header.Set("X-Api-Key", apiKey)

	resp, respErr := m.apiClient.Do(request)
	if respErr != nil {
		return false, respErr
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		bodyBytes, _ := io.ReadAll(resp.Body)

		errResp := ErrorResponse{}
		if err := json.Unmarshal(bodyBytes, &errResp); err != nil {
			return false, errors.New("resp has some unknown status code failed to get the underlying msg")
		}

		return false, errResp
	}
	return true, nil
}
func SetUpMinimothOTPModule() (interfaces.IOTPSender, error) {
	// Create one shared client to be reused across all notification requests
	client := &http.Client{}

	return &OTPMessanger{
		apiClient: client,
	}, nil
}
