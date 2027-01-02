package repository

import (
	"context"

	"flec_blog/internal/model"

	"gorm.io/gorm"
)

type MedalRepository struct {
	db *gorm.DB
}

func NewMedalRepository(db *gorm.DB) *MedalRepository {
	return &MedalRepository{db: db}
}

func (r *MedalRepository) List(ctx context.Context) ([]model.Medal, error) {
	var medals []model.Medal
	err := r.db.WithContext(ctx).Order("minutes").Find(&medals).Error
	return medals, err
}

func (r *MedalRepository) Save(ctx context.Context, medal *model.Medal) error {
	db := r.db.WithContext(ctx)
	if medal.ID == 0 {
		return db.Create(medal).Error
	}
	result := db.Model(medal).Select("name", "icon", "minutes", "is_enabled").Updates(medal)
	if result.Error == nil && result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

func (r *MedalRepository) Delete(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).Delete(&model.Medal{}, id).Error
}

func (r *UserRepository) LoadMedals(user *model.User) error {
	return r.db.Where("user_id = ?", user.ID).Order("minutes").Find(&user.Medals).Error
}
