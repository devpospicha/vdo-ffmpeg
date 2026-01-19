package telegram_accounts

import (
	"log"
	repository "telegram-service/telegram/repository"
	service "telegram-service/telegram/service"

	"github.com/streadway/amqp"
)

type TelegramAccountController struct {
	telegramAccountService *service.TelegramAccountService
}

func NewTelegramAccountController(repo *repository.TelegramAccountRepository) *TelegramAccountController {
	telegramAccountService := service.NewTelegramAccountService(repo)
	return &TelegramAccountController{telegramAccountService: telegramAccountService}
}

func (uc *TelegramAccountController) HandleMessage(msg amqp.Delivery, channel *amqp.Channel) {
	queueName := msg.RoutingKey
	switch queueName {
	case "telegram_account_list_queue":
		uc.telegramAccountService.TelegramAccountListRequest(msg.Body, msg.ReplyTo, channel)
	case "telegram_account_create_queue":
		uc.telegramAccountService.CreateTelegramAccount(msg.Body, msg.ReplyTo, channel)
	case "telegram_account_update_queue":
		uc.telegramAccountService.UpdateTelegramAccount(msg.Body, msg.ReplyTo, channel)
	case "telegram_account_delete_queue":
		uc.telegramAccountService.DeleteTelegramAccount(msg.Body, msg.ReplyTo, channel)
	case "telegram_account_findOne_queue":
		uc.telegramAccountService.GetTelegramAccountByID(msg.Body, msg.ReplyTo, channel)
	case "telegram_send_message_queue":
		uc.telegramAccountService.SendMessage(msg.Body, msg.ReplyTo, channel)
	default:
		log.Printf("Unknown request received from Gateway: %v", queueName)
		log.Printf("Body %v", msg.Body)

	}

}
