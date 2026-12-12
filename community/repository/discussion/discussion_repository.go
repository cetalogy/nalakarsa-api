package discussionrepository

import (
	"errors"
	"strings"

	"nalakarsa/community/access"
	"nalakarsa/community/model"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type DiscussionRepository interface {
	Create(disc *model.Discussion) error
	GetByID(id uuid.UUID) (*model.Discussion, error)
	List(search, category, role, sort string, page, limit int, ownerID *uuid.UUID) ([]model.Discussion, int64, error)
	Update(id uuid.UUID, updates map[string]interface{}) error
	Delete(id uuid.UUID) error
	CreateReply(reply *model.DiscussionReply) error
	GetReplyByID(id uuid.UUID) (*model.DiscussionReply, error)
	DeleteReply(id, discussionID, actorID uuid.UUID) error
	ListReplies(discussionID uuid.UUID, page, limit int) ([]model.DiscussionReply, int64, error)
	CountReplies(discussionID uuid.UUID) (int64, error)
	CreateVote(vote *model.DiscussionVote) error
	DeleteVote(userID, discussionID uuid.UUID) error
	HasVoted(userID, discussionID uuid.UUID) (bool, error)
	CountVotes(discussionID uuid.UUID) (int64, error)
}

type pgDiscussionRepository struct {
	db *gorm.DB
}

func NewDiscussionRepository(db *gorm.DB) DiscussionRepository {
	return &pgDiscussionRepository{db: db}
}

func (r *pgDiscussionRepository) Create(disc *model.Discussion) error {
	return r.db.Create(disc).Error
}

func (r *pgDiscussionRepository) GetByID(id uuid.UUID) (*model.Discussion, error) {
	var disc model.Discussion
	err := r.db.Preload("User").
		Preload("Replies", func(db *gorm.DB) *gorm.DB {
			return db.Order("discussion_replies.created_at asc")
		}).
		Preload("Replies.User").
		Where("id = ?", id).First(&disc).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &disc, nil
}

func (r *pgDiscussionRepository) List(search, category, role, sort string, page, limit int, ownerID *uuid.UUID) ([]model.Discussion, int64, error) {
	var discussions []model.Discussion
	var total int64

	query := r.db.Model(&model.Discussion{}).Preload("User")

	if category != "" {
		query = query.Where("discussions.category = ?", category)
	}
	if ownerID != nil {
		query = query.Where("discussions.user_id = ?", *ownerID)
	} else {
		query = query.Where("lower(trim(discussions.visibility)) IN ('', 'open', 'public')")
	}

	if role != "" {
		query = query.Joins("INNER JOIN users ON users.id = discussions.user_id AND users.deleted_at IS NULL").
			Where("users.role = ?", role)
	}

	if search != "" {
		searchTerm := "%" + search + "%"
		query = query.Where("discussions.title ILIKE ? OR discussions.description ILIKE ?", searchTerm, searchTerm)
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	order := discussionOrder(sort) + ", discussions.created_at desc"
	offset := (page - 1) * limit
	err := query.Limit(limit).Offset(offset).Order(order).Find(&discussions).Error
	if err != nil {
		return nil, 0, err
	}

	return discussions, total, nil
}

func discussionOrder(sort string) string {
	switch strings.ToLower(strings.TrimSpace(sort)) {
	case "oldest":
		return "discussions.created_at asc"
	case "popular":
		return "discussions.upvote_count desc"
	default:
		return "discussions.created_at desc"
	}
}

func (r *pgDiscussionRepository) Update(id uuid.UUID, updates map[string]interface{}) error {
	result := r.db.Model(&model.Discussion{}).Where("id = ?", id).Updates(updates)
	if result.Error == nil && result.RowsAffected == 0 && len(updates) > 0 {
		return errors.New("discussion not found")
	}
	return result.Error
}

func (r *pgDiscussionRepository) Delete(id uuid.UUID) error {
	return r.db.Unscoped().Where("id = ?", id).Delete(&model.Discussion{}).Error
}

func (r *pgDiscussionRepository) CreateReply(reply *model.DiscussionReply) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := lockVisibleDiscussion(tx, reply.DiscussionID, reply.UserID); err != nil {
			return err
		}
		if err := tx.Create(reply).Error; err != nil {
			return err
		}
		return tx.Model(&model.Discussion{}).
			Where("id = ?", reply.DiscussionID).
			UpdateColumn("replies_count", gorm.Expr("replies_count + 1")).Error
	})
}

func (r *pgDiscussionRepository) GetReplyByID(id uuid.UUID) (*model.DiscussionReply, error) {
	var reply model.DiscussionReply
	err := r.db.Where("id = ?", id).First(&reply).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &reply, nil
}

func (r *pgDiscussionRepository) ListReplies(discussionID uuid.UUID, page, limit int) ([]model.DiscussionReply, int64, error) {
	var replies []model.DiscussionReply
	var total int64

	query := r.db.Model(&model.DiscussionReply{}).Where("discussion_id = ?", discussionID)
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * limit
	err := query.
		Preload("User").
		Order("discussion_replies.created_at asc").
		Limit(limit).Offset(offset).
		Find(&replies).Error
	return replies, total, err
}

func (r *pgDiscussionRepository) DeleteReply(id, discussionID, actorID uuid.UUID) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := lockVisibleDiscussion(tx, discussionID, actorID); err != nil {
			return err
		}
		result := tx.Unscoped().Where("id = ? AND discussion_id = ? AND deleted_at IS NULL", id, discussionID).
			Delete(&model.DiscussionReply{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errors.New("reply not found")
		}
		return tx.Model(&model.Discussion{}).
			Where("id = ? AND replies_count > 0", discussionID).
			UpdateColumn("replies_count", gorm.Expr("replies_count - 1")).Error
	})
}

func lockVisibleDiscussion(tx *gorm.DB, id, viewerID uuid.UUID) error {
	var discussion model.Discussion
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "user_id", "visibility").First(&discussion, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errors.New("discussion not found")
	}
	if err != nil {
		return err
	}
	if !communityaccess.Discussion(discussion.Visibility, discussion.UserID, &viewerID) {
		return errors.New("discussion not found")
	}
	return nil
}

func (r *pgDiscussionRepository) CountReplies(discussionID uuid.UUID) (int64, error) {
	var count int64
	err := r.db.Model(&model.Discussion{}).Select("replies_count").Where("id = ?", discussionID).Scan(&count).Error
	return count, err
}

func (r *pgDiscussionRepository) CreateVote(vote *model.DiscussionVote) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := lockVisibleDiscussion(tx, vote.DiscussionID, vote.UserID); err != nil {
			return err
		}
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(vote)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errors.New("already upvoted this discussion")
		}
		return tx.Model(&model.Discussion{}).
			Where("id = ?", vote.DiscussionID).
			UpdateColumn("upvote_count", gorm.Expr("upvote_count + 1")).Error
	})
}

func (r *pgDiscussionRepository) DeleteVote(userID, discussionID uuid.UUID) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := lockVisibleDiscussion(tx, discussionID, userID); err != nil {
			return err
		}
		res := tx.Unscoped().Where("user_id = ? AND discussion_id = ?", userID, discussionID).Delete(&model.DiscussionVote{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errors.New("upvote not found")
		}

		var voteCount int64
		if err := tx.Model(&model.DiscussionVote{}).
			Where("discussion_id = ?", discussionID).
			Count(&voteCount).Error; err != nil {
			return err
		}

		result := tx.Model(&model.Discussion{}).
			Where("id = ?", discussionID).
			UpdateColumn("upvote_count", voteCount)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}

func (r *pgDiscussionRepository) HasVoted(userID, discussionID uuid.UUID) (bool, error) {
	var count int64
	err := r.db.Model(&model.DiscussionVote{}).Where("user_id = ? AND discussion_id = ?", userID, discussionID).Count(&count).Error
	return count > 0, err
}

func (r *pgDiscussionRepository) CountVotes(discussionID uuid.UUID) (int64, error) {
	var count int64
	err := r.db.Model(&model.Discussion{}).Select("upvote_count").Where("id = ?", discussionID).Scan(&count).Error
	return count, err
}
