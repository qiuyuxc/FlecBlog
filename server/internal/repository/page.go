package repository

import (
	"context"

	"flec_blog/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type PageRepository struct{ db *gorm.DB }

func NewPageRepository(db *gorm.DB) *PageRepository { return &PageRepository{db: db} }

func (r *PageRepository) List(ctx context.Context, page, size int) ([]model.CustomPage, int64, error) {
	var pages []model.CustomPage
	var total int64
	db := r.db.WithContext(ctx).Model(&model.CustomPage{})
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := db.Select(`id, title, path, enabled, created_at, updated_at,
		(SELECT COUNT(*) FROM custom_page_visitors WHERE page_id = custom_pages.id) AS visitors`).
		Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&pages).Error
	return pages, total, err
}

func (r *PageRepository) Get(ctx context.Context, id uint) (*model.CustomPage, error) {
	var page model.CustomPage
	err := r.db.WithContext(ctx).First(&page, id).Error
	return &page, err
}

func (r *PageRepository) Published(ctx context.Context, path string) (*model.CustomPage, error) {
	var page model.CustomPage
	err := r.db.WithContext(ctx).Where("path = ? AND enabled", path).First(&page).Error
	return &page, err
}

func (r *PageRepository) Save(ctx context.Context, page *model.CustomPage) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var old model.CustomPage
		if page.ID == 0 {
			if err := tx.Create(page).Error; err != nil {
				return err
			}
		} else {
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&old, page.ID).Error; err != nil {
				return err
			}
			if err := tx.Model(page).Select("title", "path", "html", "enabled").Updates(page).Error; err != nil {
				return err
			}
		}
		return syncPageImages(tx, old.HTML, page.HTML)
	})
}

func (r *PageRepository) SetEnabled(ctx context.Context, id uint, enabled bool) error {
	return pageChange(r.db.WithContext(ctx).Model(&model.CustomPage{}).Where("id = ?", id).Update("enabled", enabled))
}

func (r *PageRepository) Delete(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var old model.CustomPage
		if err := pageChange(tx.Clauses(clause.Returning{}).Delete(&old, id)); err != nil {
			return err
		}
		return syncPageImages(tx, old.HTML, "")
	})
}

// 编辑或删除 HTML 后重算相关图片状态，其他页面和文章仍可共用这些图片。
func syncPageImages(tx *gorm.DB, before, after string) error {
	if before == after {
		return nil
	}
	var files []model.File
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id, file_url, status").
		Where(`file_type LIKE 'image/%' AND strpos(?, NULLIF(regexp_replace(file_url, '^[^:/]+://[^/]+', ''), '')) > 0`, before+"\n"+after).
		Order("id").Find(&files).Error
	if err != nil {
		return err
	}
	for _, file := range files {
		used, err := fileReferenced(tx, file.FileURL)
		if err != nil {
			return err
		}
		status := 0
		if used {
			status = 1
		}
		if status != file.Status {
			if err := tx.Model(&file).Update("status", status).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func pageChange(result *gorm.DB) error {
	if result.Error == nil && result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

// 暂停的页面也保留其资源，方便后续重新启用。
func (r *PageRepository) ExistsByFileURL(url string) (bool, error) {
	var exists bool
	err := r.db.Raw("SELECT EXISTS (SELECT 1 FROM custom_pages WHERE strpos(html, ?) > 0)", url).Scan(&exists).Error
	return exists, err
}
