package persistence

import (
	"context"

	"gorm.io/gorm"

	"shuru/internal/domain"
	"shuru/internal/repository"
)

type walletRepository struct {
	db *gorm.DB
}

// NewWalletRepository returns a GORM-backed repository.WalletRepository.
func NewWalletRepository(db *gorm.DB) repository.WalletRepository {
	return &walletRepository{db: db}
}

func (r *walletRepository) Create(ctx context.Context, userID int64) (domain.Wallet, error) {
	m := walletModel{UserID: userID}
	if err := r.db.WithContext(ctx).Create(&m).Error; err != nil {
		return domain.Wallet{}, mapError(err)
	}
	return m.toDomain(), nil
}

func (r *walletRepository) GetByID(ctx context.Context, id int64) (domain.Wallet, error) {
	var m walletModel
	res := r.db.WithContext(ctx).Where("id = ?", id).Limit(1).Find(&m)
	if res.Error != nil {
		return domain.Wallet{}, mapError(res.Error)
	}
	if res.RowsAffected == 0 {
		return domain.Wallet{}, domain.ErrWalletNotFound
	}
	return m.toDomain(), nil
}
