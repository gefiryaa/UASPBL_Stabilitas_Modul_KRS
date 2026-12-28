package handler

import "github.com/gofiber/fiber/v2"

// RegisterRoutes mendaftarkan seluruh endpoint API KRSFlow.
func RegisterRoutes(app *fiber.App) {
	api := app.Group("/api/v1")

	api.Get("/health", HealthCheck)
}

// HealthCheck memeriksa apakah API berjalan.
func HealthCheck(c *fiber.Ctx) error {
	return SuccessResponse(c, fiber.StatusOK, "KRSFlow API is running", fiber.Map{
		"service": "KRSFlow",
		"status":  "healthy",
	})
}
