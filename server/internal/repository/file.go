package repository

import (
	"context"
	"errors"
	"net/url"
	"time"

	"flec_blog/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// FileRepository 文件仓储
type FileRepository struct {
	db *gorm.DB
}

// NewFileRepository 创建文件仓储
func NewFileRepository(db *gorm.DB) *FileRepository {
	return &FileRepository{db: db}
}

// ============ 基础CRUD ============

// Create 创建文件记录
func (r *FileRepository) Create(file *model.File) error {
	return r.db.Create(file).Error
}

func fileChange(result *gorm.DB) error {
	if result.Error == nil && result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

// Delete 软删除，仅将正常文件移入回收站。
func (r *FileRepository) Delete(ctx context.Context, id uint) error {
	return fileChange(r.db.WithContext(ctx).Delete(&model.File{}, id))
}

func (r *FileRepository) Restore(ctx context.Context, id uint) error {
	result := r.db.WithContext(ctx).Unscoped().Model(&model.File{}).
		Where("id = ? AND deleted_at IS NOT NULL", id).
		Updates(map[string]any{"deleted_at": nil, "restored_at": gorm.Expr("NOW()")})
	return fileChange(result)
}

func (r *FileRepository) PathInTrash(storageType, path string) (bool, error) {
	var reserved bool
	err := r.db.Raw(`SELECT EXISTS (SELECT 1 FROM files
		WHERE deleted_at IS NOT NULL AND file_path = ? AND (storage_type = ? OR storage_type = ''))`, path, storageType).Scan(&reserved).Error
	return reserved, err
}

// ============ 查询方法 ============

// 列表和清理任务使用相同的实时配置。缺少有效保留天数时暂停自动清理。
const trashRetention = `(SELECT value::integer * INTERVAL '24 hours' FROM settings
    WHERE "group" = 'upload' AND key = 'trash_retention_days' AND value ~ '^[1-9][0-9]{0,3}$')`

const expiredFile = "deleted_at <= NOW() - " + trashRetention

// List 获取文件列表
func (r *FileRepository) List(
	offset, limit int,
	keyword, fileType string,
	status *int,
	uploadType string,
	minSize, maxSize int64,
	startTime, endTime string,
	trash bool,
) ([]model.File, int64, error) {
	var files []model.File
	var total int64

	query := r.db.Model(&model.File{})
	if trash {
		query = query.Unscoped().Where("deleted_at IS NOT NULL")
	}

	if keyword != "" {
		query = query.Where("file_name LIKE ? OR original_name LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}
	switch fileType {
	case "image", "video", "audio", "archive", "apk", "document", "text", "other":
		query = query.Where(fileCategory+" = ?", fileType)
	case "":
	default:
		// 兼容原有按 MIME 类型前缀筛选的调用。
		query = query.Where("file_type LIKE ?", fileType+"%")
	}
	if status != nil {
		query = query.Where("status = ?", *status)
	}
	if uploadType != "" {
		query = query.Where("upload_type = ?", uploadType)
	}
	if minSize > 0 {
		query = query.Where("file_size >= ?", minSize)
	}
	if maxSize > 0 {
		query = query.Where("file_size <= ?", maxSize)
	}
	query = query.Scopes(dateRange("created_at", startTime, endTime))

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if trash {
		query = query.Select("files.*, deleted_at + " + trashRetention + " AS expires_at").Order("deleted_at DESC")
	} else {
		query = query.Order("created_at DESC")
	}
	err := query.Order("id DESC").
		Offset(offset).
		Limit(limit).
		Find(&files).Error

	if err != nil {
		return nil, 0, err
	}

	return files, total, nil
}

// 部分旧记录将 APK 记为 zip 或 octet-stream，优先识别原始文件名。
const fileCategory = `CASE
    WHEN lower(original_name) LIKE '%.apk' OR file_type = 'application/vnd.android.package-archive' THEN 'apk'
    WHEN lower(original_name) ~ '\.(zip|7z|rar|tar|gz|tgz|bz2|xz|zst)$' OR file_type IN
       ('application/zip','application/x-zip-compressed','application/x-rar-compressed','application/x-7z-compressed','application/x-compressed','application/x-tar','application/gzip','application/x-gzip','application/x-gtar','application/vnd.rar','application/x-bzip2','application/x-xz','application/zstd') THEN 'archive'
    WHEN file_type LIKE 'image/%' THEN 'image'
    WHEN file_type LIKE 'video/%' THEN 'video'
    WHEN file_type LIKE 'audio/%' THEN 'audio'
    WHEN file_type LIKE 'text/%' OR file_type IN ('application/json','application/yaml','application/x-yaml','application/xml') THEN 'text'
    WHEN file_type IN ('application/pdf','application/msword') OR file_type LIKE 'application/vnd.ms-%' OR file_type LIKE 'application/vnd.openxmlformats-%' THEN 'document'
    ELSE 'other' END`

func (r *FileRepository) UnusedIDs(ctx context.Context, imagesOnly bool) ([]uint, error) {
	var ids []uint
	query := r.db.WithContext(ctx).Model(&model.File{}).Where("status = 0")
	if imagesOnly {
		query = query.Where(fileCategory + " = 'image'")
	}
	err := query.Order("id").Pluck("id", &ids).Error
	return ids, err
}

// fileReferenced 复用同一事务和连接检查当前引用，兼容绝对地址与相对路径。
func fileReferenced(tx *gorm.DB, fileURL string) (bool, error) {
	if fileURL == "" {
		return false, errors.New("文件地址为空")
	}
	urls := []string{fileURL}
	if parsed, err := url.Parse(fileURL); err == nil && len(parsed.Path) > 1 {
		if parsed.Path != fileURL {
			urls = append(urls, parsed.Path)
		}
		if parsed.EscapedPath() != parsed.Path {
			urls = append(urls, parsed.EscapedPath())
		}
	}
	articles := NewArticleRepository(tx)
	checks := []func(string) (bool, error){
		articles.ExistsByCover, articles.ExistsByContentURL,
		NewFriendRepository(tx).ExistsByAvatarOrScreenshot,
		NewMomentRepository(tx).ExistsByContentURL,
		NewSettingRepository(tx).ExistsByFileURL,
		NewPageRepository(tx).ExistsByFileURL,
		NewThemeRepository(tx).ExistsByFileURL,
		NewUserRepository(tx).ExistsByAvatar,
		NewFeedbackRepository(tx).ExistsByAttachmentURL,
		NewCommentRepository(tx).ExistsByContentURL,
	}
	for _, reference := range urls {
		for _, check := range checks {
			if used, err := check(reference); err != nil || used {
				return used, err
			}
		}
	}
	return false, nil
}

// 旧记录可能共用同一个存储对象。其他回收站记录也必须能还原。
func fileShared(tx *gorm.DB, file model.File) (bool, error) {
	var shared bool
	err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM files WHERE id <> ? AND
		(file_url = NULLIF(?, '') OR (file_path = NULLIF(?, '') AND (storage_type = ? OR storage_type = '' OR ? = '')))
		FOR KEY SHARE NOWAIT)`, file.ID, file.FileURL, file.FilePath, file.StorageType, file.StorageType).Scan(&shared).Error
	return shared, err
}

// CleanUnused 逐条锁定候选项，与定时任务并发时跳过已处理的记录。
func (r *FileRepository) CleanUnused(ctx context.Context, id uint, before time.Time) (bool, error) {
	deleted := false
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var file model.File
		err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("status = 0").First(&file, id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		used, err := fileReferenced(tx, file.FileURL)
		if err != nil {
			return err
		}
		if used {
			return tx.Model(&file).Update("status", 1).Error
		}
		// 还原的旧文件重新获得与新上传文件相同的自动清理宽限期。
		if !file.CreatedAt.Before(before) || (file.RestoredAt != nil && !file.RestoredAt.Before(before)) {
			return nil
		}
		shared, err := fileShared(tx, file)
		if err != nil || shared {
			return err
		}
		deleted = true
		return tx.Delete(&file).Error
	})
	return deleted && err == nil, err
}

func (r *FileRepository) ExpiredIDs(ctx context.Context) ([]uint, error) {
	var ids []uint
	err := r.db.WithContext(ctx).Unscoped().Model(&model.File{}).
		Where(expiredFile).Order("deleted_at, id").Pluck("id", &ids).Error
	return ids, err
}

// Purge 锁定后再次检查回收站状态和过期时间，防止并发还原或修改保留天数后误删。
func (r *FileRepository) Purge(ctx context.Context, id uint, expiredOnly bool, remove func(model.File) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		query := tx.Unscoped().Where("deleted_at IS NOT NULL")
		if expiredOnly {
			query = query.Where(expiredFile)
		}
		var file model.File
		if err := query.Clauses(clause.Locking{Strength: "UPDATE"}).First(&file, id).Error; err != nil {
			return err
		}
		shared, err := fileShared(tx, file)
		if err != nil {
			return err
		}
		if !shared {
			if err := remove(file); err != nil {
				return err
			}
		}
		return tx.Unscoped().Delete(&file).Error
	})
}

// UpdateStatus 更新文件使用状态
func (r *FileRepository) UpdateStatus(url string, status int) error {
	return r.db.Model(&model.File{}).
		Where("file_url = ?", url).
		Update("status", status).Error
}
