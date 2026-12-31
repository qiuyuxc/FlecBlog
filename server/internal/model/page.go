package model

import "time"

type CustomPage struct {
	ID            uint      `json:"id"`
	Title         string    `json:"title"`
	Path          string    `json:"path"`
	HTML          string    `json:"html,omitempty"`
	TargetURL     string    `json:"target_url,omitempty"`
	RedirectCount int64     `json:"redirect_count"`
	Enabled       bool      `json:"enabled"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	Visitors      int64     `gorm:"->" json:"visitors"`
}
