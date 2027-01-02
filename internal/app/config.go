// Package app provides internal application dependencies and configuration.
package app

import (
	"net/http"

	"github.com/AlladinDev/AlShifa/internal/shared/interfaces"
	"github.com/go-chi/chi/v5"
	"github.com/go-webauthn/webauthn/webauthn"
	"go.mongodb.org/mongo-driver/mongo"
)

type ICache interfaces.Cache[string, []byte]

type App struct {
	*chi.Mux
	DB            *mongo.Database
	Cache         interfaces.Cache[string, any]
	Broker        interfaces.EventMessanger
	httpClint     *http.Client
	ImageUploader interfaces.IImageUploader
	Messanger     interfaces.ISender
	WebAuthUser   *webauthn.User
	WebAuthModule *webauthn.WebAuthn
	KVStore       ICache
}

func NewApp() *App {
	return &App{}
}

func (app *App) WithCache(cache interfaces.Cache[string, any]) *App {
	app.Cache = cache
	return app
}

func (app *App) WithWebAuthModule(module *webauthn.WebAuthn) *App {
	app.WebAuthModule = module
	return app
}
func (app *App) WithEventManager(manager interfaces.EventMessanger) *App {
	if manager == nil {
		panic("event manager cannot be nil in di container setup")
	}
	app.Broker = manager
	return app
}

func (app *App) WithWebAuthUser(user *webauthn.User) *App {
	app.WebAuthUser = user
	return app
}

func (app *App) WithServer(mux *chi.Mux) *App {
	app.Mux = mux
	return app
}

func (app *App) WithDB(db *mongo.Database) *App {
	app.DB = db
	return app
}

func (app *App) WithImageUploader(imageUploader interfaces.IImageUploader) *App {
	app.ImageUploader = imageUploader
	return app
}

func (app *App) WithHTTPClient() *App {
	app.httpClint = &http.Client{}
	return app
}

func (app *App) WithBroker(broker interfaces.EventMessanger) *App {
	app.Broker = broker
	return app
}

func (app *App) WithKVStore(cache ICache) *App {
	app.KVStore = cache
	return app
}

func (app *App) WithMessanger(messanger interfaces.ISender) *App {
	app.Messanger = messanger
	return app
}
