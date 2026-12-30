package interfaces

import (
	"context"

	"github.com/AlladinDev/AlShifa/internal/shared/response"
	"go.mongodb.org/mongo-driver/bson"
)

type IClinicDoctor interface {
	//function IsAppointmentPossible is a generic function pass it the the data inside bson.M to know whether with these details appointent is possible or not
	// like you can check whether the appointmentDate is possible whether the doctor clinic mapping ids exist whether clinic appointment fees is valid whether appointment start time end time is valid
	// so anything in clinicdoctor mapping collection can be checked using this single function
	// //this function will return appropriate statusCode like 400 for bad request like wrong appointmentDate like this and 500 for db errors
	// so directly this statusCode and error can be used in sending response
	// and error will be different like db error ,appointment date not possible,clinicAppointment fees wrong or wrong inputs so error is self sufficient to know what went wrong
	IsAppointmentPossible(ctx context.Context, filters bson.M) (bool, *response.IAppError)
}
