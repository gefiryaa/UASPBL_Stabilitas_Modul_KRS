package main

import (
	"log"

	"krsflow/config"
	"krsflow/internal/handler"

	"github.com/gofiber/fiber/v2"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	app := fiber.New()

	handler.RegisterRoutes(app)
	registerStatusRoute(app, newStatusStoreFromEnv())

	log.Printf("%s running on port %s", cfg.AppName, cfg.Port)

	log.Fatal(app.Listen(":" + cfg.Port))
}