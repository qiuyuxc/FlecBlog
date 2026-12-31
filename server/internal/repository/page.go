package repository

import (
	"context"
	"errors"
	"net/url"
	"path"
	"strings"

	"flec_blog/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type PageRepository struct {
	db    *gorm.DB
	links bool
}

func NewPageRepository(db *gorm.DB) *PageRepository { return &PageRepository{db: db} }

func NewLinkRepository(db *gorm.DB) *PageRepository { return &PageRepository{db: db, links: true} }

// 后台按资源类型隔离读写，前台按唯一的访问路径统一解析。
func (r *PageRepository) byType(db *gorm.DB) *gorm.DB {
	return db.Where("(target_url <> '') = ?", r.links)
}

func (r *PageRepository) List(ctx context.Context, page, size int) ([]model.CustomPage, int64, error) {
	var pages []model.CustomPage
	var total int64
	db := r.byType(r.db.WithContext(ctx).Model(&model.CustomPage{}))
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	columns := "id, title, path, enabled, created_at, updated_at"
	if r.links {
		columns += ", target_url, redirect_count"
	} else {
		columns += ", (SELECT COUNT(*) FROM custom_page_visitors WHERE page_id = custom_pages.id) AS visitors"
	}
	err := db.Select(columns).
		Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&pages).Error
	return pages, total, err
}

func (r *PageRepository) Get(ctx context.Context, id uint) (*model.CustomPage, error) {
	var page model.CustomPage
	err := r.byType(r.db.WithContext(ctx)).First(&page, id).Error
	return &page, err
}

func (r *PageRepository) Published(ctx context.Context, path string) (*model.CustomPage, error) {
	var page model.CustomPage
	err := r.db.WithContext(ctx).Where("path = ? AND enabled", path).First(&page).Error
	return &page, err
}

// 只在发起跳转时递增，编辑链接不会重置计数，访问也不会改变编辑时间。
func (r *PageRepository) RecordRedirect(ctx context.Context, id uint, target string) error {
	return pageChange(r.byType(r.db.WithContext(ctx)).Model(&model.CustomPage{}).
		Where("id = ? AND enabled AND target_url = ?", id, target).
		UpdateColumn("redirect_count", gorm.Expr("redirect_count + 1")))
}

var ErrLinkLoop = errors.New("链接会形成循环跳转")

// 只有修改站内跳转关系时才需要串行检查，避免两个管理员同时保存互指的链接。
func checkLinkLoop(tx *gorm.DB, link *model.CustomPage) error {
	if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext('custom_pages.links'))").Error; err != nil {
		return err
	}
	seen := map[string]bool{link.Path: true}
	target := link.TargetURL
	for strings.HasPrefix(target, "/") {
		u, err := url.Parse(target)
		if err != nil {
			return err
		}
		nextPath := path.Clean(u.Path)
		if seen[nextPath] {
			return ErrLinkLoop
		}
		seen[nextPath] = true
		var next string
		if err := tx.Model(&model.CustomPage{}).Select("target_url").
			Where("path = ? AND id <> ?", nextPath, link.ID).Scan(&next).Error; err != nil {
			return err
		}
		target = next
	}
	return nil
}

func (r *PageRepository) Save(ctx context.Context, page *model.CustomPage) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if strings.HasPrefix(page.TargetURL, "/") {
			if err := checkLinkLoop(tx, page); err != nil {
				return err
			}
		}
		var old model.CustomPage
		if page.ID == 0 {
			if err := tx.Create(page).Error; err != nil {
				return err
			}
		} else {
			if err := r.byType(tx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&old, page.ID).Error; err != nil {
				return err
			}
			if err := tx.Model(page).Select("title", "path", "html", "target_url", "enabled").Updates(page).Error; err != nil {
				return err
			}
		}
		return syncPageImages(tx, old.HTML+old.TargetURL, page.HTML+page.TargetURL)
	})
}

func (r *PageRepository) SetEnabled(ctx context.Context, id uint, enabled bool) error {
	return pageChange(r.byType(r.db.WithContext(ctx)).Model(&model.CustomPage{}).Where("id = ?", id).Update("enabled", enabled))
}

func (r *PageRepository) Delete(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var old model.CustomPage
		if err := pageChange(r.byType(tx).Clauses(clause.Returning{}).Delete(&old, id)); err != nil {
			return err
		}
		return syncPageImages(tx, old.HTML+old.TargetURL, "")
	})
}

// 编辑或删除页面、链接后重算图片状态，其他页面和文章仍可共用这些图片。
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
	err := r.db.Raw("SELECT EXISTS (SELECT 1 FROM custom_pages WHERE strpos(html, ?) > 0 OR strpos(target_url, ?) > 0)", url, url).Scan(&exists).Error
	return exists, err
}
