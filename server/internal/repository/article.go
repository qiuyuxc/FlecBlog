package repository

import (
	"context"

	"flec_blog/internal/dto"
	"flec_blog/internal/model"
	"flec_blog/pkg/utils"

	"gorm.io/gorm"
)

// ArticleRepository 文章仓储
type ArticleRepository struct {
	db *gorm.DB
}

// NewArticleRepository 创建文章仓储
func NewArticleRepository(db *gorm.DB) *ArticleRepository {
	return &ArticleRepository{db: db}
}

// ============ 查询方法 ============

// 站点地图和搜索引擎推送共用可见范围。
const indexableArticle = "is_publish AND access_password_hash = '' AND slug <> '' AND (publish_time IS NULL OR publish_time <= NOW())"

func (r *ArticleRepository) sitemapArticles(ctx context.Context) *gorm.DB {
	return r.db.WithContext(ctx).Model(&model.Article{}).Where(indexableArticle)
}

func (r *ArticleRepository) Sitemap(ctx context.Context) ([]dto.SitemapArticle, error) {
	var articles []dto.SitemapArticle
	err := r.sitemapArticles(ctx).
		Select("slug, COALESCE(update_time, publish_time, created_at) AS lastmod").
		Order("id").Find(&articles).Error
	return articles, err
}

// SitemapCollections 一次聚合所有非空分类、标签和月份，避免为每个标签查询文章数。
func (r *ArticleRepository) SitemapCollections(ctx context.Context) ([]dto.SitemapCollection, error) {
	articles := r.sitemapArticles(ctx).Select("id, category_id, publish_time, COALESCE(update_time, publish_time, created_at) AS lastmod")
	collections := make([]dto.SitemapCollection, 0)
	err := r.db.WithContext(ctx).Raw(`
		WITH visible AS (?)
		SELECT 'category' AS section, c.slug, GREATEST(c.updated_at, MAX(a.lastmod)) AS lastmod
		FROM visible a JOIN categories c ON c.id = a.category_id
		WHERE c.slug <> '' GROUP BY c.id
		UNION ALL
		SELECT 'tag', t.slug, GREATEST(t.updated_at, MAX(a.lastmod))
		FROM visible a JOIN article_tags atg ON atg.article_id = a.id JOIN tags t ON t.id = atg.tag_id
		WHERE t.slug <> '' GROUP BY t.id
		UNION ALL
		SELECT 'archive', TO_CHAR(publish_time AT TIME ZONE ?, 'YYYY/MM'), MAX(lastmod)
		FROM visible WHERE publish_time IS NOT NULL GROUP BY 2
		ORDER BY section, slug`, articles, utils.SiteLocation().String()).Scan(&collections).Error
	return collections, err
}

// ListForWeb 获取文章列表（前台）
func (r *ArticleRepository) ListForWeb(page, pageSize int, year, month, categorySlug, tagSlug string) ([]model.Article, int64, error) {
	var articles []model.Article
	var total int64

	query := r.db.Model(&model.Article{}).Where("is_publish = ?", true)

	// 与归档侧栏和站点地图使用相同的站点时区。
	if year != "" {
		tz := utils.SiteLocation().String()
		query = query.Where("EXTRACT(YEAR FROM publish_time AT TIME ZONE ?) = ?", tz, year)
		if month != "" {
			query = query.Where("EXTRACT(MONTH FROM publish_time AT TIME ZONE ?) = ?", tz, month)
		}
	}

	// 按分类筛选
	if categorySlug != "" {
		query = query.Joins("JOIN categories ON categories.id = articles.category_id").
			Where("categories.slug = ?", categorySlug)
	}

	// 按标签筛选
	if tagSlug != "" {
		query = query.Joins("JOIN article_tags ON article_tags.article_id = articles.id").
			Joins("JOIN tags ON tags.id = article_tags.tag_id").
			Where("tags.slug = ?", tagSlug).
			Distinct()
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 只有当 page 和 pageSize 都大于 0 时才应用分页
	if page > 0 && pageSize > 0 {
		offset := (page - 1) * pageSize
		query = query.Offset(offset).Limit(pageSize)
	}

	if err := query.Omit("Content", "AISummary").Order("is_top DESC, publish_time DESC, created_at DESC").
		Preload("Category").
		Preload("Tags").
		Find(&articles).Error; err != nil {
		return nil, 0, err
	}

	return articles, total, nil
}

// GetRandomSlug 随机返回一篇已发布文章的 slug
func (r *ArticleRepository) GetRandomSlug() (string, error) {
	var article model.Article
	err := r.db.Model(&model.Article{}).
		Where("is_publish = ?", true).
		Order("RANDOM()").
		Limit(1).
		Select("slug").
		First(&article).Error
	return article.Slug, err
}

// Search 搜索文章
func (r *ArticleRepository) Search(keyword string, offset, limit int) ([]model.Article, int64, error) {
	var articles []model.Article
	var total int64

	searchCondition := "is_publish = ? AND (title ILIKE ? OR (access_password_hash = '' AND content ILIKE ?))"
	searchKeyword := "%" + keyword + "%"

	if err := r.db.Model(&model.Article{}).
		Where(searchCondition, true, searchKeyword, searchKeyword).
		Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if err := r.db.Where(searchCondition, true, searchKeyword, searchKeyword).
		Order("is_top DESC, created_at DESC").
		Preload("Category").
		Preload("Tags").
		Offset(offset).
		Limit(limit).
		Find(&articles).Error; err != nil {
		return nil, 0, err
	}

	return articles, total, nil
}

// GetBySlug 通过slug获取文章
func (r *ArticleRepository) GetBySlug(slug string) (*model.Article, error) {
	var article model.Article
	if err := r.db.Preload("Category").
		Preload("Tags").
		Where("slug = ? AND is_publish = ?", slug, true).First(&article).Error; err != nil {
		return nil, err
	}
	return &article, nil
}

// GetPrevArticle 获取上一篇文章（发布时间更早，时间并列时取更小的 ID），不存在时返回 nil
func (r *ArticleRepository) GetPrevArticle(id uint, publishTime interface{}) (*model.Article, error) {
	var article model.Article
	result := r.db.Where("is_publish = ? AND (publish_time, id) < (?, ?)", true, publishTime, id).
		Order("publish_time DESC, id DESC").
		Limit(1).
		Find(&article)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, nil
	}
	return &article, nil
}

// GetNextArticle 获取下一篇文章（发布时间更晚，时间并列时取更大的 ID），不存在时返回 nil
func (r *ArticleRepository) GetNextArticle(id uint, publishTime interface{}) (*model.Article, error) {
	var article model.Article
	result := r.db.Where("is_publish = ? AND (publish_time, id) > (?, ?)", true, publishTime, id).
		Order("publish_time ASC, id ASC").
		Limit(1).
		Find(&article)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, nil
	}
	return &article, nil
}

// CountByCategory 统计分类下的文章数量
func (r *ArticleRepository) CountByCategory(categoryID uint, onlyPublished bool) (int64, error) {
	var count int64
	query := r.db.Model(&model.Article{}).Where("category_id = ?", categoryID)
	if onlyPublished {
		query = query.Where("is_publish = ?", true)
	}
	if err := query.Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// CountByTag 统计标签下的文章数量
func (r *ArticleRepository) CountByTag(tagID uint, onlyPublished bool) (int64, error) {
	var count int64
	query := r.db.Model(&model.Article{}).
		Joins("JOIN article_tags ON article_tags.article_id = articles.id").
		Where("article_tags.tag_id = ?", tagID)
	if onlyPublished {
		query = query.Where("articles.is_publish = ?", true)
	}
	if err := query.Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// ============ 基础CRUD ============

// List 获取文章列表
func (r *ArticleRepository) List(
	offset, limit int,
	keyword, location string,
	categoryID uint,
	tagIDs []uint,
	isPublish, isTop, isEssence, isOutdated *bool,
	startTime, endTime string,
) ([]model.Article, int64, error) {
	var articles []model.Article
	var total int64

	query := r.db.Model(&model.Article{})

	// 关键词搜索（标题或内容）
	if keyword != "" {
		searchKeyword := "%" + keyword + "%"
		query = query.Where("title ILIKE ? OR content ILIKE ?", searchKeyword, searchKeyword)
	}

	// 按发布地点筛选
	if location != "" {
		query = query.Where("location ILIKE ?", "%"+location+"%")
	}

	// 按分类筛选
	if categoryID > 0 {
		query = query.Where("category_id = ?", categoryID)
	}

	// 按标签筛选
	if len(tagIDs) > 0 {
		query = query.Joins("JOIN article_tags ON article_tags.article_id = articles.id").
			Where("article_tags.tag_id IN ?", tagIDs).
			Distinct()
	}

	// 按发布状态筛选
	if isPublish != nil {
		query = query.Where("is_publish = ?", *isPublish)
	}

	// 按置顶状态筛选
	if isTop != nil {
		query = query.Where("is_top = ?", *isTop)
	}

	// 按精选状态筛选
	if isEssence != nil {
		query = query.Where("is_essence = ?", *isEssence)
	}

	// 按过时状态筛选
	if isOutdated != nil {
		query = query.Where("is_outdated = ?", *isOutdated)
	}

	// 按发布时间范围筛选
	query = query.Scopes(dateRange("publish_time", startTime, endTime))

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if err := query.Order("is_publish ASC, publish_time DESC NULLS LAST, created_at DESC").
		Preload("Category").
		Preload("Tags").
		Offset(offset).
		Limit(limit).
		Find(&articles).Error; err != nil {
		return nil, 0, err
	}

	return articles, total, nil
}

// Get 通过ID获取文章
func (r *ArticleRepository) Get(id uint) (*model.Article, error) {
	var article model.Article
	if err := r.db.Preload("Category").
		Preload("Tags").
		First(&article, id).Error; err != nil {
		return nil, err
	}
	return &article, nil
}

// Create 创建文章
func (r *ArticleRepository) Create(article *model.Article, tagIDs []uint) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(article).Error; err != nil {
			return err
		}

		// 关联标签
		if len(tagIDs) > 0 {
			var tags []model.Tag
			if err := tx.Where("id IN ?", tagIDs).Find(&tags).Error; err != nil {
				return err
			}
			if err := tx.Model(article).Association("Tags").Replace(tags); err != nil {
				return err
			}
		}
		return queueArticleIndexing(tx, article)
	})
}

// Update 更新文章
func (r *ArticleRepository) Update(article *model.Article, tagIDs []uint, previousPasswordHash string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		// 并发修改密码时，旧的文章快照不能覆盖新密码。
		result := tx.Model(&model.Article{}).
			Where("id = ? AND access_password_hash = ?", article.ID, previousPasswordHash).
			Select("*").Omit("Category", "Tags", "id", "created_at").
			Updates(article)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}

		if tagIDs != nil {
			var tags []model.Tag
			if err := tx.Where("id IN ?", tagIDs).Find(&tags).Error; err != nil {
				return err
			}
			if err := tx.Model(article).Association("Tags").Replace(tags); err != nil {
				return err
			}
		}
		return queueArticleIndexing(tx, article)
	})
}

// UpdateForMcp 仅更新文章的标题与正文
func (r *ArticleRepository) UpdateForMcp(id uint, title, content *string) error {
	updates := map[string]interface{}{}
	if title != nil {
		updates["title"] = *title
	}
	if content != nil {
		updates["content"] = *content
	}
	if len(updates) == 0 {
		return nil
	}
	return r.db.Model(&model.Article{}).Where("id = ?", id).Updates(updates).Error
}

// Delete 删除文章
func (r *ArticleRepository) Delete(id uint) error {
	return r.db.Unscoped().Delete(&model.Article{}, id).Error
}

// ExistsByCover 检查是否有文章使用该封面
func (r *ArticleRepository) ExistsByCover(url string) (bool, error) {
	var count int64
	err := r.db.Model(&model.Article{}).Where("strpos(cover, ?) > 0", url).Count(&count).Error
	return count > 0, err
}

// ExistsByContentURL 检查是否有文章正文引用该文件
func (r *ArticleRepository) ExistsByContentURL(url string) (bool, error) {
	var count int64
	err := r.db.Model(&model.Article{}).Where("strpos(content, ?) > 0", url).Count(&count).Error
	return count > 0, err
}

// ============ 辅助方法 ============

// CheckSlugExists 检查slug是否已存在
func (r *ArticleRepository) CheckSlugExists(slug string) (bool, error) {
	var count int64
	err := r.db.Model(&model.Article{}).Where("slug = ?", slug).Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// IncrementViewCount 增加文章浏览数
func (r *ArticleRepository) IncrementViewCount(id uint) error {
	return r.db.Model(&model.Article{}).Where("id = ?", id).UpdateColumn("view_count", gorm.Expr("view_count + ?", 1)).Error
}
