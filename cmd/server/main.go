package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AlladinDev/AlShifa/internal/clinic"
	"github.com/AlladinDev/AlShifa/internal/clinicdoctor"
	plan "github.com/AlladinDev/AlShifa/internal/clinicplan"
	"github.com/AlladinDev/AlShifa/internal/database"
	"github.com/AlladinDev/AlShifa/internal/dependencyinjection"
	doctor "github.com/AlladinDev/AlShifa/internal/doctor"
	lavinMq "github.com/AlladinDev/AlShifa/internal/lavinmq"
	"github.com/AlladinDev/AlShifa/internal/owner"
	"github.com/AlladinDev/AlShifa/internal/upstash"
	user "github.com/AlladinDev/AlShifa/internal/users"
	"github.com/AlladinDev/AlShifa/internal/whatsapp"

	app "github.com/AlladinDev/AlShifa/internal/app"
	appointmentModule "github.com/AlladinDev/AlShifa/internal/appointment"
	"github.com/AlladinDev/AlShifa/internal/shared/cache"
	constants "github.com/AlladinDev/AlShifa/internal/shared/constants"
	alShifaMiddlewares "github.com/AlladinDev/AlShifa/internal/shared/middleware"
	"github.com/AlladinDev/AlShifa/internal/shared/utils"

	chiMiddlewares "github.com/go-chi/chi/middleware"
	"github.com/go-chi/chi/v5"
)

func main() {
	//here create a central context so that if app shutsdown we can close all connections
	appContext, shutDown := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer shutDown()

	start := time.Now()
	//	here use recover function inside defer
	defer func() {
		if err := recover(); err != nil {
			fmt.Println("panicked but recovered inside main function error is ", err)
		}
	}()

	utils.LoadEnvs(".env")

	//get the port
	port := os.Getenv("PORT")

	if port == "" {
		port = "8090"
	}
	addr := ":" + port

	//create chi router parent router
	chiRouter := chi.NewRouter()

	//--------------------apply middlewares----------------
	//timeout middewares
	//chiRouter.Use(chiMiddlewares.Recoverer)
	chiRouter.Use(chiMiddlewares.Timeout(constants.RequestTimeout))
	//chiRouter.Use(chiMiddlewares.Logger)
	chiRouter.Use(alShifaMiddlewares.Cors)

	//call monogodb connect function
	mongoClient, mongoErr := database.ConnectMongo(os.Getenv("MONGODB_URL"))
	if mongoErr != nil {
		log.Fatal("Failed to connect to mongodb ", mongoErr)
	}

	defer database.Disconnect(mongoClient)

	// version router this will be v1 router for api versioning
	v1 := chi.NewRouter()
	chiRouter.Mount("/v1", v1)

	//call initialization function in upstash fileupload so that modules can use it to upload files
	upStashFileUploader := upstash.NewUpStashFileModule()
	di := dependencyinjection.NewDI()

	whatsappMessanger := whatsapp.NewWhatsappMessanger()

	//event manager
	eventManager, eventManagerSetupErr := lavinMq.InitializeLavinMqWithAllSetup(appContext)
	if eventManagerSetupErr != nil {
		log.Fatal(eventManagerSetupErr.Error())
	}

	fmt.Println("event manager in main.go is ", eventManager.Publish)

	appStore := app.NewApp().
		WithDB(mongoClient.Database("AlShifa")).
		WithServer(v1).
		WithCache(cache.NewCache()).
		WithMessanger(whatsappMessanger).
		WithEventManager(eventManager).
		WithImageUploader(upStashFileUploader)

	//add the appstore to di because modules need it
	di.AddService(constants.NameAppStore, appStore)

	di.RegisterModule(constants.NameClinicModule, clinic.InitialiseclinicModule, clinic.Dependencies)
	di.RegisterModule(constants.NamePlanModule, plan.InitializePlanModule, plan.Dependencies)
	di.RegisterModule(constants.NameDoctorModule, doctor.InitializeDoctorModule, doctor.Dependencies)
	di.RegisterModule(constants.NameDoctorClinicMappingModule, clinicdoctor.InitClinicDoctorMapping, clinicdoctor.Dependencies)
	di.RegisterModule(constants.NameUserModule, user.InitialiseUserModule, user.Dependencies)
	di.RegisterModule(constants.NameAppointmentModule, appointmentModule.InitAppointmentModule, appointmentModule.Dependendies)
	di.RegisterModule(constants.NameOwnerModule, owner.InitOwner, owner.Dependencies)
	di.Instantiatemodules()

	log.Printf("INIT took %v", time.Since(start))

	server := http.Server{
		Addr:    addr,
		Handler: chiRouter,
	}

	//run this server in separate go routine so that main function can listen to os signals
	go func() {
		if err := server.ListenAndServe(); err != nil {
			fmt.Println("Server msg : ", err.Error())
		}
	}()

	//code for graceful shutdown of all resources
	//here listen to os signals
	<-appContext.Done()

	//make a new ctx longer on so that cleanup can be done
	newCtx, stop := context.WithTimeout(context.Background(), 4*time.Second)
	defer stop()

	//now as timeout has happened giving enough time for graceful cleanup so call shutdown and os.exit
	if err := server.Shutdown(newCtx); err != nil {
		fmt.Println(err)
	}

}
