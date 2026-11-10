package dtos

type OTPPayload struct {
	Payload string `json:"payload"`
	Channel string `json:"channel"`
}
