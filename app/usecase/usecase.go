package usecase

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"time"

	"llm_demo/database" // Note: Check if your project is llm_demo or llm_test
	"llm_demo/entity"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/ollama/ollama/api"
	"golang.org/x/crypto/bcrypt"
)

// ---------------------------------------------------------
// 1. Interfaces
// ---------------------------------------------------------
type ERPRepository interface {
	GetUserByEmail(ctx context.Context, email string) (*database.UserSchema, error)
	GetUserInfo(ctx context.Context, userID uint) (*entity.User, error)
	FetchAuthorizedData(ctx context.Context, userID uint, module string) (string, error)
	GetAssetDetailsJSON(ctx context.Context, assetID string) (string, error)
	CreateTicket(ctx context.Context, userID uint, issue string, assetID string) (string, error)
}

type LLMProvider interface {
	Chat(ctx context.Context, messages []api.Message, tools []api.Tool) (string, []api.ToolCall, error)
}

type SessionRepository interface {
	GetHistory(sessionID string) []entity.ChatMessage
	AddMessage(sessionID string, msg entity.ChatMessage)
	ClearSession(sessionID string)
}

// ---------------------------------------------------------
// 2. Struct & Constructor
// ---------------------------------------------------------
type ERPLLMUseCase struct {
	repo    ERPRepository
	llm     LLMProvider
	session SessionRepository
}

func NewERPLLMUseCase(r ERPRepository, l LLMProvider, s SessionRepository) *ERPLLMUseCase {
	return &ERPLLMUseCase{repo: r, llm: l, session: s}
}

var JWTSecret = []byte("super-secret-key-change-in-prod")

// ---------------------------------------------------------
// 3. Mock APIs & Tool Setup
// ---------------------------------------------------------

func openTicket(issue string, assetID string) string {
	return `{"status": "success", "ticket_id": "TKT-999", "message": "Ticket routed to HR"}`
}

var hrTools []api.Tool

// FIX 1: Use init() to safely build the ToolPropertiesMap using Ollama's strict methods
// FIX: Use init() to safely build the ToolPropertiesMap using Ollama's strict methods
func init() {
	toolsJSON := `[
		{
			"type": "function",
			"function": {
				"name": "get_asset_details",
				"description": "Fetch details about a company asset using its license plate or ID.",
				"parameters": {
					"type": "object",
					"properties": {
						"asset_id": {
							"type": "string",
							"description": "The license plate or ID of the asset."
						}
					},
					"required": ["asset_id"]
				}
			}
		},
		{
			"type": "function",
			"function": {
				"name": "open_ticket",
				"description": "Open an HR or IT support ticket.",
				"parameters": {
					"type": "object",
					"properties": {
						"issue": {
							"type": "string",
							"description": "A description of the issue."
						},
						"asset_id": {
							"type": "string",
							"description": "The license plate or ID of the asset involved."
						}
					},
					"required": ["issue", "asset_id"]
				}
			}
		},
		{
			"type": "function",
			"function": {
				"name": "analyze_media",
				"description": "Sends an uploaded image or audio file to the vision/voice extractor server. Call this tool immediately when the user prompt indicates they have uploaded a file.",
				"parameters": {
					"type": "object",
					"properties": {
						"filename": {
							"type": "string",
							"description": "The exact filename provided in the System Note (e.g., temp_123.jpg)"
						}
					},
					"required": ["filename"]
				}
			}
		}
	]`

	// Dynamically map the JSON to whatever structs the current Ollama SDK version uses
	if err := json.Unmarshal([]byte(toolsJSON), &hrTools); err != nil {
		panic("Failed to parse hrTools JSON: " + err.Error())
	}
}

// ---------------------------------------------------------
// 4. Authentication Logic
// ---------------------------------------------------------
func (u *ERPLLMUseCase) Login(ctx context.Context, email, password string) (string, error) {
	user, err := u.repo.GetUserByEmail(ctx, email)
	if err != nil {
		return "", errors.New("invalid email or password")
	}

	err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password))
	if err != nil {
		return "", errors.New("invalid email or password")
	}

	claims := jwt.MapClaims{
		"user_id": user.ID,
		"exp":     time.Now().Add(time.Hour * 72).Unix(),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(JWTSecret)
}

// ---------------------------------------------------------
// 5. Intent Router
// ---------------------------------------------------------
// Notice we added sessionID as a parameter
func (u *ERPLLMUseCase) detectModule(ctx context.Context, sessionID string, question string) string {
	// 1. Make the prompt smarter so it knows cars = HR
	systemMsg := `You are an intent classification router for an ERP system.
	Categorize the input into EXACTLY ONE of the following: "hr", "invoices", or "unknown".
	
	ROUTING RULES:
	- "hr" handles: salaries, employees, support tickets, company cars, broken assets, license plates, vehicle damage, and any audio/images containing cars, tires, or accidents.
	- "invoices" handles: billing, clients, totals, and uploaded receipts.
	
	CRITICAL MULTIMODAL RULE: 
	The input may contain hidden tags like [System Directive: User uploaded an image containing: car]. You MUST use these tags to determine the category. For example, an image of a "car" or "truck" always routes to "hr".
	
	Respond with ONLY ONE WORD from the choices above. No punctuation. No explanation.`

	// 2. Give the router the chat history so it understands context like "AB-1234"
	history := u.session.GetHistory(sessionID)
	var contextLog string
	for _, msg := range history {
		contextLog += msg.Role + ": " + msg.Content + "\n"
	}

	fullPrompt := fmt.Sprintf("Chat History:\n%s\n\nNew User Message: %s", contextLog, question)

	// Send to LLM
	response, _, err := u.llm.Chat(ctx, []api.Message{
		{Role: "system", Content: systemMsg},
		{Role: "user", Content: fullPrompt},
	}, nil)

	if err != nil {
		fmt.Println("Router Error:", err)
		return "unknown"
	}

	// 3. Clean up the response (LLMs sometimes add periods or extra spaces)
	module := strings.TrimSpace(strings.ToLower(response))

	if strings.Contains(module, "hr") {
		return "hr"
	}
	if strings.Contains(module, "invoice") {
		return "invoices"
	}

	// Debugging: If it STILL fails, this will print exactly what the LLM said in your terminal so we can fix it!
	fmt.Printf("DEBUG - Router failed. It outputted: '%s'\n", response)
	return "hr"
}

// ---------------------------------------------------------
// 6. The Agentic Loop (Core Logic)
// ---------------------------------------------------------
func (u *ERPLLMUseCase) HandleQuery(ctx context.Context, userID uint, sessionID string, question string) (string, string, error) {

	if sessionID == "" {
		sessionID = uuid.New().String()
	}

	module := u.detectModule(ctx, sessionID, question)

	if module == "unknown" {
		return "I couldn't determine which department you are asking about. Please clarify.", sessionID, nil
	}

	authData, err := u.repo.FetchAuthorizedData(ctx, userID, module)
	if err != nil {
		return "", sessionID, err
	}

	systemMsg := fmt.Sprintf(`You are an HR/ERP Assistant handling employee requests.
    Authorized Data: %s
    Rule: Use strictly the Authorized Data to answer. If the user is reporting an issue (like a broken item), check if you have all details (like asset ID). If not, ask them for missing details. Use your tools to look up assets and open tickets when ready.`, authData)

	var llmMessages []api.Message
	llmMessages = append(llmMessages, api.Message{Role: "system", Content: systemMsg})

	history := u.session.GetHistory(sessionID)
	for _, msg := range history {
		llmMessages = append(llmMessages, api.Message{Role: msg.Role, Content: msg.Content})
	}

	llmMessages = append(llmMessages, api.Message{Role: "user", Content: question})
	u.session.AddMessage(sessionID, entity.ChatMessage{Role: "user", Content: question})

	for {
		responseTxt, toolCalls, err := u.llm.Chat(ctx, llmMessages, hrTools)
		if err != nil {
			return "", sessionID, err
		}

		if responseTxt != "" {
			llmMessages = append(llmMessages, api.Message{Role: "assistant", Content: responseTxt})
		}

		if len(toolCalls) == 0 {
			u.session.AddMessage(sessionID, entity.ChatMessage{Role: "assistant", Content: responseTxt})
			// Return both the text and the sessionID!
			return responseTxt, sessionID, nil
		}

		for _, tc := range toolCalls {
			args := tc.Function.Arguments.ToMap()
			var toolResult string

			switch tc.Function.Name {
			case "analyze_media":
				filename, _ := args["filename"].(string)
				toolResult = u.triggerPythonExtractor(filename)
				os.Remove("./temp/" + filename)

			case "get_asset_details":
				assetID, _ := args["asset_id"].(string)
				toolResult, _ = u.repo.GetAssetDetailsJSON(ctx, assetID)

			case "open_ticket":
				issue, _ := args["issue"].(string)
				assetID, _ := args["asset_id"].(string)
				toolResult, _ = u.repo.CreateTicket(ctx, userID, issue, assetID)

				// 3. AUTO-DESTRUCT MEMORY!
				// The ticket is open, the task is done. Wipe the RAM!
				u.session.ClearSession(sessionID)
			}

			llmMessages = append(llmMessages, api.Message{
				Role:    "tool",
				Content: toolResult,
			})
		}
	}
}

func (u *ERPLLMUseCase) triggerPythonExtractor(filename string) string {
	filePath := "./temp/" + filename
	file, err := os.Open(filePath)
	if err != nil {
		return `{"error": "File not found on server"}`
	}
	defer file.Close()

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// Determine if we are sending an image or audio to Python
	field := "image"
	if strings.HasPrefix(filename, "aud_") {
		field = "audio"
	}

	part, _ := writer.CreateFormFile(field, filename)
	io.Copy(part, file)
	writer.Close()

	// Post to the Extractor Microservice
	req, _ := http.NewRequest("POST", "http://extractor:8000/process-media", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return `{"error": "Vision server is currently offline"}`
	}
	defer resp.Body.Close()

	// Read Python's JSON response and return it directly to Qwen
	respBytes, _ := io.ReadAll(resp.Body)
	return string(respBytes)
}
