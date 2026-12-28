// Package users provides various layers for user module
package users

import (
	app "github.com/AlladinDev/AlShifa/internal/app"
	"github.com/AlladinDev/AlShifa/internal/shared/constants"
	appInterface "github.com/AlladinDev/AlShifa/internal/shared/interfaces"
	"github.com/AlladinDev/AlShifa/internal/shared/utils"
	controller "github.com/AlladinDev/AlShifa/internal/users/controller"
	repository "github.com/AlladinDev/AlShifa/internal/users/repository"
	service "github.com/AlladinDev/AlShifa/internal/users/service"

	"github.com/go-chi/chi/v5"
)

var Dependencies = []string{constants.NameAppStore}

func InitialiseUserModule(di appInterface.IDependencyInjection) {
	appStoreAny, _ := di.GetService(constants.NameAppStore)

	appStore, ok := appStoreAny.(*app.App)
	if !ok {
		panic("tried to get appstore from di in user module but failed")
	}

	messanger := appStore.Messanger
	repository := repository.NewRepository(appStore.DB)

	service := service.NewService(
		appStore.Cache,
		repository,
		utils.GenerateCryptoRandomString,
		utils.GenerateOTP,
		messanger,
		utils.GenerateJWT,
	)

	///add this service to di
	di.AddService(constants.NameUserService, service)

	controller := controller.ReturnNewController(service)
	appStore.Route("/user", func(r chi.Router) {
		r.Post("/", controller.InitiateLogin)
		r.Post("/verify", controller.VerifyLogin)
	})

}
