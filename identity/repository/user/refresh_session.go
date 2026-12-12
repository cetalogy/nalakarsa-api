package userrepository

import (
	"errors"
	"time"

	"nalakarsa/identity/model"
	"nalakarsa/internal/common/constant"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *pgUserRepository) CreateRefreshSession(rt *model.RefreshToken, passwordHash string, maxActive int) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		currentHash, err := lockSessionUser(tx, rt.UserID)
		if err != nil {
			return err
		}
		if currentHash != passwordHash {
			return errors.New("invalid email or password")
		}
		if maxActive > 0 {
			oldSessions := tx.Model(&model.RefreshToken{}).Select("id").
				Where("user_id = ? AND expires_at > ?", rt.UserID, time.Now()).
				Order("created_at DESC, id DESC").Offset(maxActive - 1)
			if err := tx.Where("id IN (?)", oldSessions).Delete(&model.RefreshToken{}).Error; err != nil {
				return err
			}
		}
		return tx.Create(rt).Error
	})
}

func (r *pgUserRepository) RotateRefreshSession(previous string, next *model.RefreshToken) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if _, err := lockSessionUser(tx, next.UserID); err != nil {
			return err
		}
		now := time.Now()
		result := tx.Model(&model.RefreshToken{}).
			Where("token = ? AND user_id = ? AND expires_at > ?", previous, next.UserID, now).
			Updates(map[string]any{
				"token":       next.Token,
				"device_info": next.DeviceInfo,
				"user_agent":  next.UserAgent,
				"ip_address":  next.IPAddress,
				"expires_at":  next.ExpiresAt,
				"created_at":  now,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("invalid or expired refresh token")
		}
		return nil
	})
}

// The user lock serializes issuing and rotating sessions with account updates.
func lockSessionUser(tx *gorm.DB, userID uuid.UUID) (string, error) {
	var user model.User
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("password_hash").
		Where("id = ? AND status = ? AND email_verified_at IS NOT NULL", userID, constant.StatusActive).
		Take(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", errors.New("account is inactive or email is not verified")
	}
	return user.PasswordHash, err
}
