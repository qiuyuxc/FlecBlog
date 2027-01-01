package model

import "time"

// Announcement 站长发布的站内公告。
type Announcement struct {
	ID          uint       `json:"id" gorm:"primaryKey"`
	Title       string     `json:"title"`
	Content     string     `json:"content"`
	IsPublish   bool       `json:"is_publish"`
	PublishedAt *time.Time `json:"published_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}
