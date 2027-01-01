package repository

import (
	"context"
	"regexp"

	"flec_blog/internal/dto"
	"flec_blog/internal/model"

	"gorm.io/gorm"
)

// MomentRepository 动态仓储
type MomentRepository struct {
	db *gorm.DB
}

// NewMomentRepository 创建动态仓储
func NewMomentRepository(db *gorm.DB) *MomentRepository {
	return &MomentRepository{db: db}
}

// ============ 基础CRUD ============

// List 获取动态列表
func (r *MomentRepository) List(
	ctx context.Context,
	page, pageSize int,
	keyword, tags, location string,
	isPublish, hasImages, hasVideo, hasMusic, hasLink *bool,
	startTime, endTime string,
) ([]model.Moment, int64, error) {
	var moments []model.Moment
	var total int64

	query := r.db.WithContext(ctx).Model(&model.Moment{})

	// 关键词搜索
	if keyword != "" {
		pattern := `"text"\s*:\s*"[^"]*` + regexp.QuoteMeta(keyword) + `[^"]*"`
		query = query.Where("content::text ~* ?", pattern)
	}

	// 按标签筛选
	if tags != "" {
		pattern := `"tags"\s*:\s*"[^"]*` + regexp.QuoteMeta(tags) + `[^"]*"`
		query = query.Where("content::text ~* ?", pattern)
	}

	// 按发布地点筛选
	if location != "" {
		pattern := `"location"\s*:\s*"[^"]*` + regexp.QuoteMeta(location) + `[^"]*"`
		query = query.Where("content::text ~* ?", pattern)
	}

	// 按发布状态筛选
	if isPublish != nil {
		query = query.Where("is_publish = ?", *isPublish)
	}

	// 按是否有图片筛选
	if hasImages != nil {
		if *hasImages {
			query = query.Where("content::text ~* ?", `"images"\s*:\s*\[.+\]`)
		} else {
			query = query.Where(
				"content::text IS NULL OR content::text !~* ? OR content::text ~* ?",
				`"images"`,
				`"images"\s*:\s*(null|\[\s*\])`,
			)
		}
	}

	// 按是否有视频筛选
	if hasVideo != nil {
		if *hasVideo {
			query = query.Where("content::text ILIKE '%\"video\":%'")
		} else {
			query = query.Where("content::text NOT ILIKE '%\"video\":%' OR content::text ILIKE '%\"video\":{}%'")
		}
	}

	// 按是否有音乐筛选（包含音乐和音频）
	if hasMusic != nil {
		if *hasMusic {
			query = query.Where("(content::text ILIKE '%\"music\":%' AND content::text NOT ILIKE '%\"music\":{}%') OR (content::text ILIKE '%\"audio\":%' AND content::text NOT ILIKE '%\"audio\":{}%')")
		} else {
			query = query.Where("(content::text NOT ILIKE '%\"music\":%' OR content::text ILIKE '%\"music\":{}%') AND (content::text NOT ILIKE '%\"audio\":%' OR content::text ILIKE '%\"audio\":{}%')")
		}
	}

	// 按是否有链接筛选
	if hasLink != nil {
		if *hasLink {
			query = query.Where("content::text ILIKE '%\"link\":%'")
		} else {
			query = query.Where("content::text NOT ILIKE '%\"link\":%' OR content::text ILIKE '%\"link\":{}%'")
		}
	}

	// 按发布时间范围筛选
	query = query.Scopes(dateRange("publish_time", startTime, endTime))

	err := query.Count(&total).Error
	if err != nil {
		return nil, 0, err
	}

	// 同时发布的动态按 ID 倒序，保证翻页时顺序稳定。
	query = query.Order("COALESCE(publish_time, created_at) DESC, id DESC")

	// 分页处理
	if page > 0 && pageSize > 0 {
		offset := (page - 1) * pageSize
		query = query.Offset(offset).Limit(pageSize)
	}

	err = query.Find(&moments).Error
	if err != nil {
		return nil, 0, err
	}

	return moments, total, nil
}

// Get 获取动态详情
func (r *MomentRepository) Get(ctx context.Context, id uint) (*model.Moment, error) {
	var moment model.Moment
	err := r.db.WithContext(ctx).First(&moment, id).Error
	if err != nil {
		return nil, err
	}
	return &moment, nil
}

// Create 创建动态
func (r *MomentRepository) Create(ctx context.Context, moment *model.Moment) error {
	return r.db.WithContext(ctx).Create(moment).Error
}

// Update 更新动态
func (r *MomentRepository) Update(ctx context.Context, moment *model.Moment) error {
	return r.db.WithContext(ctx).Save(moment).Error
}

// ExistsByContentURL 检查是否有动态内容引用该文件
func (r *MomentRepository) ExistsByContentURL(url string) (bool, error) {
	var count int64
	err := r.db.Model(&model.Moment{}).Where("strpos(content::text, ?) > 0", url).Count(&count).Error
	return count > 0, err
}

// Delete 删除动态
func (r *MomentRepository) Delete(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).Delete(&model.Moment{}, id).Error
}

func (r *MomentRepository) Likes(ctx context.Context, ids []uint) ([]dto.MomentLike, error) {
	var likes []dto.MomentLike
	err := r.db.WithContext(ctx).Table("moment_likes AS l").
		Select("l.moment_id, l.user_id, u.nickname").
		Joins("JOIN users u ON u.id = l.user_id AND u.deleted_at IS NULL").
		Where("l.moment_id IN ?", ids).Order("l.created_at ASC").Scan(&likes).Error
	return likes, err
}

func (r *MomentRepository) SetLiked(ctx context.Context, momentID, userID uint, liked bool) error {
	db := r.db.WithContext(ctx)
	if !liked {
		return db.Exec("DELETE FROM moment_likes WHERE moment_id = ? AND user_id = ?", momentID, userID).Error
	}
	return db.Exec(`INSERT INTO moment_likes (moment_id, user_id)
		SELECT id, ? FROM moments WHERE id = ? AND is_publish
		ON CONFLICT DO NOTHING`, userID, momentID).Error
}
