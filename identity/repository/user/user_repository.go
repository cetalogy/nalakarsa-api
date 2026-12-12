package userrepository

import (
	"errors"
	"net/url"
	"strings"
	"time"

	communitymodel "nalakarsa/community/model"
	identitymodel "nalakarsa/identity/model"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type UserRepository interface {
	Create(u *identitymodel.User) error
	GetByEmail(email string) (*identitymodel.User, error)
	GetByID(id uuid.UUID) (*identitymodel.User, error)
	SetEmailVerification(userID uuid.UUID, codeHash string, expiresAt time.Time) error
	MarkEmailVerified(userID uuid.UUID) error
	SetPasswordResetToken(userID uuid.UUID, tokenHash string, expiresAt time.Time) error
	PasswordResetApply(userID uuid.UUID, tokenHash, passwordHash string) error
	UpdateProfile(u *identitymodel.User) error
	UpdateAvatar(userID uuid.UUID, avatarURL string) error
	IncrementViewCount(userID uuid.UUID) error
	ListUsers(search, role string, page, limit int) ([]identitymodel.User, int64, error)
	CreateRefreshSession(rt *identitymodel.RefreshToken, passwordHash string, maxActive int) error
	RotateRefreshSession(previous string, next *identitymodel.RefreshToken) error
	GetRefreshToken(token string) (*identitymodel.RefreshToken, error)
	DeleteRefreshToken(token string) error
	CountDiscussions(userID uuid.UUID) (int64, error)
	ToggleFollow(followerID, followingID uuid.UUID) (bool, error)
	Follow(followerID, followingID uuid.UUID) error
	Unfollow(followerID, followingID uuid.UUID) error
	IsFollowing(followerID, followingID uuid.UUID) (bool, error)
	GetFollowers(userID uuid.UUID, page, limit int) ([]identitymodel.User, int64, error)
	GetFollowing(userID uuid.UUID, page, limit int) ([]identitymodel.User, int64, error)
	CountFollowers(userID uuid.UUID) (int64, error)
	CountFollowing(userID uuid.UUID) (int64, error)
	GetByIDOrIdentifier(identifier string) (*identitymodel.User, error)
}

type pgUserRepository struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) UserRepository {
	return &pgUserRepository{db: db}
}

func (r *pgUserRepository) Create(u *identitymodel.User) error {
	u.Email = strings.ToLower(strings.TrimSpace(u.Email))

	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(u).Error; err != nil {
			return err
		}
		return nil
	})
}

func (r *pgUserRepository) GetByEmail(email string) (*identitymodel.User, error) {
	var u identitymodel.User
	err := r.db.Where("email = ?", strings.ToLower(strings.TrimSpace(email))).First(&u).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &u, nil
}

func (r *pgUserRepository) GetByID(id uuid.UUID) (*identitymodel.User, error) {
	var u identitymodel.User
	err := r.db.Where("id = ?", id).First(&u).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &u, nil
}

func (r *pgUserRepository) SetEmailVerification(userID uuid.UUID, codeHash string, expiresAt time.Time) error {
	return r.db.Model(&identitymodel.User{}).Where("id = ?", userID).Updates(map[string]interface{}{
		"email_verification_code_hash":  codeHash,
		"email_verification_expires_at": expiresAt,
	}).Error
}

func (r *pgUserRepository) MarkEmailVerified(userID uuid.UUID) error {
	now := time.Now()
	return r.db.Model(&identitymodel.User{}).Where("id = ?", userID).Updates(map[string]interface{}{
		"email_verified_at":             now,
		"email_verification_code_hash":  "",
		"email_verification_expires_at": nil,
	}).Error
}

func (r *pgUserRepository) SetPasswordResetToken(userID uuid.UUID, tokenHash string, expiresAt time.Time) error {
	return r.db.Model(&identitymodel.User{}).Where("id = ?", userID).Updates(map[string]interface{}{
		"password_reset_token_hash":       tokenHash,
		"password_reset_token_expires_at": expiresAt,
	}).Error
}

func (r *pgUserRepository) GetByIDOrIdentifier(identifier string) (*identitymodel.User, error) {
	trimmed := strings.TrimSpace(identifier)
	if trimmed == "" {
		return nil, nil
	}
	if decoded, err := url.PathUnescape(trimmed); err == nil {
		trimmed = strings.TrimSpace(decoded)
	}

	trimmedClean := strings.TrimPrefix(trimmed, "user_")
	if uid, err := uuid.Parse(trimmedClean); err == nil {
		return r.GetByID(uid)
	}
	if strings.Contains(trimmed, "@") {
		return r.GetByEmail(trimmed)
	}
	var u identitymodel.User
	err := r.db.Where("LOWER(TRIM(full_name)) = LOWER(TRIM(?))", trimmedClean).First(&u).Error
	if err == nil {
		return &u, nil
	}

	// FE may use the formatted display name, including prefix and suffix title,
	// while the database stores those values in separate columns.
	displayName := "LOWER(TRIM(CONCAT_WS(' ', NULLIF(TRIM(prefix_title), ''), TRIM(full_name)) || CASE WHEN TRIM(suffix_title) <> '' THEN ', ' || TRIM(suffix_title) ELSE '' END))"
	err = r.db.Where(displayName+" = LOWER(TRIM(?))", trimmedClean).First(&u).Error
	if err == nil {
		return &u, nil
	}

	err = r.db.Where("LOWER(full_name) LIKE LOWER(?)", "%"+trimmedClean+"%").First(&u).Error
	if err == nil {
		return &u, nil
	}

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return nil, err
}

func (r *pgUserRepository) UpdateProfile(u *identitymodel.User) error {
	updates := map[string]interface{}{
		"first_name": u.FirstName, "middle_name": u.MiddleName, "last_name": u.LastName,
		"full_name": u.FullName, "prefix_title": u.PrefixTitle, "suffix_title": u.SuffixTitle,
		"affiliation": u.Affiliation, "location": u.Location, "expertise": u.Expertise,
		"industry": u.Industry, "mission": u.Mission, "bio": u.Bio, "avatar_url": u.AvatarURL,
	}
	return r.db.Model(&identitymodel.User{}).
		Where("id = ?", u.ID).
		Updates(updates).Error
}

func (r *pgUserRepository) UpdateAvatar(userID uuid.UUID, avatarURL string) error {
	return r.db.Model(&identitymodel.User{}).
		Where("id = ?", userID).
		Update("avatar_url", avatarURL).Error
}

func (r *pgUserRepository) IncrementViewCount(userID uuid.UUID) error {
	return r.db.Model(&identitymodel.User{}).
		Where("id = ?", userID).
		UpdateColumn("view_count", gorm.Expr("view_count + 1")).Error
}

func (r *pgUserRepository) ListUsers(search, role string, page, limit int) ([]identitymodel.User, int64, error) {
	var users []identitymodel.User
	var total int64

	query := r.db.Model(&identitymodel.User{})

	if role != "" {
		query = query.Where("role = ?", role)
	}

	if search != "" {
		searchTerm := "%" + search + "%"
		query = query.Where("full_name ILIKE ? OR affiliation ILIKE ? OR expertise ILIKE ?", searchTerm, searchTerm, searchTerm)
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * limit
	err := query.Limit(limit).Offset(offset).Order("users.created_at desc").Find(&users).Error
	if err != nil {
		return nil, 0, err
	}

	return users, total, nil
}

func (r *pgUserRepository) GetRefreshToken(token string) (*identitymodel.RefreshToken, error) {
	var rt identitymodel.RefreshToken
	err := r.db.Where("token = ?", token).First(&rt).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &rt, nil
}

func (r *pgUserRepository) DeleteRefreshToken(token string) error {
	return r.db.Where("token = ?", token).Delete(&identitymodel.RefreshToken{}).Error
}

func (r *pgUserRepository) CountDiscussions(userID uuid.UUID) (int64, error) {
	var count int64
	err := r.db.Model(&communitymodel.Discussion{}).Where("user_id = ?", userID).Count(&count).Error
	return count, err
}

func (r *pgUserRepository) ToggleFollow(followerID, followingID uuid.UUID) (bool, error) {
	var existing identitymodel.UserFollower
	err := r.db.Where("follower_id = ? AND following_id = ?", followerID, followingID).First(&existing).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			newFollow := identitymodel.UserFollower{
				FollowerID:  followerID,
				FollowingID: followingID,
			}
			if createErr := r.db.Create(&newFollow).Error; createErr != nil {
				return false, createErr
			}
			return true, nil
		}
		return false, err
	}
	if deleteErr := r.db.Where("follower_id = ? AND following_id = ?", followerID, followingID).Delete(&identitymodel.UserFollower{}).Error; deleteErr != nil {
		return false, deleteErr
	}
	return false, nil
}

func (r *pgUserRepository) Follow(followerID, followingID uuid.UUID) error {
	return r.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&identitymodel.UserFollower{
		FollowerID:  followerID,
		FollowingID: followingID,
	}).Error
}

func (r *pgUserRepository) Unfollow(followerID, followingID uuid.UUID) error {
	return r.db.Where("follower_id = ? AND following_id = ?", followerID, followingID).Delete(&identitymodel.UserFollower{}).Error
}

func (r *pgUserRepository) IsFollowing(followerID, followingID uuid.UUID) (bool, error) {
	var count int64
	err := r.db.Model(&identitymodel.UserFollower{}).
		Where("follower_id = ? AND following_id = ?", followerID, followingID).
		Count(&count).Error
	return count > 0, err
}

func (r *pgUserRepository) GetFollowers(userID uuid.UUID, page, limit int) ([]identitymodel.User, int64, error) {
	var users []identitymodel.User
	var total int64

	subQuery := r.db.Model(&identitymodel.UserFollower{}).Select("follower_id").Where("following_id = ?", userID)

	if err := r.db.Model(&identitymodel.User{}).Where("id IN (?)", subQuery).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * limit
	err := r.db.Model(&identitymodel.User{}).
		Joins("JOIN user_followers ON user_followers.follower_id = users.id").
		Where("user_followers.following_id = ?", userID).
		Order("user_followers.created_at desc").
		Limit(limit).Offset(offset).
		Find(&users).Error

	return users, total, err
}

func (r *pgUserRepository) GetFollowing(userID uuid.UUID, page, limit int) ([]identitymodel.User, int64, error) {
	var users []identitymodel.User
	var total int64

	subQuery := r.db.Model(&identitymodel.UserFollower{}).Select("following_id").Where("follower_id = ?", userID)

	if err := r.db.Model(&identitymodel.User{}).Where("id IN (?)", subQuery).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * limit
	err := r.db.Model(&identitymodel.User{}).
		Joins("JOIN user_followers ON user_followers.following_id = users.id").
		Where("user_followers.follower_id = ?", userID).
		Order("user_followers.created_at desc").
		Limit(limit).Offset(offset).
		Find(&users).Error

	return users, total, err
}

func (r *pgUserRepository) CountFollowers(userID uuid.UUID) (int64, error) {
	var count int64
	err := r.db.Model(&identitymodel.UserFollower{}).Where("following_id = ?", userID).Count(&count).Error
	return count, err
}

func (r *pgUserRepository) CountFollowing(userID uuid.UUID) (int64, error) {
	var count int64
	err := r.db.Model(&identitymodel.UserFollower{}).Where("follower_id = ?", userID).Count(&count).Error
	return count, err
}
