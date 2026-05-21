package database

import (
	"fmt"
	"log"
	"os"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type UserSchema struct {
	gorm.Model
	Email    string `gorm:"unique;not null"`
	Password string `gorm:"not null"`
	Salary   float64
	Roles    []RoleSchema `gorm:"many2many:user_roles;"`
}

type AssetSchema struct {
	gorm.Model
	PlateNumber string `gorm:"unique;not null"`
	Make        string
	CarModel    string
	Status      string
}

type TicketSchema struct {
	gorm.Model
	Issue       string
	AssetPlate  string // The license plate or asset ID
	CreatedByID uint   // Links to the UserSchema.ID
	Status      string // e.g., "Open", "In Progress", "Closed"
}

type RoleSchema struct {
	gorm.Model
	Name string `gorm:"unique;not null"`
}

type InvoiceSchema struct {
	gorm.Model
	CreatedByID uint
	ClientName  string
	TotalAmount float64
}

func ConnectAndSeedDB() *gorm.DB {
	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=disable",
		os.Getenv("DB_HOST"), os.Getenv("DB_USER"), os.Getenv("DB_PASSWORD"), os.Getenv("DB_NAME"), os.Getenv("DB_PORT"))

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal("Failed to connect to database:", err)
	}

	db.AutoMigrate(&UserSchema{}, &RoleSchema{}, &InvoiceSchema{}, &AssetSchema{}, &TicketSchema{})
	var adminRole, empRole RoleSchema
	db.FirstOrCreate(&adminRole, RoleSchema{Name: "admin"})
	db.FirstOrCreate(&empRole, RoleSchema{Name: "employee"})

	hash, _ := bcrypt.GenerateFromPassword([]byte("password"), 10)

	admin := UserSchema{Email: "admin@erp.com", Password: string(hash), Salary: 100000}
	if err := db.FirstOrCreate(&admin, UserSchema{Email: "admin@erp.com"}).Error; err == nil {
		db.Model(&admin).Association("Roles").Append(&adminRole)
	}

	staff := UserSchema{Email: "staff@erp.com", Password: string(hash), Salary: 50000}
	if err := db.FirstOrCreate(&staff, UserSchema{Email: "staff@erp.com"}).Error; err == nil {
		db.Model(&staff).Association("Roles").Append(&empRole)
	}

	db.FirstOrCreate(&InvoiceSchema{CreatedByID: 1, ClientName: "MegaCorp", TotalAmount: 5000.00})
	db.FirstOrCreate(&InvoiceSchema{CreatedByID: 2, ClientName: "SmallBiz", TotalAmount: 350.00})

	db.FirstOrCreate(&AssetSchema{
		PlateNumber: "AB-1234",
		Make:        "Toyota",
		CarModel:    "Hilux",
		Status:      "Active - Insured",
	})

	db.FirstOrCreate(&AssetSchema{
		PlateNumber: "ZZ-9999",
		Make:        "Honda",
		CarModel:    "Civic",
		Status:      "In Repair",
	})

	return db
}
