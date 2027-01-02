package repository

import (
	"context"

	"flec_blog/internal/model"

	"gorm.io/gorm"
)

// CommentRepository 评论仓储
type CommentRepository struct {
	db *gorm.DB
}

// NewCommentRepository 创建评论仓储
func NewCommentRepository(db *gorm.DB) *CommentRepository {
	return &CommentRepository{db: db}
}

// ============ 查询方法 ============

// visibleComments 统一前台列表、回复、计数及站内信的可见条件。GORM 自动排除软删除记录。
func visibleComments(db *gorm.DB) *gorm.DB {
	return db.Model(&model.Comment{}).
		Where("comments.status = 1").
		Where("EXISTS (SELECT 1 FROM users u WHERE u.id = comments.user_id AND u.deleted_at IS NULL)").
		Where("comments.target_type <> 'moment' OR EXISTS (SELECT 1 FROM moments m WHERE m.id::text = comments.target_key AND m.is_publish)")
}

// 父评论不可见时保留回复正文，移除指向原作者的引用。
func commentDetails(db *gorm.DB) *gorm.DB {
	parent := visibleComments(db).Select("id, user_id")
	profile := func(q *gorm.DB) *gorm.DB {
		return q.Select("id, nickname, avatar, email, website, badge, role")
	}
	return visibleComments(db).
		Joins("LEFT JOIN (?) AS parent ON parent.id = comments.parent_id", parent).
		Select(`comments.id, comments.content, comments.user_id, comments.target_type, comments.target_key,
			comments.root_id, comments.status, comments.is_pinned, comments.location, comments.browser,
			comments.os, comments.created_at, parent.id AS parent_id, parent.user_id AS reply_to`).
		Preload("User", profile).Preload("User.Medals", func(q *gorm.DB) *gorm.DB {
		return q.Order("minutes")
	}).Preload("ReplyUser", profile)
}

func (r *CommentRepository) GetByTarget(ctx context.Context, targetType, targetKey string, page, pageSize int) ([]model.Comment, int64, error) {
	db := r.db.WithContext(ctx)
	// 根评论被撤回时，其他人的可见回复提升到列表中。恢复后自动重新归组。
	roots := visibleComments(db).Select("id").Where("target_type = ? AND target_key = ? AND root_id IS NULL", targetType, targetKey)
	query := commentDetails(db).Where("comments.target_type = ? AND comments.target_key = ?", targetType, targetKey).
		Where("comments.root_id IS NULL OR comments.root_id NOT IN (?)", roots)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if page > 0 && pageSize > 0 {
		query = query.Offset((page - 1) * pageSize).Limit(pageSize)
	}
	var comments []model.Comment
	err := query.Order("comments.is_pinned DESC, comments.created_at DESC, comments.id DESC").Find(&comments).Error
	return comments, total, err
}

func (r *CommentRepository) GetRepliesByRootIDs(ctx context.Context, rootIDs []uint) ([]model.Comment, error) {
	var replies []model.Comment
	err := commentDetails(r.db.WithContext(ctx)).Where("comments.root_id IN ?", rootIDs).
		Order("comments.is_pinned DESC, comments.created_at ASC, comments.id ASC").Find(&replies).Error
	return replies, err
}

func (r *CommentRepository) MomentPublished(ctx context.Context, id uint) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.Moment{}).Where("id = ? AND is_publish", id).Count(&count).Error
	return count > 0, err
}

// MomentComments 按动态批量加载，避免每条动态单独请求评论和作者信息。
func (r *CommentRepository) MomentComments(ctx context.Context, keys []string) ([]model.Comment, error) {
	var comments []model.Comment
	err := commentDetails(r.db.WithContext(ctx)).Where("comments.target_type = 'moment' AND comments.target_key IN ?", keys).
		Order("comments.is_pinned DESC, comments.created_at ASC, comments.id ASC").Find(&comments).Error
	return comments, err
}

func (r *CommentRepository) GetForWeb(ctx context.Context, id uint) (*model.Comment, error) {
	var comment model.Comment
	err := commentDetails(r.db.WithContext(ctx)).Where("comments.id = ?", id).Take(&comment).Error
	return &comment, err
}

// List 获取评论列表
func (r *CommentRepository) List(
	ctx context.Context,
	offset, limit int,
	keyword string,
	status *int,
	isDeleted, isSub *bool,
	startTime, endTime string,
) ([]model.Comment, int64, error) {
	var comments []model.Comment
	var total int64

	// 包含软删除的记录
	query := r.db.WithContext(ctx).Unscoped().Model(&model.Comment{})

	// 关键词搜索（评论内容）
	if keyword != "" {
		searchKeyword := "%" + keyword + "%"
		query = query.Where("content ILIKE ?", searchKeyword)
	}

	// 状态筛选
	if status != nil {
		query = query.Where("status = ?", *status)
	}

	// 删除状态筛选
	if isDeleted != nil {
		if *isDeleted {
			query = query.Where("deleted_at IS NOT NULL")
		} else {
			query = query.Where("deleted_at IS NULL")
		}
	}

	// 评论类型筛选（子评论/父评论）
	if isSub != nil {
		if *isSub {
			query = query.Where("parent_id IS NOT NULL")
		} else {
			query = query.Where("parent_id IS NULL")
		}
	}

	// 时间范围筛选
	query = query.Scopes(dateRange("created_at", startTime, endTime))

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	err := query.Order("created_at DESC").
		Preload("User", func(db *gorm.DB) *gorm.DB {
			return db.Unscoped().Select("id, email, nickname, avatar, badge, deleted_at")
		}).
		Offset(offset).
		Limit(limit).
		Find(&comments).Error

	return comments, total, err
}

// Get 获取评论详情（后台管理）
func (r *CommentRepository) Get(ctx context.Context, id uint) (*model.Comment, error) {
	var comment model.Comment
	err := r.db.WithContext(ctx).Unscoped().
		Preload("User", func(db *gorm.DB) *gorm.DB {
			return db.Unscoped().Select("id, email, nickname, avatar, badge, deleted_at")
		}).
		First(&comment, id).Error
	if err != nil {
		return nil, err
	}
	return &comment, nil
}

// ExistsByContentURL 检查是否有评论内容引用该文件（包含软删除评论，便于恢复后仍可展示）
func (r *CommentRepository) ExistsByContentURL(url string) (bool, error) {
	var count int64
	err := r.db.Unscoped().Model(&model.Comment{}).
		Where("strpos(content, ?) > 0", url).
		Count(&count).Error
	return count > 0, err
}

// Create 创建评论
func (r *CommentRepository) Create(ctx context.Context, comment *model.Comment) error {
	return r.db.WithContext(ctx).Create(comment).Error
}

// Update 更新评论
func (r *CommentRepository) Update(ctx context.Context, comment *model.Comment) error {
	result := r.db.WithContext(ctx).Model(comment).Update("content", comment.Content)
	if result.Error == nil && result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

// UpdateStatus 更新评论状态
func (r *CommentRepository) UpdateStatus(ctx context.Context, id uint, status int) error {
	return r.db.WithContext(ctx).
		Model(&model.Comment{}).
		Where("id = ?", id).
		Update("status", status).Error
}

// TogglePinned 切换评论置顶状态，返回影响行数
func (r *CommentRepository) TogglePinned(ctx context.Context, id uint) (int64, error) {
	result := r.db.WithContext(ctx).
		Model(&model.Comment{}).
		Where("id = ?", id).
		UpdateColumn("is_pinned", gorm.Expr("NOT is_pinned"))
	return result.RowsAffected, result.Error
}

// DeleteForWeb 软删除评论
func (r *CommentRepository) DeleteForWeb(ctx context.Context, id uint) error {
	// 只删除评论本身，子评论保留
	return r.db.WithContext(ctx).Delete(&model.Comment{}, id).Error
}

func (r *CommentRepository) Restore(ctx context.Context, id uint) error {
	result := r.db.WithContext(ctx).Unscoped().Model(&model.Comment{}).
		Where("id = ? AND deleted_at IS NOT NULL", id).Update("deleted_at", nil)
	if result.Error == nil && result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

// 解除级联外键，彻底删除评论或用户时保留其他人发表的内容。
func detachReplies(tx *gorm.DB, ids *gorm.DB) error {
	if err := tx.Unscoped().Model(&model.Comment{}).Where("parent_id IN (?)", ids).
		UpdateColumns(map[string]any{"parent_id": nil, "reply_to": nil}).Error; err != nil {
		return err
	}
	return tx.Unscoped().Model(&model.Comment{}).Where("root_id IN (?)", ids).UpdateColumn("root_id", nil).Error
}

func (r *CommentRepository) Delete(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ids := tx.Unscoped().Model(&model.Comment{}).Select("id").Where("id = ?", id)
		if err := detachReplies(tx, ids); err != nil {
			return err
		}
		return tx.Unscoped().Delete(&model.Comment{}, id).Error
	})
}

// CountByTargetKeys 批量获取多个目标的评论数
func (r *CommentRepository) CountByTargetKeys(ctx context.Context, targetType string, targetKeys []string) (map[string]int64, error) {
	if len(targetKeys) == 0 {
		return make(map[string]int64), nil
	}

	type CountResult struct {
		TargetKey string
		Count     int64
	}

	var results []CountResult
	err := visibleComments(r.db.WithContext(ctx)).
		Select("target_key, COUNT(*) as count").
		Where("target_type = ? AND target_key IN ?", targetType, targetKeys).
		Group("target_key").
		Scan(&results).Error

	if err != nil {
		return nil, err
	}

	// 构建映射表
	countMap := make(map[string]int64, len(targetKeys))
	for _, key := range targetKeys {
		countMap[key] = 0
	}
	for _, result := range results {
		countMap[result.TargetKey] = result.Count
	}

	return countMap, nil
}
