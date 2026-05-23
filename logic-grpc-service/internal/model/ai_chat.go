package model

import "time"

type AIChatMessage struct {
	ID        int64     `json:"id" gorm:"primaryKey"`
	HRID      int64     `json:"hr_id" gorm:"index;not null"`
	Role      string    `json:"role" gorm:"size:32;not null"`
	Content   string    `json:"content" gorm:"type:text;not null"`
	CreatedAt time.Time `json:"created_at"`
}
