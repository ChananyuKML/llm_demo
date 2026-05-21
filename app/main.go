package main

import (
	"llm_demo/database"
	"llm_demo/handler"
	"llm_demo/middleware"
	"llm_demo/repository"
	"llm_demo/usecase"

	"github.com/gofiber/fiber/v2"
)

func main() {
	// Initialize Dependencies
	db := database.ConnectAndSeedDB()
	ollama := database.NewOllamaClient("http://ollama:11434")
	sessionRepo := repository.NewInMemorySessionRepo() // Start Memory Store

	// Wire Clean Architecture
	repo := repository.NewPostgresERPRepo(db)
	uc := usecase.NewERPLLMUseCase(repo, ollama, sessionRepo)
	httpHandler := handler.NewHTTPHandler(uc)

	app := fiber.New()

	// Routes
	app.Post("/login", httpHandler.Login)

	api := app.Group("/api", middleware.RequireAuth())
	api.Post("/ask", httpHandler.Ask)

	app.Listen(":8080")
}
