package model

import (
	identitymodel "nalakarsa/identity/model"
	"time"

	"github.com/google/uuid"
)

type GroupChat struct {
	ID              uuid.UUID         `gorm:"type:uuid;primaryKey;default:uuid_generate_v4()"`
	TopicID         *uuid.UUID        `gorm:"type:uuid;index"`
	ProjectID       *uuid.UUID        `gorm:"type:uuid;index"`
	Title           string            `gorm:"type:varchar(255);not null"`
	Description     string            `gorm:"type:text;default:'';not null"`
	Badge           string            `gorm:"type:varchar(50);default:'Grup Kolaborasi'"`
	LastMessage     *string           `gorm:"type:text"`
	LastMessageTime *time.Time        `gorm:"type:timestamptz"`
	CreatedAt       time.Time         `gorm:"not null;default:CURRENT_TIMESTAMP"`
	Topic           *Discussion       `gorm:"foreignKey:TopicID;references:ID;belongsTo:Discussion;constraint:OnDelete:SET NULL"`
	Project         *Project          `gorm:"foreignKey:ProjectID;constraint:OnDelete:SET NULL"`
	Members         []GroupChatMember `gorm:"foreignKey:GroupChatID;constraint:OnDelete:CASCADE"`
	Messages        []GroupMessage    `gorm:"foreignKey:GroupChatID;constraint:OnDelete:CASCADE"`
}
type GroupChatMember struct {
	ID          uuid.UUID          `gorm:"type:uuid;primaryKey;default:uuid_generate_v4()"`
	GroupChatID uuid.UUID          `gorm:"type:uuid;uniqueIndex:idx_group_chat_member,priority:1;index;not null"`
	UserID      uuid.UUID          `gorm:"type:uuid;uniqueIndex:idx_group_chat_member,priority:2;index;not null"`
	Role        string             `gorm:"type:varchar(50);default:'Mitra Kolaborasi'"`
	JoinedAt    time.Time          `gorm:"not null;default:CURRENT_TIMESTAMP"`
	User        identitymodel.User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE"`
}
type GroupMessage struct {
	ID                 uuid.UUID  `gorm:"type:uuid;primaryKey;default:uuid_generate_v4()"`
	GroupChatID        uuid.UUID  `gorm:"type:uuid;index;not null"`
	SenderID           *uuid.UUID `gorm:"type:uuid;index"` // NULL if system message
	ClientMessageID    string     `gorm:"type:varchar(120);index"`
	IsSystemMessage    bool       `gorm:"default:false;not null"`
	Content            string     `gorm:"type:text;not null"`
	AttachmentPath     string     `gorm:"type:text"`
	AttachmentName     string     `gorm:"type:varchar(255)"`
	AttachmentMimeType string     `gorm:"type:varchar(100)"`
	AttachmentSize     int64      `gorm:"default:0"`
	AttachmentType     string     `gorm:"type:varchar(20)"` // image or file

	CreatedAt time.Time           `gorm:"not null;default:CURRENT_TIMESTAMP"`
	Sender    *identitymodel.User `gorm:"foreignKey:SenderID;constraint:OnDelete:SET NULL"`
}
