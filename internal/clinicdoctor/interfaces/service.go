package interfaces

import (
	"context"

	"github.com/AlladinDev/AlShifa/internal/clinicdoctor/dtos"
	"github.com/AlladinDev/AlShifa/internal/shared/response"
	"go.mongodb.org/mongo-driver/bson"
)

type IService interface {
	IsAppointmentPossible(ctx context.Context, filter bson.M) (bool, *response.IAppError)
	FetchDoctorWithClinics(ctx context.Context, filter bson.M) ([]dtos.DoctorWithClinic, *response.IAppError)
	FetchClinicWithDoctors(ctx context.Context, filter bson.M) ([]dtos.ClinicDoctorDTO, *response.IAppError)
}
