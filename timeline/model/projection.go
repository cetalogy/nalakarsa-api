package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type ProfileProjection struct {
	ID          uuid.UUID      `json:"id" gorm:"type:uuid;primaryKey"`
	FullName    string         `json:"full_name" gorm:"not null"`
	FirstName   string         `json:"first_name" gorm:"not null"`
	LastName    string         `json:"last_name" gorm:"not null"`
	PrefixTitle string         `json:"prefix_title" gorm:"not null"`
	SuffixTitle string         `json:"suffix_title" gorm:"not null"`
	Role        string         `json:"role" gorm:"not null"`
	Affiliation string         `json:"affiliation" gorm:"not null"`
	Location    string         `json:"location" gorm:"not null"`
	AvatarURL   string         `json:"avatar_url" gorm:"not null"`
	DeletedAt   gorm.DeletedAt `json:"-"`
	Deleted     bool           `json:"deleted" gorm:"-"`
}

// Match the table and the soft-delete column read by publication preloads.
func (ProfileProjection) TableName() string { return "users" }

type FollowProjection struct {
	FollowerID  uuid.UUID `json:"follower_id" gorm:"type:uuid;primaryKey"`
	FollowingID uuid.UUID `json:"following_id" gorm:"type:uuid;primaryKey"`
	Following   bool      `json:"following" gorm:"-"`
}

func (FollowProjection) TableName() string { return "user_followers" }

type CommunityProjection struct {
	Kind       string    `json:"-" gorm:"type:text;primaryKey"`
	ID         uuid.UUID `json:"id" gorm:"type:uuid;primaryKey"`
	AuthorID   uuid.UUID `json:"author_id" gorm:"type:uuid;not null"`
	Title      string    `json:"title" gorm:"not null"`
	Summary    string    `json:"summary" gorm:"not null"`
	Category   string    `json:"category" gorm:"not null"`
	Status     string    `json:"status" gorm:"not null"`
	CreatedAt  time.Time `json:"created_at" gorm:"not null;autoCreateTime:false"`
	UpdatedAt  time.Time `json:"updated_at" gorm:"not null;autoUpdateTime:false"`
	Visibility string    `json:"visibility" gorm:"-"`
	Deleted    bool      `json:"deleted" gorm:"-"`
}

func (CommunityProjection) TableName() string { return "community_feed_items" }
