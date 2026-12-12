package discussionservice

import (
	"errors"
	"net/url"
	"strings"

	"nalakarsa/community/access"
	communitymodel "nalakarsa/community/model"
	discussionrepository "nalakarsa/community/repository/discussion"
	identitymodel "nalakarsa/identity/model"
	"nalakarsa/internal/config"
	"nalakarsa/internal/dto"
	"nalakarsa/internal/utils"

	"github.com/google/uuid"
)

type DiscussionService interface {
	Create(userID uuid.UUID, req dto.CreateDiscussionRequest) (uuid.UUID, error)
	GetByID(id uuid.UUID, currentUserID *uuid.UUID) (*dto.DiscussionDetailResponse, error)
	List(search, category, role, sort string, page, limit int, currentUserID *uuid.UUID, ownerID *uuid.UUID) ([]dto.DiscussionResponse, int64, error)
	Update(userID uuid.UUID, id uuid.UUID, req dto.UpdateDiscussionRequest) error
	Delete(userID uuid.UUID, id uuid.UUID) error
	AddReply(userID uuid.UUID, discussionID uuid.UUID, req dto.CreateReplyRequest) (*dto.DiscussionReplyResponse, error)
	ListReplies(discussionID uuid.UUID, page, limit int, currentUserID *uuid.UUID) (*dto.DiscussionRepliesData, int64, error)
	DeleteReply(userID, discussionID, replyID uuid.UUID) error
	Vote(userID uuid.UUID, discussionID uuid.UUID) error
	Unvote(userID uuid.UUID, discussionID uuid.UUID) error
	MarkCollaboration(userID uuid.UUID, id uuid.UUID) error
}

type discussionService struct {
	discRepo discussionrepository.DiscussionRepository
	userRepo interface {
		GetByID(uuid.UUID) (*identitymodel.User, error)
	}
	cfg *config.Config
}

func NewDiscussionService(discRepo discussionrepository.DiscussionRepository, userRepo interface {
	GetByID(uuid.UUID) (*identitymodel.User, error)
}, cfg *config.Config) DiscussionService {
	return &discussionService{discRepo: discRepo, userRepo: userRepo, cfg: cfg}
}

func splitTags(value string) []string {
	result := make([]string, 0)
	for _, tag := range strings.Split(value, ",") {
		if tag = strings.TrimSpace(tag); tag != "" {
			result = append(result, tag)
		}
	}
	return result
}

func normalizeDiscussionVisibility(value string) (string, error) {
	visibility := strings.ToLower(strings.TrimSpace(value))
	if visibility == "" || visibility == "public" || visibility == "open" {
		return "open", nil
	}
	if visibility == "private" {
		return visibility, nil
	}
	return "", errors.New("visibility must be open or private")
}

func discussionVisibility(value string) string {
	visibility, err := normalizeDiscussionVisibility(value)
	if err != nil {
		return value
	}
	return visibility
}

func (s *discussionService) mediaURL(value string) string {
	return utils.NormalizeSupabaseStorageURL(value, s.cfg)
}

func discussionAvatarURL(user identitymodel.User) string {
	if avatar := strings.TrimSpace(user.AvatarURL); avatar != "" {
		return avatar
	}
	seed := user.FullName
	if strings.TrimSpace(seed) == "" {
		seed = user.ID.String()
	}
	return "https://api.dicebear.com/9.x/initials/svg?seed=" + url.QueryEscape(seed)
}

func (s *discussionService) Create(userID uuid.UUID, req dto.CreateDiscussionRequest) (uuid.UUID, error) {
	visibility, err := normalizeDiscussionVisibility(req.Visibility)
	if err != nil {
		return uuid.Nil, err
	}
	disc := &communitymodel.Discussion{
		UserID:         userID,
		Title:          req.Title,
		Description:    req.GetDescription(),
		Background:     req.Background,
		Objective:      req.Objective,
		ExpectedOutput: req.ExpectedOutput,
		MediaURL:       req.GetMediaURL(),
		TopicID:        req.TopicID,
		Category:       req.Category,
		Tags:           string(req.Tags),
		Status:         "open",
		Visibility:     visibility,
	}

	if err := s.discRepo.Create(disc); err != nil {
		return uuid.Nil, err
	}

	return disc.ID, nil
}

func (s *discussionService) GetByID(id uuid.UUID, currentUserID *uuid.UUID) (*dto.DiscussionDetailResponse, error) {
	disc, err := s.discRepo.GetByID(id)
	if err != nil {
		return nil, err
	}
	if disc == nil || !communityaccess.Discussion(disc.Visibility, disc.UserID, currentUserID) {
		return nil, errors.New("discussion not found")
	}

	replyCount, _ := s.discRepo.CountReplies(id)
	upvoteCount, _ := s.discRepo.CountVotes(id)

	hasUpvoted := false
	if currentUserID != nil {
		hasUpvoted, _ = s.discRepo.HasVoted(*currentUserID, id)
	}

	return &dto.DiscussionDetailResponse{
		ID:                     disc.ID,
		Title:                  disc.Title,
		Description:            disc.Description,
		Background:             disc.Background,
		Objective:              disc.Objective,
		ExpectedOutput:         disc.ExpectedOutput,
		MediaURL:               s.mediaURL(disc.MediaURL),
		TopicID:                disc.TopicID,
		Excerpt:                disc.Description,
		Category:               disc.Category,
		Tags:                   splitTags(disc.Tags),
		Status:                 disc.Status,
		Visibility:             discussionVisibility(disc.Visibility),
		IsInCollaboration:      disc.IsInCollaboration,
		IsInCollaborationSnake: disc.IsInCollaboration,
		HasActiveCollaboration: disc.IsInCollaboration,
		CollaborationStatus:    collaborationStatus(disc.IsInCollaboration),
		Replies:                replyCount,
		RepliesCount:           replyCount,
		UpvoteCount:            upvoteCount,
		HasUpvoted:             hasUpvoted,
		Time:                   disc.CreatedAt,
		CreatedAt:              disc.CreatedAt,
		UpdatedAt:              disc.UpdatedAt,
		AuthorID:               disc.UserID,
		Author:                 formatAuthorName(disc.User.PrefixTitle, disc.User.FullName, disc.User.SuffixTitle),
		PrefixTitle:            disc.User.PrefixTitle,
		SuffixTitle:            disc.User.SuffixTitle,
		Role:                   disc.User.Role,
		AvatarURL:              discussionAvatarURL(disc.User),
		AvatarUrl:              discussionAvatarURL(disc.User),
		SourceDiscussionID:     disc.SourceDiscussionID,
		Creator: dto.DiscussionCreator{
			ID:          disc.UserID,
			Email:       disc.User.Email,
			FullName:    formatAuthorName(disc.User.PrefixTitle, disc.User.FullName, disc.User.SuffixTitle),
			PrefixTitle: disc.User.PrefixTitle,
			SuffixTitle: disc.User.SuffixTitle,
			Role:        disc.User.Role,
			AvatarURL:   discussionAvatarURL(disc.User),
			AvatarUrl:   discussionAvatarURL(disc.User),
		},
		RepliesList: s.toDiscussionReplyResponses(disc.Replies),
	}, nil
}

func (s *discussionService) ListReplies(discussionID uuid.UUID, page, limit int, currentUserID *uuid.UUID) (*dto.DiscussionRepliesData, int64, error) {
	disc, err := s.discRepo.GetByID(discussionID)
	if err != nil {
		return nil, 0, err
	}
	if disc == nil || !communityaccess.Discussion(disc.Visibility, disc.UserID, currentUserID) {
		return nil, 0, errors.New("discussion not found")
	}

	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}

	replies, total, err := s.discRepo.ListReplies(discussionID, page, limit)
	if err != nil {
		return nil, 0, err
	}

	replyResponses := s.toDiscussionReplyResponses(replies)
	if replyResponses == nil {
		replyResponses = []dto.DiscussionReplyResponse{}
	}

	return &dto.DiscussionRepliesData{
		DiscussionID: disc.ID,
		TopicTitle:   disc.Title,
		TotalReplies: total,
		Replies:      replyResponses,
	}, total, nil
}

func (s *discussionService) List(search, category, role, sort string, page, limit int, currentUserID *uuid.UUID, ownerID *uuid.UUID) ([]dto.DiscussionResponse, int64, error) {
	discs, total, err := s.discRepo.List(search, category, role, sort, page, limit, ownerID)
	if err != nil {
		return nil, 0, err
	}

	res := make([]dto.DiscussionResponse, len(discs))
	for i, d := range discs {
		replyCount, _ := s.discRepo.CountReplies(d.ID)
		upvoteCount, _ := s.discRepo.CountVotes(d.ID)

		hasUpvoted := false
		if currentUserID != nil {
			hasUpvoted, _ = s.discRepo.HasVoted(*currentUserID, d.ID)
		}

		res[i] = dto.DiscussionResponse{
			ID:                     d.ID,
			Title:                  d.Title,
			Description:            d.Description,
			Background:             d.Background,
			Objective:              d.Objective,
			ExpectedOutput:         d.ExpectedOutput,
			MediaURL:               s.mediaURL(d.MediaURL),
			TopicID:                d.TopicID,
			Category:               d.Category,
			Tags:                   splitTags(d.Tags),
			Status:                 d.Status,
			Visibility:             discussionVisibility(d.Visibility),
			IsInCollaboration:      d.IsInCollaboration,
			IsInCollaborationSnake: d.IsInCollaboration,
			HasActiveCollaboration: d.IsInCollaboration,
			CollaborationStatus:    collaborationStatus(d.IsInCollaboration),
			Replies:                replyCount,
			RepliesCount:           replyCount,
			UpvoteCount:            upvoteCount,
			HasUpvoted:             hasUpvoted,
			Time:                   d.CreatedAt,
			CreatedAt:              d.CreatedAt,
			UpdatedAt:              d.UpdatedAt,
			AuthorID:               d.UserID,
			Author:                 formatAuthorName(d.User.PrefixTitle, d.User.FullName, d.User.SuffixTitle),
			PrefixTitle:            d.User.PrefixTitle,
			SuffixTitle:            d.User.SuffixTitle,
			Role:                   d.User.Role,
			AvatarURL:              discussionAvatarURL(d.User),
			AvatarUrl:              discussionAvatarURL(d.User),
			SourceDiscussionID:     d.SourceDiscussionID,
			Creator: dto.DiscussionCreator{
				ID:          d.UserID,
				Email:       d.User.Email,
				FullName:    formatAuthorName(d.User.PrefixTitle, d.User.FullName, d.User.SuffixTitle),
				PrefixTitle: d.User.PrefixTitle,
				SuffixTitle: d.User.SuffixTitle,
				Role:        d.User.Role,
				AvatarURL:   discussionAvatarURL(d.User),
				AvatarUrl:   discussionAvatarURL(d.User),
			},
		}
	}

	return res, total, nil
}

func (s *discussionService) Update(userID uuid.UUID, id uuid.UUID, req dto.UpdateDiscussionRequest) error {
	disc, err := s.discRepo.GetByID(id)
	if err != nil {
		return err
	}
	if disc == nil {
		return errors.New("discussion not found")
	}
	if disc.UserID != userID {
		return errors.New("unauthorized to update this discussion")
	}

	updates := make(map[string]interface{})
	if strings.TrimSpace(req.Title) != "" {
		updates["title"] = req.Title
	}
	if desc := req.GetDescription(); desc != "" {
		updates["description"] = desc
	}
	if strings.TrimSpace(req.Category) != "" {
		updates["category"] = req.Category
	}
	if req.Tags != nil {
		updates["tags"] = string(*req.Tags)
	}
	if strings.TrimSpace(req.Visibility) != "" {
		visibility, visibilityErr := normalizeDiscussionVisibility(req.Visibility)
		if visibilityErr != nil {
			return visibilityErr
		}
		updates["visibility"] = visibility
	}
	if req.Background != "" {
		updates["background"] = req.Background
	}
	if req.Objective != "" {
		updates["objective"] = req.Objective
	}
	if req.ExpectedOutput != "" {
		updates["expected_output"] = req.ExpectedOutput
	}
	if mediaURL := req.GetMediaURL(); mediaURL != "" {
		updates["media_url"] = mediaURL
	}
	if req.TopicID != nil {
		updates["topic_id"] = req.TopicID
	}

	if req.Status != "" {
		updates["status"] = req.Status
	}

	return s.discRepo.Update(id, updates)
}

func (s *discussionService) Delete(userID uuid.UUID, id uuid.UUID) error {
	disc, err := s.discRepo.GetByID(id)
	if err != nil {
		return err
	}
	if disc == nil {
		return errors.New("discussion not found")
	}
	if disc.UserID != userID {
		return errors.New("unauthorized to delete this discussion")
	}

	return s.discRepo.Delete(id)
}

func (s *discussionService) AddReply(userID uuid.UUID, discussionID uuid.UUID, req dto.CreateReplyRequest) (*dto.DiscussionReplyResponse, error) {
	disc, err := s.discRepo.GetByID(discussionID)
	if err != nil {
		return nil, err
	}
	if disc == nil || !communityaccess.Discussion(disc.Visibility, disc.UserID, &userID) {
		return nil, errors.New("discussion not found")
	}

	if req.ParentID != nil {
		parent, err := s.discRepo.GetReplyByID(*req.ParentID)
		if err != nil {
			return nil, err
		}
		if parent == nil || parent.DiscussionID != discussionID {
			return nil, errors.New("reply not found")
		}
	}

	reply := &communitymodel.DiscussionReply{
		DiscussionID: discussionID,
		UserID:       userID,
		ParentID:     req.ParentID,
		Content:      req.Content,
	}

	if err := s.discRepo.CreateReply(reply); err != nil {
		return nil, err
	}
	u, _ := s.userRepo.GetByID(userID)
	if u == nil {
		u = &identitymodel.User{ID: userID}
	}

	return &dto.DiscussionReplyResponse{
		ID:        reply.ID,
		Content:   reply.Content,
		ParentID:  reply.ParentID,
		CreatedAt: reply.CreatedAt,
		Creator: dto.DiscussionCreator{
			ID:          u.ID,
			FullName:    formatAuthorName(u.PrefixTitle, u.FullName, u.SuffixTitle),
			PrefixTitle: u.PrefixTitle,
			SuffixTitle: u.SuffixTitle,
			Role:        u.Role,
			AvatarURL:   discussionAvatarURL(*u),
			AvatarUrl:   discussionAvatarURL(*u),
		},
	}, nil
}

func (s *discussionService) DeleteReply(userID, discussionID, replyID uuid.UUID) error {
	reply, err := s.discRepo.GetReplyByID(replyID)
	if err != nil {
		return err
	}
	if reply == nil || reply.DiscussionID != discussionID {
		return errors.New("reply not found")
	}
	disc, err := s.discRepo.GetByID(reply.DiscussionID)
	if err != nil {
		return err
	}
	if disc == nil || !communityaccess.Discussion(disc.Visibility, disc.UserID, &userID) {
		return errors.New("reply not found")
	}
	if reply.UserID != userID && disc.UserID != userID {
		return errors.New("unauthorized to delete this reply")
	}

	return s.discRepo.DeleteReply(replyID, discussionID, userID)
}

func (s *discussionService) toDiscussionReplyResponse(r communitymodel.DiscussionReply) dto.DiscussionReplyResponse {
	return dto.DiscussionReplyResponse{
		ID:        r.ID,
		Content:   r.Content,
		ParentID:  r.ParentID,
		CreatedAt: r.CreatedAt,
		Creator: dto.DiscussionCreator{
			ID:          r.UserID,
			Email:       r.User.Email,
			FullName:    formatAuthorName(r.User.PrefixTitle, r.User.FullName, r.User.SuffixTitle),
			PrefixTitle: r.User.PrefixTitle,
			SuffixTitle: r.User.SuffixTitle,
			Role:        r.User.Role,
			AvatarURL:   discussionAvatarURL(r.User),
			AvatarUrl:   discussionAvatarURL(r.User),
		},
	}
}

func formatAuthorName(prefix, fullName, suffix string) string {
	name := strings.TrimSpace(fullName)
	prefix = strings.TrimSpace(prefix)
	suffix = strings.TrimSpace(suffix)
	if prefix != "" && !strings.HasPrefix(strings.ToLower(name), strings.ToLower(prefix)) {
		name = prefix + " " + name
	}
	if suffix != "" && !strings.HasSuffix(strings.ToLower(name), strings.ToLower(suffix)) {
		name += ", " + suffix
	}
	return name
}

func collaborationStatus(active bool) string {
	if active {
		return "active"
	}
	return "none"
}

func (s *discussionService) toDiscussionReplyResponses(replies []communitymodel.DiscussionReply) []dto.DiscussionReplyResponse {
	if len(replies) == 0 {
		return []dto.DiscussionReplyResponse{}
	}
	res := make([]dto.DiscussionReplyResponse, len(replies))
	for i, r := range replies {
		res[i] = s.toDiscussionReplyResponse(r)
	}
	return res
}

func (s *discussionService) Vote(userID uuid.UUID, discussionID uuid.UUID) error {
	disc, err := s.discRepo.GetByID(discussionID)
	if err != nil {
		return err
	}
	if disc == nil || !communityaccess.Discussion(disc.Visibility, disc.UserID, &userID) {
		return errors.New("discussion not found")
	}
	hasVoted, err := s.discRepo.HasVoted(userID, discussionID)
	if err != nil {
		return err
	}
	if hasVoted {
		return errors.New("already upvoted this discussion")
	}

	vote := &communitymodel.DiscussionVote{
		UserID:       userID,
		DiscussionID: discussionID,
	}

	return s.discRepo.CreateVote(vote)
}

func (s *discussionService) Unvote(userID uuid.UUID, discussionID uuid.UUID) error {
	disc, err := s.discRepo.GetByID(discussionID)
	if err != nil {
		return err
	}
	if disc == nil || !communityaccess.Discussion(disc.Visibility, disc.UserID, &userID) {
		return errors.New("discussion not found")
	}

	hasVoted, err := s.discRepo.HasVoted(userID, discussionID)
	if err != nil {
		return err
	}
	if !hasVoted {
		return errors.New("upvote not found")
	}

	return s.discRepo.DeleteVote(userID, discussionID)
}

func (s *discussionService) MarkCollaboration(userID uuid.UUID, id uuid.UUID) error {
	disc, err := s.discRepo.GetByID(id)
	if err != nil {
		return err
	}
	if disc == nil {
		return errors.New("discussion not found")
	}

	if disc.UserID != userID {
		return errors.New("unauthorized to update this discussion")
	}
	return s.discRepo.Update(id, map[string]interface{}{"is_in_collaboration": true})
}
