package model

import (
	"time"

	"gorm.io/gorm"
)

type TelegramMessage struct {
	ID          uint      `gorm:"primaryKey;autoIncrement"`
	ChatID      string    `gorm:"not null"`
	Text        string    `gorm:"not null"`
	MessageType string    `gorm:"not null"` // e.g., text, photo, etc.
	SentAt      time.Time `gorm:"not null"`
	CreatedAt   time.Time `gorm:"autoCreateTime"`
	UpdatedAt   time.Time `gorm:"autoUpdateTime"`
}

type TelegramAccount struct {
	ID          uint   `gorm:"primaryKey;autoIncrement" json:"id"`
	AccountName string `gorm:"type:varchar(20);not null" json:"account_name"`

	PhoneNumber string     `gorm:"type:varchar(20);not null" json:"phone_number"`
	APIID       string     `gorm:"type:varchar(50);not null" json:"api_id"`
	APIHash     string     `gorm:"type:varchar(100);not null" json:"api_hash"`
	SessionData string     `gorm:"type:text" json:"session_data"`
	CreatedAt   *time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt   *time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (TelegramAccount) TableName() string {
	return "TelegramAccount"
}

// MigrateUsers automates the user table migration
func MigrateTelegramAccount(db *gorm.DB) {
	db.AutoMigrate(&TelegramAccount{})
}

func (TelegramMessage) TableName() string {
	return "TelegramMessage"
}

// MigrateUsers automates the user table migration
func MigrateTelegramMessage(db *gorm.DB) {
	db.AutoMigrate(&TelegramMessage{})
}
