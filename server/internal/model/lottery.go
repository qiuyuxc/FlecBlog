package model

import "time"

type Lottery struct {
	ID          uint       `json:"id" gorm:"primaryKey"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Prize       string     `json:"prize"`
	WinnerCount int        `json:"winner_count"`
	IsPublish   bool       `json:"is_publish"`
	DrawAt      *time.Time `json:"draw_at"`
	DrawnAt     *time.Time `json:"drawn_at"`
	CreatedAt   time.Time  `json:"created_at"`
}
