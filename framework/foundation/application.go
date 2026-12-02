// Package foundation provides the Laravel Go application lifecycle.
package foundation

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/deonthomasgy/laravel-go/framework/config"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/middleware"
	"github.com/deonthomasgy/laravel-go/framework/routing"
)

// Configurator configures an application's routes.
type Configurator func(*routing.Router)

// Application represents a configured Laravel Go application.
type Application struct {
	Config config.Config
	Router *routing.Router
	Logger *slog.Logger
}

// New creates an application and registers its standard health endpoint.
func New(configure Configurator) *Application {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	configuration, err := config.Load(mustWorkingDirectory())
	if err != nil {
		logger.Error("unable to load configuration", "error", err)
	}

	router := routing.New()
	router.Use(middleware.RequestID(), middleware.Recover(logger))
	router.Get("/up", func(*httpx.Request) *httpx.Response {
		return httpx.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	if configure != nil {
		configure(router)
	}

	return &Application{
		Config: configuration,
		Router: router,
		Logger: logger,
	}
}

// Handler returns the application's HTTP handler.
func (a *Application) Handler() http.Handler {
	return a.Router
}

// Run dispatches a framework command or serves the application.
func (a *Application) Run(ctx context.Context, arguments ...string) error {
	if len(arguments) == 0 {
		arguments = os.Args[1:]
	}
	if len(arguments) > 0 {
		switch arguments[0] {
		case "route:list":
			fmt.Print(routing.RouteList(a.Router.Routes()))
			return nil
		case "serve":
			// The serve command is accepted so the CLI can invoke the app uniformly.
		default:
			return fmt.Errorf("unknown command %q", arguments[0])
		}
	}

	return a.Serve(ctx)
}

// Serve starts the HTTP server and shuts it down gracefully.
func (a *Application) Serve(ctx context.Context) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	server := &http.Server{
		Addr:              a.Config.Address,
		Handler:           a.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errorChannel := make(chan error, 1)
	go func() {
		a.Logger.Info("application started", "address", a.Config.Address, "environment", a.Config.Environment)
		errorChannel <- server.ListenAndServe()
	}()

	select {
	case err := <-errorChannel:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		a.Logger.Info("application stopping")
		shutdownContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdownContext)
	}
}

func mustWorkingDirectory() string {
	directory, err := os.Getwd()
	if err != nil {
		return "."
	}
	return directory
}
