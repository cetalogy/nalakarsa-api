package database

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"nalakarsa/internal/servicebus"
	"nalakarsa/timeline/model"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func Migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(
		&model.ProfileProjection{}, &model.FollowProjection{}, &model.CommunityProjection{},
		&model.Publication{}, &model.PublicationSave{}, &model.PublicationCollaborator{},
		&model.HomepageHero{}, &model.HomepageSection{}, &model.HomepageTestimonial{},
	); err != nil {
		return err
	}
	statements := []string{
		`CREATE INDEX IF NOT EXISTS idx_publications_feed_cursor ON publications (created_at DESC, id DESC) WHERE status = 'PUBLISHED'`,
		`CREATE INDEX IF NOT EXISTS idx_community_feed_cursor ON community_feed_items (created_at DESC, kind DESC, id DESC)`,
	}
	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			return err
		}
	}
	return nil
}

func ApplyEvent(tx *gorm.DB, event servicebus.Event) error {
	switch event.Kind {
	case "profile.changed.v1":
		var profile model.ProfileProjection
		if err := json.Unmarshal(event.Payload, &profile); err != nil {
			return err
		}
		if profile.ID == uuid.Nil {
			return errors.New("profile event is missing its ID")
		}
		if profile.Deleted {
			return tx.Unscoped().Delete(&profile, "id = ?", profile.ID).Error
		}
		return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&profile).Error

	case "follow.changed.v1":
		var follow model.FollowProjection
		if err := json.Unmarshal(event.Payload, &follow); err != nil {
			return err
		}
		if follow.FollowerID == uuid.Nil || follow.FollowingID == uuid.Nil {
			return errors.New("follow event is missing an ID")
		}
		if !follow.Following {
			return tx.Delete(&follow, "follower_id = ? AND following_id = ?", follow.FollowerID, follow.FollowingID).Error
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&follow).Error

	case "discussion.changed.v1", "project.changed.v1":
		var item model.CommunityProjection
		if err := json.Unmarshal(event.Payload, &item); err != nil {
			return err
		}
		if item.ID == uuid.Nil {
			return errors.New("community event is missing its ID")
		}
		item.Kind, _, _ = strings.Cut(event.Kind, ".")
		visibility := strings.ToLower(strings.TrimSpace(item.Visibility))
		if item.Deleted || (visibility != "" && visibility != "open" && visibility != "public") {
			return tx.Delete(&item, "kind = ? AND id = ?", item.Kind, item.ID).Error
		}
		if item.AuthorID == uuid.Nil || item.CreatedAt.IsZero() || item.UpdatedAt.IsZero() {
			return errors.New("community event is missing its author or timestamps")
		}
		return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&item).Error

	default:
		return fmt.Errorf("unsupported event kind %q", event.Kind)
	}
}
