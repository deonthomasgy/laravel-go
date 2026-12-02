package main

import (
	"context"
	"log"

	"github.com/deonthomasgy/laravel-go/framework/foundation"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/routing"
)

func configure(router *routing.Router) {
	router.Get("/", func(request *httpx.Request) *httpx.Response {
		return httpx.Text("Laravel Go benchmark")
	})
}

func main() {
	app := foundation.New(configure)
	if err := app.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
