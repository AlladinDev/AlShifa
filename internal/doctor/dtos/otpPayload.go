// package doctordtos provides dtos for doctor module
package doctordtos

type TOTPPayload struct {
	Channel string `json:"channel"`
	Payload string `json:"payload" bson:"payload"`
}
