package dto

type TelegramAccountCreateDTO struct {
	AccountName string `json:"account_name"`
	PhoneNumber string `json:"phone_number" binding:"required"`
	APIID       string `json:"api_id" binding:"required"`
	APIHash     string `json:"api_hash" binding:"required"`
	SessionData string `json:"session_data"`
}

type TelegramAccountUpdateDTO struct {
	ID          uint   `json:"id" binding:"required"`
	PhoneNumber string `json:"phone_number"`
	AccountName string `json:"account_name"`
	APIID       string `json:"api_id"`
	APIHash     string `json:"api_hash"`
	SessionData string `json:"session_data"`
}

type TelegramAccountDeleteDTO struct {
	ID uint `json:"id"`
}

type TelegramMessageDTO struct {
	ChatID  int64  `json:"chat_id"`
	Message string `json:"message"`
}
