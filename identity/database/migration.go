package database

import (
	_ "embed"
	"fmt"

	"nalakarsa/identity/model"

	"gorm.io/gorm"
)

//go:embed schema.sql
var schemaSQL string

//go:embed reference_data.sql
var referenceDataSQL string

func Migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(
		&model.User{},
		&model.RefreshToken{},
		&model.UserFollower{},
		&model.Topic{},
		&model.UserTopic{},
		&model.Institution{},
		&model.Organization{},
		&model.Expertise{},
		&model.Skill{},
		&model.UserSkill{},
		&model.Industry{},
		&model.KnowledgeField{},
	); err != nil {
		return fmt.Errorf("migrate identity tables: %w", err)
	}
	if err := db.Exec(schemaSQL).Error; err != nil {
		return fmt.Errorf("migrate identity constraints and outbox triggers: %w", err)
	}
	if err := db.Exec(referenceDataSQL).Error; err != nil {
		return fmt.Errorf("seed identity reference data: %w", err)
	}
	if err := SeedExpertise(db); err != nil {
		return fmt.Errorf("seed expertise: %w", err)
	}
	if err := SeedSkills(db); err != nil {
		return fmt.Errorf("seed skills: %w", err)
	}
	return nil
}
