package main

import (
	"log"

	"github.com/gofiber/fiber/v2"
)

func main() {
	app := fiber.New()

	// Health Check Endpoint
	app.Get("/api/v1/health", func(c *fiber.Ctx) error {
		return c.Status(fiber.StatusOK).JSON(fiber.Map{
			"success": true,
			"message": "KRSFlow API is running",
			"data": fiber.Map{
				"service": "KRSFlow",
				"status":  "healthy",
			},
		})
	})

	registerStatusRoute(app, newStatusStoreFromEnv())

	log.Println("KRSFlow API running on port 3000")

	log.Fatal(app.Listen(":3000"))
}
