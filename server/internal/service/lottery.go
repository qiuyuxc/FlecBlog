package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"flec_blog/internal/dto"
	"flec_blog/internal/model"
	"flec_blog/internal/repository"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/i18n"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type LotteryService struct {
	db *gorm.DB
}

func NewLotteryService(db *gorm.DB) *LotteryService {
	return &LotteryService{db: db}
}

var (
	errLotteryClosed = errcode.InvalidParams.WithKey("lottery.closed").WithMsg("抽奖已截止")
	errLotteryEmpty  = errcode.InvalidParams.WithKey("lottery.noEntries").WithMsg("暂无可参与抽奖的用户")
	errLotteryTime   = errcode.InvalidParams.WithKey("lottery.future").WithMsg("开奖时间需要晚于当前时间")
)

const lotteryColumns = `l.*, (SELECT COUNT(*) FROM lottery_entries WHERE lottery_id = l.id) AS entry_count`

func (s *LotteryService) List(ctx context.Context, q dto.LotteryQuery) ([]dto.LotterySummary, int64, error) {
	query := s.db.WithContext(ctx).Table("lotteries l")
	if q.PublishedOnly {
		query = query.Where("l.is_publish")
	}
	if term := strings.TrimSpace(q.Keyword); term != "" {
		query = query.Where("strpos(lower(l.title), lower(?)) > 0", term)
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return nil, 0, err
	}
	var list []dto.LotterySummary
	err := query.Select(lotteryColumns).Order("l.id DESC").Offset((q.Page - 1) * q.Size).Limit(q.Size).Find(&list).Error
	return list, count, err
}

func (s *LotteryService) Detail(ctx context.Context, id, userID uint) (*dto.LotteryDetail, error) {
	db := s.db.WithContext(ctx)
	item := dto.LotteryDetail{Winners: []string{}}
	result := db.Raw(`SELECT `+lotteryColumns+`, e.id IS NOT NULL AS joined, COALESCE(e.is_winner, FALSE) AS won,
		(l.drawn_at IS NOT NULL OR COALESCE(l.draw_at <= NOW(), FALSE)) AS closed
		FROM lotteries l LEFT JOIN lottery_entries e ON e.lottery_id = l.id AND e.user_id = ?
		WHERE l.id = ? AND l.is_publish`, userID, id).Scan(&item)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, errcode.NotFound
	}
	if item.DrawnAt != nil {
		// 公共页面只公开中奖昵称，报名名单和用户 ID 仅供后台查看。
		err := db.Raw(`SELECT COALESCE(NULLIF(u.nickname, ''), ?) FROM lottery_entries e
			LEFT JOIN users u ON u.id = e.user_id AND u.deleted_at IS NULL
			WHERE e.lottery_id = ? AND e.is_winner ORDER BY e.id`, i18n.Text("common.anonymous"), id).Scan(&item.Winners).Error
		if err != nil {
			return nil, err
		}
	}
	return &item, nil
}

func (s *LotteryService) Entries(ctx context.Context, id uint, q dto.LotteryQuery) ([]dto.LotteryEntry, int64, error) {
	query := s.db.WithContext(ctx).Table("lottery_entries e").Where("e.lottery_id = ?", id)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []dto.LotteryEntry
	err := query.Joins("LEFT JOIN users u ON u.id = e.user_id AND u.deleted_at IS NULL").
		Select("e.user_id, u.nickname, e.joined_at, e.is_winner").Order("e.is_winner DESC, e.id").
		Offset((q.Page - 1) * q.Size).Limit(q.Size).Find(&list).Error
	return list, total, err
}

func (s *LotteryService) Save(ctx context.Context, id uint, input dto.LotteryInput) (uint, error) {
	item := model.Lottery{
		Title: strings.TrimSpace(input.Title), Prize: strings.TrimSpace(input.Prize),
		Description: strings.TrimSpace(input.Description), WinnerCount: input.WinnerCount,
		IsPublish: input.IsPublish, DrawAt: input.DrawAt,
	}
	if item.Title == "" || item.Prize == "" {
		return 0, errcode.InvalidParams
	}
	if item.IsPublish && item.DrawAt != nil && !item.DrawAt.After(time.Now()) {
		return 0, errLotteryTime
	}
	db := s.db.WithContext(ctx)
	if id == 0 {
		err := db.Create(&item).Error
		return item.ID, err
	}
	result := db.Model(&model.Lottery{}).Where("id = ? AND drawn_at IS NULL", id).
		Select("title", "description", "prize", "winner_count", "is_publish", "draw_at").Updates(&item)
	if result.Error == nil && result.RowsAffected == 0 {
		return 0, errLotteryClosed
	}
	return id, result.Error
}

func (s *LotteryService) Delete(ctx context.Context, id uint) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&model.Lottery{}, id).Error; err != nil {
			return err
		}
		return tx.Where("type = ? AND target_id = ?", model.TypeLotteryWon, id).Delete(&model.Notification{}).Error
	})
}

// 报名和开奖锁定同一行，等待锁的过程中到达截止时间也会停止报名。
func lockLottery(tx *gorm.DB, id uint) (*model.Lottery, error) {
	var item model.Lottery
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("is_publish").First(&item, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errcode.NotFound
	}
	return &item, err
}

func (s *LotteryService) Join(ctx context.Context, id, userID uint) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		item, err := lockLottery(tx, id)
		if err != nil {
			return err
		}
		if item.DrawnAt != nil || (item.DrawAt != nil && !time.Now().Before(*item.DrawAt)) {
			return errLotteryClosed
		}
		return tx.Exec(`INSERT INTO lottery_entries (lottery_id, user_id) VALUES (?, ?)
			ON CONFLICT (lottery_id, user_id) DO NOTHING`, id, userID).Error
	})
}

func (s *LotteryService) Draw(ctx context.Context, id uint, scheduled bool) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		item, err := lockLottery(tx, id)
		if err != nil {
			return err
		}
		if item.DrawnAt != nil {
			return nil
		}
		if scheduled && (item.DrawAt == nil || item.DrawAt.After(time.Now())) {
			return nil
		}
		// 每个账号只有一条报名记录。数据库为每条有效记录生成随机排序键，取前 N 条。
		var winners []uint
		err = tx.Raw(`WITH chosen AS (
			SELECT e.id FROM lottery_entries e JOIN users u ON u.id = e.user_id
			WHERE e.lottery_id = ? AND u.is_enabled AND u.deleted_at IS NULL AND u.role <> 'guest'
			ORDER BY gen_random_uuid() LIMIT ?
		) UPDATE lottery_entries e SET is_winner = TRUE FROM chosen
		WHERE e.id = chosen.id RETURNING e.user_id`, id, item.WinnerCount).Scan(&winners).Error
		if err != nil {
			return err
		}
		if len(winners) == 0 && !scheduled {
			return errLotteryEmpty
		}
		if err := tx.Model(item).Update("drawn_at", time.Now()).Error; err != nil {
			return err
		}
		notice := &model.Notification{
			Type: model.TypeLotteryWon, TargetID: &id,
			Title:   fmt.Sprintf(i18n.Text("notify.lottery.title"), item.Title),
			Content: fmt.Sprintf(i18n.Text("notify.lottery.content"), item.Prize),
			Link:    fmt.Sprintf("/lotteries/%d", id), Data: "{}",
		}
		return repository.NewNotificationRepository(tx).Create(ctx, notice, winners)
	})
}

func (s *LotteryService) DrawDue() error {
	ctx := context.Background()
	var ids []uint
	err := s.db.Model(&model.Lottery{}).Where("is_publish AND drawn_at IS NULL AND draw_at <= NOW()").
		Order("draw_at").Pluck("id", &ids).Error
	if err != nil {
		return err
	}
	var failures []error
	for _, id := range ids {
		if err := s.Draw(ctx, id, true); err != nil && !errors.Is(err, errcode.NotFound) {
			failures = append(failures, fmt.Errorf("抽奖 %d: %w", id, err))
		}
	}
	return errors.Join(failures...)
}
