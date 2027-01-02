package repository

import (
	"context"
	"time"

	"flec_blog/internal/model"

	"gorm.io/gorm"
)

// 与发布同事务登记。已关闭的渠道直接标记为处理完毕，未来发布的文章留到到期时判断。
func queueArticleIndexing(tx *gorm.DB, article *model.Article) error {
	if !article.IsPublish || article.IsProtected() {
		return nil
	}
	return tx.Exec(`INSERT INTO article_indexing (article_id, provider, next_attempt_at)
		SELECT a.id, split_part(s.key, '.', 1),
			CASE WHEN s.value = 'true' OR a.publish_time > NOW() THEN NOW() END
		FROM articles a CROSS JOIN settings s
		WHERE a.id = ? AND s."group" = 'indexing' AND s.key IN ('indexnow.enabled', 'baidu.enabled')
		ON CONFLICT DO NOTHING`, article.ID).Error
}

type IndexingTask struct {
	ArticleID     uint
	Provider      string
	Slug          string
	BlogURL       string
	Attempts      int
	NextAttemptAt *time.Time
}

// 领取时重读文章，撤回、改期或改过 slug 的文章以当前状态为准。先预留重试时间，
// 让并发发布和定时任务可以共用队列，发起外部请求时无需持有数据库锁。
func (r *ArticleRepository) ClaimIndexingTask(ctx context.Context) (*IndexingTask, error) {
	var task IndexingTask
	result := r.db.WithContext(ctx).Raw(`
		WITH due AS (
			SELECT q.article_id, q.provider, a.slug
			FROM article_indexing q JOIN articles a ON a.id = q.article_id
			WHERE q.next_attempt_at <= NOW() AND ` + indexableArticle + `
			ORDER BY q.next_attempt_at, q.article_id, q.provider
			LIMIT 1 FOR UPDATE OF q SKIP LOCKED
		)
		UPDATE article_indexing q SET attempts = q.attempts + 1,
			next_attempt_at = CASE q.attempts
				WHEN 0 THEN NOW() + INTERVAL '1 minute'
				WHEN 1 THEN NOW() + INTERVAL '5 minutes' END
		FROM due WHERE q.article_id = due.article_id AND q.provider = due.provider
		RETURNING q.article_id, q.provider, q.attempts, q.next_attempt_at, due.slug,
			(SELECT value FROM settings WHERE "group" = 'basic' AND key = 'blog_url') AS blog_url`).Scan(&task)
	if result.Error != nil || result.RowsAffected == 0 {
		return nil, result.Error
	}
	return &task, nil
}

func (r *ArticleRepository) FinishIndexingTask(ctx context.Context, task *IndexingTask) error {
	return r.db.WithContext(ctx).Exec(`UPDATE article_indexing SET next_attempt_at = NULL
		WHERE article_id = ? AND provider = ? AND attempts = ?`, task.ArticleID, task.Provider, task.Attempts).Error
}
