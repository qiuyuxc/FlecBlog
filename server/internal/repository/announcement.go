package repository

import (
	"context"
	"time"

	"flec_blog/internal/model"
	"gorm.io/gorm"
)

type AnnouncementRepository struct {
	db *gorm.DB
}

func NewAnnouncementRepository(db *gorm.DB) *AnnouncementRepository {
	return &AnnouncementRepository{db: db}
}

func (r *AnnouncementRepository) GetPublished(ctx context.Context, id uint) (*model.Announcement, error) {
	var item model.Announcement
	err := r.db.WithContext(ctx).Where("is_publish").First(&item, id).Error
	return &item, err
}

func (r *AnnouncementRepository) List(ctx context.Context, publishedOnly bool, page, size int) ([]model.Announcement, int64, error) {
	query := r.db.WithContext(ctx).Model(&model.Announcement{})
	order := "updated_at DESC, id DESC"
	if publishedOnly {
		query = query.Where("is_publish")
		order = "published_at DESC, id DESC"
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.Announcement
	err := query.Order(order).Offset((page - 1) * size).Limit(size).Find(&rows).Error
	return rows, total, err
}

func (r *AnnouncementRepository) Save(ctx context.Context, item *model.Announcement) error {
	db := r.db.WithContext(ctx)
	if item.ID == 0 {
		if item.IsPublish {
			now := time.Now()
			item.PublishedAt = &now
		}
		return db.Create(item).Error
	}
	// 编辑已发布公告保留发布时间。下架再发布时重新排序。
	result := db.Model(item).Updates(map[string]any{
		"title": item.Title, "content": item.Content, "is_publish": item.IsPublish,
		"published_at": gorm.Expr("CASE WHEN ? THEN COALESCE(published_at, NOW()) ELSE NULL END", item.IsPublish),
	})
	if result.Error == nil && result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

func (r *AnnouncementRepository) Delete(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).Delete(&model.Announcement{}, id).Error
}
