package dtos

import "go.mongodb.org/mongo-driver/bson/primitive"

//this struct is for message broker so that broker can be send payload related to appointment like which user appoitmentid slot id expiryTime etc
type AppointmentPayload struct {
	UserID        primitive.ObjectID
	AppointmentID primitive.ObjectID
	DoctorID      primitive.ObjectID
	ClinicID      primitive.ObjectID
}
