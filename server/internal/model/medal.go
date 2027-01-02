package model

type Medal struct {
	ID        uint   `json:"id" gorm:"primaryKey"`
	Name      string `json:"name"`
	Icon      string `json:"icon"`
	Minutes   int    `json:"minutes"`
	IsEnabled bool   `json:"is_enabled"`
}

// UserMedal 从 user_medals 视图批量加载，用户资料接口只读。
type UserMedal struct {
	UserID uint `json:"-"`
	Medal  `gorm:"embedded"`
}
