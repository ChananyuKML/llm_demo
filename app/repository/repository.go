package repository

import (
	"context"
	"fmt"

	"llm_demo/database"
	"llm_demo/entity"

	"gorm.io/gorm"
)

type PostgresERPRepo struct {
	db *gorm.DB
}

func NewPostgresERPRepo(db *gorm.DB) *PostgresERPRepo {
	return &PostgresERPRepo{db: db}
}

func (r *PostgresERPRepo) GetUserByEmail(ctx context.Context, email string) (*database.UserSchema, error) {
	var user database.UserSchema
	if err := r.db.Where("email = ?", email).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *PostgresERPRepo) GetUserInfo(ctx context.Context, userID uint) (*entity.User, error) {
	var u database.UserSchema
	if err := r.db.Preload("Roles").First(&u, userID).Error; err != nil {
		return nil, err
	}
	var roles []string
	for _, role := range u.Roles {
		roles = append(roles, role.Name)
	}
	return &entity.User{ID: u.ID, Email: u.Email, Salary: u.Salary, Roles: roles}, nil
}

// Data Governor: Physically filters DB queries based on user role
func (r *PostgresERPRepo) FetchAuthorizedData(ctx context.Context, userID uint, module string) (string, error) {
	user, err := r.GetUserInfo(ctx, userID)
	if err != nil {
		return "", err
	}

	isAdmin := user.IsAdmin()
	var contextData string

	switch module {
	case "hr":
		if isAdmin {
			var allUsers []database.UserSchema
			r.db.Find(&allUsers)
			for _, u := range allUsers {
				contextData += fmt.Sprintf("[Email: %s, Salary: %.2f] ", u.Email, u.Salary)
			}
		} else {
			contextData = fmt.Sprintf("[Your Profile -> Email: %s, Salary: %.2f]", user.Email, user.Salary)
		}
	case "invoices":
		var invoices []database.InvoiceSchema
		query := r.db
		if !isAdmin {
			query = query.Where("created_by_id = ?", userID)
		}
		query.Find(&invoices)
		for _, inv := range invoices {
			contextData += fmt.Sprintf("[Invoice ID: %d, Client: %s, Total: %.2f] ", inv.ID, inv.ClientName, inv.TotalAmount)
		}
	default:
		contextData = "No relevant data found for this module."
	}

	return contextData, nil
}

func (r *PostgresERPRepo) GetAssetDetailsJSON(ctx context.Context, assetID string) (string, error) {
	var asset database.AssetSchema

	err := r.db.Where("plate_number = ?", assetID).First(&asset).Error
	if err != nil {
		return `{"error": "Asset not found in database"}`, nil
	}

	return fmt.Sprintf(`{"type": "Company Car", "make": "%s", "model": "%s", "status": "%s"}`,
		asset.Make, asset.Model, asset.Status), nil
}

func (r *PostgresERPRepo) CreateTicket(ctx context.Context, userID uint, issue string, assetID string) (string, error) {
	ticket := database.TicketSchema{
		Issue:       issue,
		AssetPlate:  assetID,
		CreatedByID: userID,
		Status:      "Open",
	}

	if err := r.db.Create(&ticket).Error; err != nil {
		return `{"status": "error", "message": "Database failed to create ticket"}`, nil
	}

	// If it succeeds, give the LLM the REAL database ID!
	return fmt.Sprintf(`{"status": "success", "ticket_id": "TKT-%d", "message": "Ticket opened and routed to HR"}`, ticket.ID), nil
}
