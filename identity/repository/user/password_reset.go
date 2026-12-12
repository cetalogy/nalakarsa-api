package userrepository

import (
	"errors"
	"time"

	"nalakarsa/identity/model"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var errInvalidPasswordResetToken = errors.New("invalid or expired password reset token")

func (r *pgUserRepository) PasswordResetApply(userID uuid.UUID, tokenHash, passwordHash string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		// Take the same user lock as session creation and rotation before checking expiry.
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").
			Take(&model.User{}, "id = ?", userID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errInvalidPasswordResetToken
		}
		if err != nil {
			return err
		}
		result := tx.Model(&model.User{}).
			Where("id = ? AND password_reset_token_hash = ? AND password_reset_token_expires_at > ?", userID, tokenHash, time.Now()).
			Updates(map[string]any{
				"password_hash":                   passwordHash,
				"password_reset_token_hash":       "",
				"password_reset_token_expires_at": nil,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errInvalidPasswordResetToken
		}
		return tx.Where("user_id = ?", userID).Delete(&model.RefreshToken{}).Error
	})
}
