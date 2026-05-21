package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"llm_demo/usecase"
	"mime/multipart"
	"net/http"
	"os"
	"time"

	"github.com/gofiber/fiber/v2"
)

type HTTPHandler struct {
	useCase *usecase.ERPLLMUseCase
}

func NewHTTPHandler(uc *usecase.ERPLLMUseCase) *HTTPHandler {
	return &HTTPHandler{useCase: uc}
}

type ExtractorResponse struct {
	ImageContext []string `json:"image_context"`
	VoiceText    string   `json:"voice_text"`
}

func (h *HTTPHandler) Login(c *fiber.Ctx) error {
	type LoginRequest struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	var req LoginRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "invalid request"})
	}

	token, err := h.useCase.Login(c.Context(), req.Email, req.Password)
	if err != nil {
		return c.Status(401).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{"token": token})
}

func (h *HTTPHandler) Ask(c *fiber.Ctx) error {
	question := c.FormValue("question")
	SessionID := c.FormValue("session_id")

	// 1. Check for existing session in Cookie
	if SessionID == "" {
		SessionID = c.Cookies("chat_session")
	}

	// 2. AUTO-GENERATE if it's a brand new conversation
	if SessionID == "" {
		SessionID = "ticket-" + fmt.Sprintf("%d", time.Now().Unix())
		// (Or use uuid.New().String() if you imported the google/uuid package)
	}

	userID := c.Locals("user_id").(uint)
	imageFile, _ := c.FormFile("image")
	audioFile, _ := c.FormFile("audio")
	finalPrompt := question

	// Create a temp directory to hold files waiting for Qwen to review them
	os.MkdirAll("./temp", os.ModePerm)

	// If a file exists, save it and tell Qwen where it is!
	if imageFile != nil {
		filename := fmt.Sprintf("img_%d_%s", time.Now().Unix(), imageFile.Filename)
		c.SaveFile(imageFile, "./temp/"+filename)

		// The Router and Qwen will both read this directive
		finalPrompt += fmt.Sprintf("\n\n[System Directive: User uploaded an image file named '%s'. Use your analyze_media tool to view it.]", filename)
	}

	if audioFile != nil {
		filename := fmt.Sprintf("aud_%d_%s", time.Now().Unix(), audioFile.Filename)
		c.SaveFile(audioFile, "./temp/"+filename)
		finalPrompt += fmt.Sprintf("\n\n[System Directive: User uploaded an audio file named '%s'. Use your analyze_media tool to listen to it.]", filename)
	}

	answer, returnedSessionID, err := h.useCase.HandleQuery(c.Context(), userID, SessionID, finalPrompt)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	// Set the "Sticky Session" Cookie
	c.Cookie(&fiber.Cookie{
		Name:     "chat_session",
		Value:    returnedSessionID,
		Expires:  time.Now().Add(24 * time.Hour), // Remember them for 24 hours
		HTTPOnly: true,                           // Security best practice: JavaScript cannot steal this cookie
	})

	return c.JSON(fiber.Map{
		"session_id": returnedSessionID,
		"answer":     answer,
	})
}

// Helper function to send files to the Python Extractor
func (h *HTTPHandler) sendFilesToPython(imageFile *multipart.FileHeader, audioFile *multipart.FileHeader) (*ExtractorResponse, error) {

	// 1. Create a memory buffer to hold our "virtual form"
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// 2. Attach the Image (if the user uploaded one)
	if imageFile != nil {
		file, err := imageFile.Open() // Open the file Go just received
		if err == nil {
			defer file.Close()
			// Create a form field named "image"
			part, _ := writer.CreateFormFile("image", imageFile.Filename)
			// Copy the binary data into the form field
			io.Copy(part, file)
		}
	}

	// 3. Attach the Audio (if the user uploaded one)
	if audioFile != nil {
		file, err := audioFile.Open()
		if err == nil {
			defer file.Close()
			part, _ := writer.CreateFormFile("audio", audioFile.Filename)
			io.Copy(part, file)
		}
	}

	// 4. CLOSE THE WRITER! (Crucial: this writes the final boundary of the form)
	writer.Close()

	// 5. Fire the POST request to the Python Docker container
	extractorURL := os.Getenv("EXTRACTOR_URL")
	if extractorURL == "" {
		extractorURL = "http://extractor:8000/process-media"
	}

	req, err := http.NewRequest("POST", extractorURL, body)
	if err != nil {
		return nil, err
	}

	// MUST set this header so Python FastAPI knows how to parse it!
	req.Header.Set("Content-Type", writer.FormDataContentType())

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	// 6. Decode Python's JSON answer and return it
	var extResp ExtractorResponse
	if err := json.NewDecoder(resp.Body).Decode(&extResp); err != nil {
		return nil, err
	}

	return &extResp, nil
}
