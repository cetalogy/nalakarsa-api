package userservice

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"

	communitymodel "nalakarsa/community/model"
	connectionrepository "nalakarsa/community/repository/connection"
	notificationrepository "nalakarsa/community/repository/notification"
	projectrepository "nalakarsa/community/repository/project"
	"nalakarsa/identity/contentfilter"
	identitymodel "nalakarsa/identity/model"
	userrepository "nalakarsa/identity/repository/user"
	"nalakarsa/internal/common/constant"
	"nalakarsa/internal/config"
	"nalakarsa/internal/dto"
	"nalakarsa/internal/utils"

	"github.com/google/uuid"
)

type UserService interface {
	GetProfile(userID uuid.UUID) (*dto.UserResponse, error)
	GetPublicProfile(userID uuid.UUID) (*dto.UserProfileStatsResponse, error)
	ResolveUser(identifier string) (*identitymodel.User, error)
	UpdateProfile(userID uuid.UUID, req dto.UpdateProfileRequest) error
	UpdateAvatar(userID uuid.UUID, avatarURL string) error
	ListUsers(search, role string, page, limit int) ([]dto.UserResponse, int64, error)
	GetMyProjects(userID uuid.UUID) (*dto.MyProjectsResponse, error)
	GetMyStats(userID uuid.UUID) (*dto.UserStatsResponse, error)
	GetUserStats(userID uuid.UUID) (*dto.UserStatsResponse, error)
	ToggleFollow(currentUserID, targetUserID uuid.UUID) (*dto.ToggleFollowResponse, error)
	Follow(currentUserID, targetUserID uuid.UUID) (*dto.ToggleFollowResponse, error)
	Unfollow(currentUserID, targetUserID uuid.UUID) (*dto.ToggleFollowResponse, error)
	GetFollowers(currentUserID *uuid.UUID, targetUserID uuid.UUID, page, limit int) ([]dto.FollowUserItemResponse, int64, error)
	GetFollowing(currentUserID *uuid.UUID, targetUserID uuid.UUID, page, limit int) ([]dto.FollowUserItemResponse, int64, error)
}

type userService struct {
	userRepo       userrepository.UserRepository
	projRepo       projectrepository.ProjectRepository
	notifRepo      notificationrepository.NotificationRepository
	communityStats func(uuid.UUID) (dto.ProfileStats, error)
	cfg            *config.Config
}

func NewUserService(
	userRepo userrepository.UserRepository,
	connRepo connectionrepository.ConnectionRepository,
	projRepo projectrepository.ProjectRepository,
	notifRepo notificationrepository.NotificationRepository,
	cfg *config.Config,
) UserService {
	return &userService{
		userRepo:  userRepo,
		projRepo:  projRepo,
		notifRepo: notifRepo,
		cfg:       cfg,
		communityStats: func(id uuid.UUID) (dto.ProfileStats, error) {
			connections, _ := connRepo.CountAccepted(id)
			projects, _ := projRepo.CountByOwner(id, "")
			discussions, _ := userRepo.CountDiscussions(id)
			return dto.ProfileStats{
				ConnectionCount: connections,
				ProjectCount:    projects,
				DiscussionCount: discussions,
			}, nil
		},
	}
}

func NewIdentityUserService(userRepo userrepository.UserRepository, cfg *config.Config, stats func(uuid.UUID) (dto.ProfileStats, error)) UserService {
	return &userService{userRepo: userRepo, cfg: cfg, communityStats: stats}
}

func (s *userService) ResolveUser(identifier string) (*identitymodel.User, error) {
	return s.userRepo.GetByIDOrIdentifier(identifier)
}

func (s *userService) avatarURL(userID uuid.UUID, raw string) string {
	if s.cfg == nil {
		return raw
	}
	trimmed := strings.TrimPrefix(strings.TrimSpace(raw), "/")
	if trimmed != "" {
		if strings.HasPrefix(trimmed, "users/") {
			return utils.NormalizeSupabasePublicURL(trimmed, s.cfg.SupabaseAssetBucket, s.cfg)
		}
		return utils.NormalizeSupabasePublicURL(raw, s.cfg.SupabaseStorageBucket, s.cfg)
	}

	// Older uploads can exist in Storage while users.avatar_url is empty.
	// Discover the newest avatar and persist it so subsequent reads are cheap.
	prefix := fmt.Sprintf("users/%s/avatars", userID)
	discoveredURL, err := utils.FindLatestPublicObjectURL(prefix, s.cfg.SupabaseAssetBucket, s.cfg)
	if err == nil && discoveredURL != "" {
		if updateErr := s.userRepo.UpdateAvatar(userID, discoveredURL); updateErr == nil {
			return discoveredURL
		}
	}
	return ""
}

func (s *userService) GetProfile(userID uuid.UUID) (*dto.UserResponse, error) {
	u, err := s.userRepo.GetByID(userID)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, errors.New("user not found")
	}

	return s.toUserResponse(u), nil
}

func (s *userService) GetPublicProfile(userID uuid.UUID) (*dto.UserProfileStatsResponse, error) {
	u, err := s.userRepo.GetByID(userID)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, errors.New("user not found")
	}
	_ = s.userRepo.IncrementViewCount(userID)
	// Reload after increment so the response immediately reflects the visit.
	if refreshed, refreshErr := s.userRepo.GetByID(userID); refreshErr == nil && refreshed != nil {
		u = refreshed
	}
	stats := s.getCommunityStats(userID)
	stats.ViewCount = int64(u.ViewCount)

	profile := s.toUserResponse(u)
	return &dto.UserProfileStatsResponse{
		UserResponse: *profile,
		Stats:        stats,
	}, nil
}

func (s *userService) UpdateProfile(userID uuid.UUID, req dto.UpdateProfileRequest) error {
	existingUser, err := s.userRepo.GetByID(userID)
	if err != nil {
		return err
	}
	if existingUser == nil {
		return errors.New("user not found")
	}

	firstName := updateValue(req.FirstName, existingUser.FirstName)
	lastName := updateValue(req.LastName, existingUser.LastName)
	middleNamePtr := existingUser.MiddleName
	if req.MiddleName != nil {
		middleName := strings.TrimSpace(*req.MiddleName)
		middleNamePtr = &middleName
	}
	fullName := updateValue(req.FullName, existingUser.FullName)
	if strings.TrimSpace(fullName) == "" {
		if middleNamePtr != nil && *middleNamePtr != "" {
			fullName = fmt.Sprintf("%s %s %s", firstName, *middleNamePtr, lastName)
		} else {
			fullName = fmt.Sprintf("%s %s", firstName, lastName)
		}
	}

	prefixTitle := updateValue(req.PrefixTitle, existingUser.PrefixTitle)
	suffixTitle := updateValue(req.SuffixTitle, existingUser.SuffixTitle)
	affiliationInput := firstValue(req.Affiliation, req.Institution, req.University)
	expertiseInput := firstValue(req.Expertise, req.Field)
	affiliation := updateValue(affiliationInput, existingUser.Affiliation)
	location := updateValue(req.Location, existingUser.Location)
	expertise := updateValue(expertiseInput, existingUser.Expertise)
	industry := updateValue(req.Industry, existingUser.Industry)
	mission := updateValue(req.Mission, existingUser.Mission)
	bio := updateValue(req.Bio, existingUser.Bio)
	avatarURL := updateValue(req.AvatarURL, existingUser.AvatarURL)
	values := []*string{req.FirstName, req.MiddleName, req.LastName, req.FullName, req.PrefixTitle, req.SuffixTitle, affiliationInput, req.Location, expertiseInput, req.Industry, req.Mission, req.Bio}
	for _, value := range values {
		if value != nil {
			if err := contentfilter.Validate(*value); err != nil {
				return err
			}
		}
	}

	u := &identitymodel.User{
		ID:          userID,
		FirstName:   firstName,
		MiddleName:  middleNamePtr,
		LastName:    lastName,
		FullName:    fullName,
		PrefixTitle: prefixTitle,
		SuffixTitle: suffixTitle,
		Affiliation: affiliation,
		Location:    location,
		Expertise:   expertise,
		Industry:    industry,
		Mission:     mission,
		Bio:         bio,
		AvatarURL:   avatarURL,
	}

	return s.userRepo.UpdateProfile(u)
}

func updateValue(value *string, current string) string {
	if value == nil {
		return current
	}
	return strings.TrimSpace(*value)
}

func firstValue(values ...*string) *string {
	for _, value := range values {
		if value != nil {
			return value
		}
	}
	return nil
}

func (s *userService) UpdateAvatar(userID uuid.UUID, avatarURL string) error {
	return s.userRepo.UpdateAvatar(userID, avatarURL)
}

func (s *userService) ListUsers(search, role string, page, limit int) ([]dto.UserResponse, int64, error) {
	users, total, err := s.userRepo.ListUsers(search, role, page, limit)
	if err != nil {
		return nil, 0, err
	}

	res := make([]dto.UserResponse, len(users))
	for i, u := range users {
		res[i] = *s.toUserResponse(&u)
	}

	return res, total, nil
}

func (s *userService) GetMyProjects(userID uuid.UUID) (*dto.MyProjectsResponse, error) {
	if s.projRepo == nil {
		return nil, errors.New("user projects are unavailable")
	}
	projects, err := s.projRepo.ListByUser(userID)
	if err != nil {
		return nil, err
	}

	res := make([]dto.ProjectResponse, len(projects))
	for i, p := range projects {
		projRes := toProjectResponse(p)
		if projRes.Initiator.ID == uuid.Nil {
			owner, err := s.userRepo.GetByID(p.OwnerID)
			if err == nil && owner != nil {
				projRes.Initiator = dto.ProjectInitiatorResponse{ID: owner.ID, FullName: owner.FullName, Email: owner.Email, Role: owner.Role, AvatarURL: owner.AvatarURL}
				projRes.InitiatorName = owner.FullName
			}
		}
		res[i] = projRes
	}

	return &dto.MyProjectsResponse{
		Projects: res,
		Total:    int64(len(res)),
	}, nil
}

func (s *userService) GetMyStats(userID uuid.UUID) (*dto.UserStatsResponse, error) {
	return s.getStats(userID)
}

func (s *userService) GetUserStats(userID uuid.UUID) (*dto.UserStatsResponse, error) {
	return s.getStats(userID)
}

func (s *userService) getStats(userID uuid.UUID) (*dto.UserStatsResponse, error) {
	u, err := s.userRepo.GetByID(userID)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, errors.New("user not found")
	}

	stats := s.getCommunityStats(userID)
	followersCount, _ := s.userRepo.CountFollowers(userID)
	followingCount, _ := s.userRepo.CountFollowing(userID)

	return &dto.UserStatsResponse{
		ConnectionCount: stats.ConnectionCount,
		FollowersCount:  followersCount,
		FollowingCount:  followingCount,
		ProjectCount:    stats.ProjectCount,
		DiscussionCount: stats.DiscussionCount,
		ViewCount:       int64(u.ViewCount),
	}, nil
}

func (s *userService) getCommunityStats(userID uuid.UUID) dto.ProfileStats {
	stats, err := s.communityStats(userID)
	if err != nil {
		log.Printf("Community user stats unavailable: %v", err)
		return dto.ProfileStats{}
	}
	return stats
}

func (s *userService) ToggleFollow(currentUserID, targetUserID uuid.UUID) (*dto.ToggleFollowResponse, error) {
	if currentUserID == targetUserID {
		return nil, errors.New("cannot follow yourself")
	}

	targetUser, err := s.userRepo.GetByID(targetUserID)
	if err != nil {
		return nil, err
	}
	if targetUser == nil {
		return nil, errors.New("target user not found")
	}

	isFollowing, err := s.userRepo.ToggleFollow(currentUserID, targetUserID)
	if err != nil {
		return nil, err
	}

	message := "User followed successfully"
	if !isFollowing {
		message = "User unfollowed successfully"
	} else if s.notifRepo != nil {
		follower, _ := s.userRepo.GetByID(currentUserID)
		followerName := "Someone"
		if follower != nil && follower.FullName != "" {
			followerName = follower.FullName
		}

		notifPayload, _ := json.Marshal(map[string]interface{}{
			"title":   "New Follower",
			"message": fmt.Sprintf("%s is now following you", followerName),
		})

		notif := communitymodel.Notification{
			UserID:       targetUserID, // Sent to the user being followed
			Type:         constant.TypeFollow,
			ActorID:      &currentUserID, // Follower
			ResourceType: constant.ResourceUser,
			ResourceID:   &currentUserID,
			Payload:      string(notifPayload),
		}
		_ = s.notifRepo.Create(&notif)
	}

	return &dto.ToggleFollowResponse{
		Message:      message,
		IsFollowing:  isFollowing,
		TargetUserID: targetUserID,
	}, nil
}

func (s *userService) Follow(currentUserID, targetUserID uuid.UUID) (*dto.ToggleFollowResponse, error) {
	if currentUserID == targetUserID {
		return nil, errors.New("cannot follow yourself")
	}
	targetUser, err := s.userRepo.GetByID(targetUserID)
	if err != nil {
		return nil, err
	}
	if targetUser == nil {
		return nil, errors.New("target user not found")
	}
	isFollowing, err := s.userRepo.IsFollowing(currentUserID, targetUserID)
	if err != nil {
		return nil, err
	}
	if !isFollowing {
		if err := s.userRepo.Follow(currentUserID, targetUserID); err != nil {
			return nil, err
		}
		s.notifyNewFollower(currentUserID, targetUserID)
	}
	return &dto.ToggleFollowResponse{Message: "User followed successfully", IsFollowing: true, TargetUserID: targetUserID}, nil
}

func (s *userService) Unfollow(currentUserID, targetUserID uuid.UUID) (*dto.ToggleFollowResponse, error) {
	if currentUserID == targetUserID {
		return nil, errors.New("cannot unfollow yourself")
	}
	targetUser, err := s.userRepo.GetByID(targetUserID)
	if err != nil {
		return nil, err
	}
	if targetUser == nil {
		return nil, errors.New("target user not found")
	}
	if err := s.userRepo.Unfollow(currentUserID, targetUserID); err != nil {
		return nil, err
	}
	return &dto.ToggleFollowResponse{Message: "User unfollowed successfully", IsFollowing: false, TargetUserID: targetUserID}, nil
}

func (s *userService) notifyNewFollower(currentUserID, targetUserID uuid.UUID) {
	if s.notifRepo == nil {
		return
	}
	follower, _ := s.userRepo.GetByID(currentUserID)
	followerName := "Someone"
	if follower != nil && follower.FullName != "" {
		followerName = follower.FullName
	}
	notifPayload, _ := json.Marshal(map[string]interface{}{
		"title": "New Follower", "message": fmt.Sprintf("%s is now following you", followerName),
	})
	notif := communitymodel.Notification{
		UserID: targetUserID, Type: constant.TypeFollow, ActorID: &currentUserID,
		ResourceType: constant.ResourceUser, ResourceID: &currentUserID, Payload: string(notifPayload),
	}
	_ = s.notifRepo.Create(&notif)
}

func (s *userService) GetFollowers(currentUserID *uuid.UUID, targetUserID uuid.UUID, page, limit int) ([]dto.FollowUserItemResponse, int64, error) {
	targetUser, err := s.userRepo.GetByID(targetUserID)
	if err != nil {
		return nil, 0, err
	}
	if targetUser == nil {
		return nil, 0, errors.New("user not found")
	}

	users, total, err := s.userRepo.GetFollowers(targetUserID, page, limit)
	if err != nil {
		return nil, 0, err
	}

	res := make([]dto.FollowUserItemResponse, len(users))
	for i, u := range users {
		isFollowing := false
		if currentUserID != nil && *currentUserID != u.ID {
			isFollowing, _ = s.userRepo.IsFollowing(*currentUserID, u.ID)
		}
		res[i] = dto.FollowUserItemResponse{
			ID:          u.ID,
			FullName:    u.FullName,
			Role:        u.Role,
			Affiliation: u.Affiliation,
			AvatarURL:   s.avatarURL(u.ID, u.AvatarURL),
			AvatarUrl:   s.avatarURL(u.ID, u.AvatarURL),
			IsFollowing: isFollowing,
		}
	}

	return res, total, nil
}

func (s *userService) GetFollowing(currentUserID *uuid.UUID, targetUserID uuid.UUID, page, limit int) ([]dto.FollowUserItemResponse, int64, error) {
	targetUser, err := s.userRepo.GetByID(targetUserID)
	if err != nil {
		return nil, 0, err
	}
	if targetUser == nil {
		return nil, 0, errors.New("user not found")
	}

	users, total, err := s.userRepo.GetFollowing(targetUserID, page, limit)
	if err != nil {
		return nil, 0, err
	}

	res := make([]dto.FollowUserItemResponse, len(users))
	for i, u := range users {
		isFollowing := false
		if currentUserID != nil && *currentUserID != u.ID {
			isFollowing, _ = s.userRepo.IsFollowing(*currentUserID, u.ID)
		}
		res[i] = dto.FollowUserItemResponse{
			ID:          u.ID,
			FullName:    u.FullName,
			Role:        u.Role,
			Affiliation: u.Affiliation,
			AvatarURL:   s.avatarURL(u.ID, u.AvatarURL),
			AvatarUrl:   s.avatarURL(u.ID, u.AvatarURL),
			IsFollowing: isFollowing,
		}
	}

	return res, total, nil
}

func (s *userService) toUserResponse(u *identitymodel.User) *dto.UserResponse {
	middleName := ""
	if u.MiddleName != nil {
		middleName = *u.MiddleName
	}
	onboardingStatus := "email_verification_pending"
	if u.EmailVerifiedAt != nil {
		onboardingStatus = "completed"
	}
	avatarURL := s.avatarURL(u.ID, u.AvatarURL)
	return &dto.UserResponse{
		ID:                  u.ID,
		Email:               u.Email,
		Role:                u.Role,
		CreatedAt:           u.CreatedAt,
		FirstName:           u.FirstName,
		MiddleName:          &middleName,
		LastName:            u.LastName,
		FullName:            u.FullName,
		PrefixTitle:         u.PrefixTitle,
		SuffixTitle:         u.SuffixTitle,
		Affiliation:         u.Affiliation,
		Location:            u.Location,
		Expertise:           u.Expertise,
		Industry:            u.Industry,
		Bio:                 u.Bio,
		AvatarURL:           avatarURL,
		AvatarUrl:           avatarURL,
		Mission:             u.Mission,
		EmailVerified:       u.EmailVerifiedAt != nil,
		ViewCount:           int64(u.ViewCount),
		OnboardingStatus:    onboardingStatus,
		OnboardingCompleted: onboardingStatus == "completed",
	}
}

func toProjectResponse(p communitymodel.Project) dto.ProjectResponse {
	members := make([]dto.ProjectMemberResponse, 0, len(p.Members))
	for _, member := range p.Members {
		members = append(members, dto.ProjectMemberResponse{ID: member.ID, UserID: member.UserID, FullName: member.User.FullName, Role: member.Role, Status: member.Status, JoinedAt: member.JoinedAt, AvatarURL: member.User.AvatarURL, Contribution: member.Contribution, IsOwner: member.UserID == p.OwnerID})
	}
	initiator := dto.ProjectInitiatorResponse{ID: p.Owner.ID, FullName: p.Owner.FullName, Email: p.Owner.Email, Role: p.Owner.Role, AvatarURL: p.Owner.AvatarURL}
	return dto.ProjectResponse{
		ID:                 p.ID,
		Title:              p.Title,
		Description:        p.Description,
		Category:           p.Category,
		Status:             p.Status,
		Needs:              p.Needs,
		FundingStatus:      p.FundingStatus,
		Location:           p.Location,
		Deadline:           p.Deadline,
		Progress:           p.Progress,
		CreatedAt:          p.CreatedAt,
		Background:         p.Background,
		Objective:          p.Objective,
		ExpectedOutput:     p.ExpectedOutput,
		CoverURL:           p.CoverURL,
		Visibility:         p.Visibility,
		Initiator:          initiator,
		InitiatorName:      p.Owner.FullName,
		InitiatorID:        p.OwnerID,
		SourceDiscussionID: p.SourceDiscussionID,
		Members:            members,
		MemberCount:        len(members),
	}
}
