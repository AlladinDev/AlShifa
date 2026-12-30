package service

import (
	"context"
	"errors"
	"net/http"

	"github.com/AlladinDev/AlShifa/internal/clinicdoctor/dtos"
	"github.com/AlladinDev/AlShifa/internal/clinicdoctor/interfaces"
	"github.com/AlladinDev/AlShifa/internal/clinicdoctor/models"
	"github.com/AlladinDev/AlShifa/internal/clinicdoctor/validators"
	"github.com/AlladinDev/AlShifa/internal/shared/response"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

type TService struct {
	repo interfaces.IRepo
}

func NewService(Repo interfaces.IRepo) interfaces.IService {
	return &TService{
		repo: Repo,
	}
}

func (s TService) IsAppointmentPossible(ctx context.Context, filter bson.M) (bool, *response.IAppError) {
	//here do validation of filter it should contain fields which are present in clinicDoctor mapping document schema or model
	filterValidationErrors := validators.CheckAppointmentPossibilityFilters(filter, models.ClinicDoctorMapping{})
	if filterValidationErrors != nil {
		return false, &response.IAppError{
			Message:    "Invalid filters passed to appointment possibility checker function",
			Reason:     "filters must match fields in clinic doctor mapping model",
			StatusCode: http.StatusBadRequest,
			ErrorObj:   filterValidationErrors,
		}
	}

	_, err := s.repo.CheckAppointmentPossible(ctx, filter)
	if err != nil {
		//here error means with these options no document was found
		if errors.Is(err, mongo.ErrNoDocuments) {
			return false, &response.IAppError{
				Message:    "Appointment not possible with given options",
				Reason:     "no document was found with these filters",
				ErrorObj:   err,
				StatusCode: http.StatusBadRequest,
			}
		}

		//here it means some db error occurred
		return false, &response.IAppError{
			Message:    "Failed to check appointment possibility",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	return true, nil
}

func (s TService) FetchClinicWithDoctors(ctx context.Context, filter bson.M) ([]dtos.ClinicDoctorDTO, *response.IAppError) {
	data, err := s.repo.FetchClinicWithDoctors(ctx, filter)
	if err != nil {
		return nil, &response.IAppError{
			Message:    "Failed to fetch clinic details",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	return data, nil
}

func (s TService) FetchDoctorWithClinics(ctx context.Context, filter bson.M) ([]dtos.DoctorWithClinic, *response.IAppError) {
	data, err := s.repo.FetchDoctorWithClinics(ctx, filter)
	if err != nil {
		return nil, &response.IAppError{
			Message:    "Failed to fetch Data",
			Reason:     err.Error(),
			ErrorObj:   err,
			StatusCode: http.StatusInternalServerError,
		}
	}

	return data, nil
}
