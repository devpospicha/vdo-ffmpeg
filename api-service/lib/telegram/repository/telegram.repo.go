// repository/telegram_account_repository.go
package repository

import (
	"log"
	models "telegram-service/telegram/model"

	"gorm.io/gorm"
)

type TelegramAccountRepository struct {
	db *gorm.DB
}

func NewTelegramAccountRepository(db *gorm.DB) *TelegramAccountRepository {
	return &TelegramAccountRepository{db: db}
}
func (r *TelegramAccountRepository) GetTelegramAccountList(page int, limit int, query string) ([]*models.TelegramAccount, int, error) {
	offset := (page - 1) * limit
	var users []*models.TelegramAccount
	var total int64
	db := r.db
	baseQuery := db.Model(&models.TelegramAccount{})
	if query != "" {
		baseQuery = baseQuery.Where("phone_number LIKE ?", "%"+query+"%")
		log.Printf("Generated SQL Query: %v", baseQuery.Statement.SQL.String())
	}
	// Count the total number of records matching the query
	err := baseQuery.Count(&total).Error
	if err != nil {
		return nil, 0, err
	}

	// Then, retrieve the paginated list
	err = baseQuery.Offset(offset).Limit(limit).Find(&users).Error
	if err != nil {
		return nil, 0, err
	}

	return users, int(total), nil
}
func (repo *TelegramAccountRepository) Create(account *models.TelegramAccount) (*models.TelegramAccount, error) {
	if err := repo.db.Create(account).Error; err != nil {
		return nil, err
	}
	return account, nil
}

func (repo *TelegramAccountRepository) Update(account *models.TelegramAccount) (*models.TelegramAccount, error) {
	if err := repo.db.Save(account).Error; err != nil {
		return nil, err
	}
	return account, nil
}

func (repo *TelegramAccountRepository) FindByPhoneNumber(phoneNumber string) (*models.TelegramAccount, error) {
	var account models.TelegramAccount
	if err := repo.db.Where("phone_number = ?", phoneNumber).First(&account).Error; err != nil {
		return nil, err
	}
	return &account, nil
}

func (repo *TelegramAccountRepository) Delete(id uint) error {
	if err := repo.db.Delete(&models.TelegramAccount{}, id).Error; err != nil {
		return err
	}
	return nil
}

/*
func (r *TelegramAccountRepository) GetByID(accountID uint) (*models.TelegramAccount, error) {
	var account models.TelegramAccount
	baseQuery := r.db.Model(&models.TelegramAccount{})
	err := baseQuery.Where("id = ?", accountID).First(&account).Error
	log.Printf("FindById SQL Query: %v", baseQuery.Statement.SQL.String())
	if err != nil {
		return nil, err
	}
	return &account, nil
}
*/

func (repo *TelegramAccountRepository) GetByID(id uint) (*models.TelegramAccount, error) {
	var account models.TelegramAccount
	if err := repo.db.First(&account, id).Error; err != nil {
		return nil, err
	}
	return &account, nil
}

func (repo *TelegramAccountRepository) GetTelegramAccountByID(id int) (*models.TelegramAccount, error) {
	var account models.TelegramAccount
	if err := repo.db.First(&account, id).Error; err != nil {
		return nil, err
	}
	return &account, nil
}
