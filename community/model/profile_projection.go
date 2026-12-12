package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type ProfileProjection struct {
	ID          uuid.UUID      `json:"id" gorm:"type:uuid;primaryKey"`
	FullName    string         `json:"full_name" gorm:"not null;default:''"`
	FirstName   string         `json:"first_name" gorm:"not null;default:''"`
	LastName    string         `json:"last_name" gorm:"not null;default:''"`
	PrefixTitle string         `json:"prefix_title" gorm:"not null;default:''"`
	SuffixTitle string         `json:"suffix_title" gorm:"not null;default:''"`
	Role        string         `json:"role" gorm:"not null;default:''"`
	Affiliation string         `json:"affiliation" gorm:"not null;default:''"`
	Location    string         `json:"location" gorm:"not null;default:''"`
	AvatarURL   string         `json:"avatar_url" gorm:"not null;default:''"`
	Expertise   string         `json:"expertise" gorm:"not null;default:''"`
	Deleted     bool           `json:"deleted" gorm:"-"`
	CreatedAt   time.Time      `json:"-" gorm:"not null;default:CURRENT_TIMESTAMP"`
	DeletedAt   gorm.DeletedAt `json:"-" gorm:"index"`
	LastEventID int64          `json:"-" gorm:"not null;default:0"`
}

func (ProfileProjection) TableName() string { return "users" }
