package dto

import (
	"time"

	"flec_blog/internal/model"
)

type LotteryInput struct {
	Title       string     `json:"title" binding:"required,max=100"`
	Description string     `json:"description" binding:"max=4000"`
	Prize       string     `json:"prize" binding:"required,max=160"`
	WinnerCount int        `json:"winner_count" binding:"min=1,max=100"`
	IsPublish   bool       `json:"is_publish"`
	DrawAt      *time.Time `json:"draw_at"`
}

type LotteryQuery struct {
	Page          int    `form:"page,default=1" binding:"min=1,max=10000000"`
	Size          int    `form:"page_size,default=20" binding:"min=1,max=100"`
	Keyword       string `form:"keyword" binding:"max=100"`
	PublishedOnly bool   `form:"published_only"`
}

type LotterySummary struct {
	model.Lottery
	EntryCount int64 `json:"entry_count"`
}

type LotteryDetail struct {
	LotterySummary
	Joined  bool     `json:"joined"`
	Won     bool     `json:"won"`
	Closed  bool     `json:"closed"`
	Winners []string `json:"winners" gorm:"-"`
}

type LotteryEntry struct {
	UserID   *uint     `json:"user_id"`
	Nickname string    `json:"nickname"`
	JoinedAt time.Time `json:"joined_at"`
	IsWinner bool      `json:"is_winner"`
}
