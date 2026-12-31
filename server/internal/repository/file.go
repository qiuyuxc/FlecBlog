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

// Get 获取文件信息
func (r *FileRepository) Get(id uint) (*model.File, error) {
	var file model.File
	err := r.db.First(&file, id).Error
	if err != nil {
		return nil, err
	}
	return &file, nil
}

// Delete 删除文件记录
func (r *FileRepository) Delete(id uint) error {
	return r.db.Unscoped().Delete(&model.File{}, id).Error
}

// ============ 查询方法 ============

// List 获取文件列表
func (r *FileRepository) List(
	offset, limit int,
	keyword, fileType string,
	status *int,
	uploadType string,
	minSize, maxSize int64,
	startTime, endTime string,
) ([]model.File, int64, error) {
	var files []model.File
	var total int64

	query := r.db.Model(&model.File{})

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

	err := query.Order("created_at DESC").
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

// CleanUnused 逐条锁定候选项，与定时任务并发时跳过已处理的记录。存储删除失败时保留记录供重试。
func (r *FileRepository) CleanUnused(ctx context.Context, id uint, before time.Time, remove func(model.File) error) (bool, error) {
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
		if !file.CreatedAt.Before(before) {
			return nil
		}
		var shared bool
		if err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM files WHERE id <> ? AND
              (file_url = ? OR (storage_type = ? AND file_path = ?)))`, id, file.FileURL, file.StorageType, file.FilePath).Scan(&shared).Error; err != nil {
			return err
		}
		if shared {
			return nil
		}
		if err := remove(file); err != nil {
			return err
		}
		deleted = true
		return tx.Delete(&file).Error
	})
	return deleted && err == nil, err
}

// UpdateStatus 更新文件使用状态
func (r *FileRepository) UpdateStatus(url string, status int) error {
	return r.db.Model(&model.File{}).
		Where("file_url = ?", url).
		Update("status", status).Error
}
