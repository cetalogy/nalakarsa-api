package projectservice

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"nalakarsa/internal/common/constant"
	"nalakarsa/internal/dto"
	"nalakarsa/internal/model"
	discussionrepository "nalakarsa/internal/repository/discussion"
	notificationrepository "nalakarsa/internal/repository/notification"
	projectrepository "nalakarsa/internal/repository/project"
	userrepository "nalakarsa/internal/repository/user"

	"github.com/google/uuid"
)

type ProjectService interface {
	Create(userID uuid.UUID, req dto.CreateProjectRequest) (uuid.UUID, error)
	CreateFromDiscussion(userID uuid.UUID, discussionID uuid.UUID) (uuid.UUID, error)
	GetByID(id uuid.UUID) (*dto.ProjectDetailResponse, error)
	List(search, status, category string, page, limit int) ([]dto.ProjectResponse, int64, error)
	Update(userID uuid.UUID, id uuid.UUID, req dto.UpdateProjectRequest) error
	Delete(userID uuid.UUID, id uuid.UUID) error
	Apply(userID uuid.UUID, projectID uuid.UUID, req dto.ApplyProjectRequest) (uuid.UUID, error)
	ListApplications(userID uuid.UUID, projectID uuid.UUID) ([]dto.ProjectApplicationResponse, error)
	UpdateApplicationStatus(userID uuid.UUID, projectID uuid.UUID, appID uuid.UUID, req dto.UpdateApplicationStatusRequest) error
	ListMembers(projectID uuid.UUID) ([]dto.ProjectMemberResponse, error)
	CreateMilestone(userID uuid.UUID, projectID uuid.UUID, req dto.CreateMilestoneRequest) (uuid.UUID, error)
	UpdateMilestone(userID uuid.UUID, projectID uuid.UUID, milestoneID uuid.UUID, req dto.UpdateMilestoneRequest) error
	SubmitCollabRequest(applicantID uuid.UUID, req dto.SubmitCollaborationRequest) (*dto.CollaborationRequestItemResponse, error)
	ListCollabRequests(userID uuid.UUID) ([]dto.CollaborationRequestItemResponse, error)
	ApproveCollabRequest(requestID, initiatorID uuid.UUID, input dto.ApproveCollaborationRequest) (*dto.ApproveCollaborationResponse, error)
	RejectCollabRequest(requestID, initiatorID uuid.UUID, reason string) (*dto.RejectCollaborationResponse, error)
	WithdrawCollabRequest(requestID, applicantID uuid.UUID) error
	InviteFromDiscussion(userID uuid.UUID, req dto.InviteCollaborationRequest) (*dto.ProjectDetailResponse, error)
	AddProjectMembers(userID, projectID uuid.UUID, req dto.AddProjectMemberRequest) error
}

type projectService struct {
	projRepo  projectrepository.ProjectRepository
	userRepo  userrepository.UserRepository
	discRepo  discussionrepository.DiscussionRepository
	notifRepo notificationrepository.NotificationRepository
}

func NewProjectService(
	projRepo projectrepository.ProjectRepository,
	userRepo userrepository.UserRepository,
	discRepo discussionrepository.DiscussionRepository,
	notifRepo notificationrepository.NotificationRepository,
) ProjectService {
	return &projectService{
		projRepo:  projRepo,
		userRepo:  userRepo,
		discRepo:  discRepo,
		notifRepo: notifRepo,
	}
}

func (s *projectService) Create(userID uuid.UUID, req dto.CreateProjectRequest) (uuid.UUID, error) {
	p := &model.Project{
		OwnerID:       userID,
		Title:         req.Title,
		Description:   req.Description,
		Category:      req.Category,
		Status:        constant.ProjectStatusDraft,
		Needs:         req.Needs,
		FundingStatus: req.FundingStatus,
		Location:      req.Location,
		Deadline:      req.Deadline,
		Progress:      0,
	}

	if err := s.projRepo.Create(p); err != nil {
		return uuid.Nil, err
	}

	return p.ID, nil
}

func (s *projectService) CreateFromDiscussion(userID uuid.UUID, discussionID uuid.UUID) (uuid.UUID, error) {
	disc, err := s.discRepo.GetByID(discussionID)
	if err != nil {
		return uuid.Nil, err
	}
	if disc == nil {
		return uuid.Nil, errors.New("discussion not found")
	}

	p := &model.Project{
		OwnerID:            userID,
		Title:              disc.Title,
		Description:        disc.Description,
		Category:           disc.Category,
		Status:             constant.ProjectStatusDraft,
		Needs:              "Praktisi", // Default or map it somehow
		FundingStatus:      "Belum Ada",
		Location:           "Remote",
		Progress:           0,
		SourceDiscussionID: &discussionID,
	}

	if err := s.projRepo.Create(p); err != nil {
		return uuid.Nil, err
	}

	return p.ID, nil
}

func (s *projectService) InviteFromDiscussion(userID uuid.UUID, req dto.InviteCollaborationRequest) (*dto.ProjectDetailResponse, error) {
	disc, err := s.discRepo.GetByID(req.DiscussionID)
	if err != nil {
		return nil, err
	}
	if disc == nil {
		return nil, errors.New("discussion not found")
	}
	if disc.UserID != userID {
		return nil, errors.New("only the discussion owner can invite collaborators")
	}
	visibility, err := normalizeProjectVisibility(req.Visibility)
	if err != nil {
		return nil, err
	}
	memberIDs := append([]uuid.UUID{}, req.MemberIDs...)
	if req.InvitedUserID != nil {
		memberIDs = append(memberIDs, *req.InvitedUserID)
	}
	unique := make([]uuid.UUID, 0, len(memberIDs)+1)
	seen := map[uuid.UUID]bool{userID: true}
	for _, id := range memberIDs {
		if id != uuid.Nil && !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 {
		return nil, errors.New("at least one invited member is required")
	}
	title := req.Title
	if strings.TrimSpace(title) == "" {
		title = disc.Title
	}
	description := req.Description
	if strings.TrimSpace(description) == "" {
		description = disc.Description
	}
	p := &model.Project{OwnerID: userID, Title: title, Description: description, Category: disc.Category, Status: "IN_PROGRESS", Visibility: visibility, CoverURL: req.CoverURL, Background: req.Background, Objective: req.Objective, ExpectedOutput: req.ExpectedOutput, SourceDiscussionID: &req.DiscussionID}
	if err := s.projRepo.Create(p); err != nil {
		return nil, err
	}
	if err := s.projRepo.AddMember(&model.ProjectMember{ProjectID: p.ID, UserID: userID, Role: "Initiator", Status: "active"}); err != nil {
		return nil, err
	}
	for _, memberID := range unique {
		if err := s.projRepo.AddMember(&model.ProjectMember{ProjectID: p.ID, UserID: memberID, Role: "Collaboration Partner", Contribution: req.ProposedContribution, Status: "active"}); err != nil {
			return nil, err
		}
	}
	if _, err := s.projRepo.CreateCollaborationGroup(p.ID, &req.DiscussionID, append([]uuid.UUID{userID}, unique...), title); err != nil {
		return nil, err
	}
	disc.IsInCollaboration = true
	if err := s.discRepo.Update(disc); err != nil {
		return nil, err
	}
	return s.GetByID(p.ID)
}

func (s *projectService) AddProjectMembers(userID, projectID uuid.UUID, req dto.AddProjectMemberRequest) error {
	p, err := s.projRepo.GetByID(projectID)
	if err != nil {
		return err
	}
	if p == nil {
		return errors.New("project not found")
	}
	if p.OwnerID != userID {
		return errors.New("only the project initiator can add members")
	}
	ids := append([]uuid.UUID{}, req.MemberIDs...)
	if req.UserID != nil {
		ids = append(ids, *req.UserID)
	}
	for _, id := range ids {
		if id == uuid.Nil {
			continue
		}
		if existing, getErr := s.projRepo.GetMember(projectID, id); getErr != nil {
			return getErr
		} else if existing == nil {
			if err := s.projRepo.AddMember(&model.ProjectMember{ProjectID: projectID, UserID: id, Role: "Collaboration Partner", Contribution: req.Contribution, Status: "active"}); err != nil {
				return err
			}
		}
		if err := s.projRepo.AddGroupMemberForProject(projectID, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *projectService) GetByID(id uuid.UUID) (*dto.ProjectDetailResponse, error) {
	p, err := s.projRepo.GetByID(id)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, errors.New("project not found")
	}

	members := make([]dto.ProjectMemberResponse, len(p.Members))
	for i, m := range p.Members {
		members[i] = dto.ProjectMemberResponse{
			ID:        m.ID,
			UserID:    m.UserID,
			FullName:  m.User.FullName,
			Role:      m.Role,
			Status:    m.Status,
			JoinedAt:  m.JoinedAt,
			AvatarURL: m.User.AvatarURL,
		}
	}

	milestones := make([]dto.ProjectMilestoneResponse, len(p.Milestones))
	for i, ms := range p.Milestones {
		milestones[i] = dto.ProjectMilestoneResponse{
			ID:          ms.ID,
			Title:       ms.Title,
			DueAt:       ms.DueAt,
			Status:      ms.Status,
			AssigneeID:  ms.AssigneeID,
			CompletedAt: ms.CompletedAt,
			CreatedAt:   ms.CreatedAt,
		}
	}

	return &dto.ProjectDetailResponse{
		ProjectResponse: toProjectResponse(p),
		Members:         members,
		Milestones:      milestones,
	}, nil
}

func (s *projectService) List(search, status, category string, page, limit int) ([]dto.ProjectResponse, int64, error) {
	projects, total, err := s.projRepo.List(search, status, category, page, limit)
	if err != nil {
		return nil, 0, err
	}

	res := make([]dto.ProjectResponse, len(projects))
	for i, p := range projects {
		res[i] = toProjectResponse(&p)
	}

	return res, total, nil
}

func (s *projectService) Update(userID uuid.UUID, id uuid.UUID, req dto.UpdateProjectRequest) error {
	p, err := s.projRepo.GetByID(id)
	if err != nil {
		return err
	}
	if p == nil {
		return errors.New("project not found")
	}

	if p.OwnerID != userID {
		return errors.New("unauthorized to update this project")
	}

	if strings.TrimSpace(req.Title) != "" {
		p.Title = req.Title
	}
	if strings.TrimSpace(req.Description) != "" {
		p.Description = req.Description
	}
	if strings.TrimSpace(req.Category) != "" {
		p.Category = req.Category
	}
	if strings.TrimSpace(req.Status) != "" {
		p.Status = normalizeProjectStatus(req.Status)
	}
	if strings.TrimSpace(req.Needs) != "" {
		p.Needs = req.Needs
	}
	if strings.TrimSpace(req.FundingStatus) != "" {
		p.FundingStatus = req.FundingStatus
	}
	if strings.TrimSpace(req.Location) != "" {
		p.Location = req.Location
	}
	if req.Deadline != nil {
		p.Deadline = req.Deadline
	}
	if strings.TrimSpace(req.Background) != "" {
		p.Background = req.Background
	}
	if strings.TrimSpace(req.Objective) != "" {
		p.Objective = req.Objective
	}
	if strings.TrimSpace(req.ExpectedOutput) != "" {
		p.ExpectedOutput = req.ExpectedOutput
	}
	if strings.TrimSpace(req.Output) != "" {
		p.ExpectedOutput = req.Output
	}
	if strings.TrimSpace(req.CoverURL) != "" {
		p.CoverURL = req.CoverURL
	}
	if strings.TrimSpace(req.Visibility) != "" {
		visibility, visibilityErr := normalizeProjectVisibility(req.Visibility)
		if visibilityErr != nil {
			return visibilityErr
		}
		p.Visibility = visibility
	}
	if req.Progress != nil {
		p.Progress = *req.Progress
	}

	return s.projRepo.Update(p)
}

func (s *projectService) Delete(userID uuid.UUID, id uuid.UUID) error {
	p, err := s.projRepo.GetByID(id)
	if err != nil {
		return err
	}
	if p == nil {
		return errors.New("project not found")
	}

	if p.OwnerID != userID {
		return errors.New("unauthorized to delete this project")
	}

	return s.projRepo.Delete(id)
}

func (s *projectService) Apply(userID uuid.UUID, projectID uuid.UUID, req dto.ApplyProjectRequest) (uuid.UUID, error) {
	p, err := s.projRepo.GetByID(projectID)
	if err != nil {
		return uuid.Nil, err
	}
	if p == nil {
		return uuid.Nil, errors.New("project not found")
	}

	if p.OwnerID == userID {
		return uuid.Nil, errors.New("cannot apply to your own project")
	}

	if p.Status != constant.ProjectStatusOpen {
		return uuid.Nil, errors.New("project is not open for applications")
	}

	app := &model.ProjectApplication{
		ProjectID:   projectID,
		ApplicantID: userID,
		Message:     req.Message,
		Status:      constant.ApplicationStatusPending,
	}

	if err := s.projRepo.CreateApplication(app); err != nil {
		return uuid.Nil, errors.New("you have already applied to this project")
	}
	applicant, _ := s.userRepo.GetByID(userID)
	applicantName := "Someone"
	if applicant != nil && applicant.FullName != "" {
		applicantName = applicant.FullName
	}

	notifPayload, _ := json.Marshal(map[string]interface{}{
		"title":   "New Project Application",
		"message": fmt.Sprintf("%s has applied to join project '%s'", applicantName, p.Title),
	})

	notif := model.Notification{
		UserID:       p.OwnerID, // Sent to PROJECT OWNER
		Type:         constant.TypeCollaboration,
		ActorID:      &userID, // Applicant user
		ResourceType: constant.ResourceProject,
		ResourceID:   &p.ID,
		Payload:      string(notifPayload),
	}
	_ = s.notifRepo.Create(&notif)

	return app.ID, nil
}

func (s *projectService) ListApplications(userID uuid.UUID, projectID uuid.UUID) ([]dto.ProjectApplicationResponse, error) {
	p, err := s.projRepo.GetByID(projectID)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, errors.New("project not found")
	}

	if p.OwnerID != userID {
		return nil, errors.New("unauthorized to view applications for this project")
	}

	apps, err := s.projRepo.ListApplications(projectID)
	if err != nil {
		return nil, err
	}

	res := make([]dto.ProjectApplicationResponse, len(apps))
	for i, a := range apps {
		res[i] = dto.ProjectApplicationResponse{
			ID:        a.ID,
			Message:   a.Message,
			Status:    a.Status,
			CreatedAt: a.CreatedAt,
			Applicant: dto.ApplicantResponse{
				ID:        a.Applicant.ID,
				FullName:  a.Applicant.FullName,
				Role:      a.Applicant.Role,
				Afiliasi:  a.Applicant.Affiliation,
				Lokasi:    a.Applicant.Location,
				AvatarURL: a.Applicant.AvatarURL,
			},
		}
	}

	return res, nil
}

func (s *projectService) UpdateApplicationStatus(userID uuid.UUID, projectID uuid.UUID, appID uuid.UUID, req dto.UpdateApplicationStatusRequest) error {
	p, err := s.projRepo.GetByID(projectID)
	if err != nil {
		return err
	}
	if p == nil {
		return errors.New("project not found")
	}

	if p.OwnerID != userID {
		return errors.New("unauthorized to manage applications for this project")
	}

	app, err := s.projRepo.GetApplicationByID(appID)
	if err != nil {
		return err
	}
	if app == nil || app.ProjectID != projectID {
		return errors.New("application not found for this project")
	}

	app.Status = req.Status

	if err := s.projRepo.UpdateApplication(app); err != nil {
		return err
	}
	if req.Status == constant.ApplicationStatusAccepted {
		member := &model.ProjectMember{
			ProjectID: projectID,
			UserID:    app.ApplicantID,
			Role:      "member",
			Status:    constant.MemberStatusActive,
			JoinedAt:  time.Now(),
		}
		if err := s.projRepo.AddMember(member); err != nil {
			return err
		}
	}
	notifTitle := "Project Application Accepted"
	if req.Status == constant.ApplicationStatusRejected {
		notifTitle = "Project Application Rejected"
	}
	notifPayload, _ := json.Marshal(map[string]interface{}{
		"title":   notifTitle,
		"message": fmt.Sprintf("Your application status for project '%s' has been updated to: %s", p.Title, req.Status),
	})

	notif := model.Notification{
		UserID:       app.ApplicantID, // Sent to APPLICANT
		Type:         constant.TypeCollaboration,
		ActorID:      &userID, // Project Owner / Initiator
		ResourceType: constant.ResourceProject,
		ResourceID:   &p.ID,
		Payload:      string(notifPayload),
	}
	_ = s.notifRepo.Create(&notif)

	return nil
}

func (s *projectService) ListMembers(projectID uuid.UUID) ([]dto.ProjectMemberResponse, error) {
	members, err := s.projRepo.ListMembers(projectID)
	if err != nil {
		return nil, err
	}

	res := make([]dto.ProjectMemberResponse, len(members))
	for i, m := range members {
		res[i] = dto.ProjectMemberResponse{
			ID:        m.ID,
			UserID:    m.UserID,
			FullName:  m.User.FullName,
			Role:      m.Role,
			Status:    m.Status,
			JoinedAt:  m.JoinedAt,
			AvatarURL: m.User.AvatarURL,
		}
	}

	return res, nil
}

func (s *projectService) CreateMilestone(userID uuid.UUID, projectID uuid.UUID, req dto.CreateMilestoneRequest) (uuid.UUID, error) {
	p, err := s.projRepo.GetByID(projectID)
	if err != nil {
		return uuid.Nil, err
	}
	if p == nil {
		return uuid.Nil, errors.New("project not found")
	}

	if p.OwnerID != userID {
		return uuid.Nil, errors.New("unauthorized to create milestones for this project")
	}

	milestone := &model.ProjectMilestone{
		ProjectID:  projectID,
		Title:      req.Title,
		DueAt:      req.DueAt,
		Status:     constant.MilestoneStatusPending,
		AssigneeID: req.AssigneeID,
	}

	if err := s.projRepo.CreateMilestone(milestone); err != nil {
		return uuid.Nil, err
	}

	return milestone.ID, nil
}

func (s *projectService) UpdateMilestone(userID uuid.UUID, projectID uuid.UUID, milestoneID uuid.UUID, req dto.UpdateMilestoneRequest) error {
	p, err := s.projRepo.GetByID(projectID)
	if err != nil {
		return err
	}
	if p == nil {
		return errors.New("project not found")
	}

	if p.OwnerID != userID {
		return errors.New("unauthorized to update milestones for this project")
	}

	milestone, err := s.projRepo.GetMilestoneByID(milestoneID)
	if err != nil {
		return err
	}
	if milestone == nil || milestone.ProjectID != projectID {
		return errors.New("milestone not found for this project")
	}

	milestone.Title = req.Title
	milestone.DueAt = req.DueAt
	milestone.Status = req.Status
	milestone.AssigneeID = req.AssigneeID

	if req.Status == constant.MilestoneStatusCompleted && milestone.CompletedAt == nil {
		now := time.Now()
		milestone.CompletedAt = &now
	}

	return s.projRepo.UpdateMilestone(milestone)
}

func toProjectResponse(p *model.Project) dto.ProjectResponse {
	members := make([]dto.ProjectMemberResponse, 0, len(p.Members))
	for _, member := range p.Members {
		members = append(members, dto.ProjectMemberResponse{
			ID: member.ID, UserID: member.UserID, FullName: member.User.FullName,
			Role: member.Role, Status: member.Status, JoinedAt: member.JoinedAt,
			AvatarURL: member.User.AvatarURL, Contribution: member.Contribution, IsOwner: member.UserID == p.OwnerID,
		})
	}
	initiator := dto.ProjectInitiatorResponse{ID: p.Owner.ID, FullName: p.Owner.FullName, Email: p.Owner.Email, Role: p.Owner.Role, AvatarURL: p.Owner.AvatarURL}
	var groupChatID *uuid.UUID
	if p.GroupChat != nil {
		groupChatID = &p.GroupChat.ID
	}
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
		Visibility:         normalizeProjectVisibilityValue(p.Visibility),
		Initiator:          initiator,
		InitiatorName:      p.Owner.FullName,
		InitiatorID:        p.OwnerID,
		SourceDiscussionID: p.SourceDiscussionID,
		GroupChatID:        groupChatID,
		Members:            members,
		MemberCount:        len(members),
	}
}

func normalizeProjectVisibility(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" || value == "open" || value == "public" {
		return "open", nil
	}
	if value == "private" {
		return value, nil
	}
	return "", errors.New("visibility must be open or private")
}

func normalizeProjectVisibilityValue(value string) string {
	result, err := normalizeProjectVisibility(value)
	if err != nil {
		return value
	}
	return result
}

func normalizeProjectStatus(value string) string {
	value = strings.TrimSpace(value)
	switch strings.ToLower(value) {
	case "completed", "berhasil berkolaborasi":
		return "COMPLETED"
	case "in_progress", "active", "mitra terkonfirmasi", "sedang berjalan":
		return "IN_PROGRESS"
	default:
		return value
	}
}

func (s *projectService) SubmitCollabRequest(applicantID uuid.UUID, req dto.SubmitCollaborationRequest) (*dto.CollaborationRequestItemResponse, error) {
	if req.DiscussionID == nil && req.ProjectID == nil {
		return nil, errors.New("discussionId or projectId is required")
	}

	applicant, err := s.userRepo.GetByID(applicantID)
	if err != nil || applicant == nil {
		return nil, errors.New("applicant user not found")
	}

	var title string
	var targetOwnerID uuid.UUID
	if req.DiscussionID != nil {
		disc, err := s.discRepo.GetByID(*req.DiscussionID)
		if err != nil || disc == nil {
			return nil, errors.New("discussion topic not found")
		}
		if disc.UserID == applicantID {
			return nil, errors.New("cannot apply for collaboration on your own discussion topic")
		}
		if strings.EqualFold(strings.TrimSpace(disc.Visibility), "private") {
			return nil, errors.New("private discussion does not accept public collaboration requests")
		}
		targetOwnerID = disc.UserID
		title = disc.Title
	} else if req.ProjectID != nil {
		proj, err := s.projRepo.GetByID(*req.ProjectID)
		if err != nil || proj == nil {
			return nil, errors.New("project not found")
		}
		if proj.OwnerID == applicantID {
			return nil, errors.New("cannot apply for collaboration on your own project")
		}
		if strings.EqualFold(normalizeProjectVisibilityValue(proj.Visibility), "private") {
			return nil, errors.New("private project does not accept public collaboration requests")
		}
		if strings.EqualFold(normalizeProjectStatus(proj.Status), "COMPLETED") {
			return nil, errors.New("completed project does not accept new collaboration requests")
		}
		targetOwnerID = proj.OwnerID
		title = proj.Title
	}
	hasPending, err := s.projRepo.HasPendingCollabRequest(applicantID, req.DiscussionID, req.ProjectID)
	if err != nil {
		return nil, err
	}
	if hasPending {
		return nil, errors.New("you already have a pending collaboration request for this topic/project")
	}

	collabReq := model.CollaborationRequest{
		DiscussionID:         req.DiscussionID,
		ProjectID:            req.ProjectID,
		ApplicantID:          applicantID,
		ProposedContribution: req.ProposedContribution,
		Status:               constant.CollabStatusPending,
	}

	if err := s.projRepo.CreateCollabRequest(&collabReq); err != nil {
		return nil, err
	}
	notifPayload, _ := json.Marshal(map[string]interface{}{
		"title":        "New Collaboration Request",
		"message":      fmt.Sprintf("%s has submitted a collaboration request on '%s'", applicant.FullName, title),
		"discussionId": req.DiscussionID,
		"projectId":    req.ProjectID,
		"requestId":    collabReq.ID,
		"status":       constant.CollabStatusPending,
	})

	notif := model.Notification{
		UserID:       targetOwnerID, // Sent to OWNER / INITIATOR
		Type:         constant.TypeCollaboration,
		ActorID:      &applicantID, // Applicant user
		ResourceType: constant.ResourceCollaborationRequest,
		ResourceID:   &collabReq.ID,
		Payload:      string(notifPayload),
	}
	_ = s.notifRepo.Create(&notif)

	return &dto.CollaborationRequestItemResponse{
		ID:                        collabReq.ID,
		DiscussionID:              collabReq.DiscussionID,
		DiscussionIDSnake:         collabReq.DiscussionID,
		ProjectID:                 collabReq.ProjectID,
		ProjectIDSnake:            collabReq.ProjectID,
		Title:                     title,
		ProposedContribution:      collabReq.ProposedContribution,
		ProposedContributionSnake: collabReq.ProposedContribution,
		ApplicantID:               applicant.ID,
		Status:                    strings.ToUpper(strings.TrimSpace(collabReq.Status)),
		CreatedAt:                 collabReq.CreatedAt,
		CreatedAtSnake:            collabReq.CreatedAt,
		Applicant: dto.CollabApplicantResponse{
			ID:          applicant.ID,
			FullName:    applicant.FullName,
			Role:        applicant.Role,
			Affiliation: applicant.Affiliation,
			AvatarURL:   applicant.AvatarURL,
			AvatarUrl:   applicant.AvatarURL,
		},
	}, nil
}

func (s *projectService) ListCollabRequests(userID uuid.UUID) ([]dto.CollaborationRequestItemResponse, error) {
	requests, err := s.projRepo.ListCollabRequestsForUser(userID)
	if err != nil {
		return nil, err
	}

	res := make([]dto.CollaborationRequestItemResponse, len(requests))
	for i, r := range requests {
		title := "Collaboration Project"
		if r.Discussion != nil && r.Discussion.Title != "" {
			title = r.Discussion.Title
		} else if r.Project != nil && r.Project.Title != "" {
			title = r.Project.Title
		}

		res[i] = dto.CollaborationRequestItemResponse{
			ID:                        r.ID,
			DiscussionID:              r.DiscussionID,
			DiscussionIDSnake:         r.DiscussionID,
			ProjectID:                 r.ProjectID,
			ProjectIDSnake:            r.ProjectID,
			Title:                     title,
			ProposedContribution:      r.ProposedContribution,
			ProposedContributionSnake: r.ProposedContribution,
			ApplicantID:               r.ApplicantID,
			Status:                    strings.ToUpper(strings.TrimSpace(r.Status)),
			RejectionReason:           r.RejectionReason,
			CreatedAt:                 r.CreatedAt,
			CreatedAtSnake:            r.CreatedAt,
			Applicant: dto.CollabApplicantResponse{
				ID:          r.Applicant.ID,
				FullName:    r.Applicant.FullName,
				Role:        r.Applicant.Role,
				Affiliation: r.Applicant.Affiliation,
				AvatarURL:   r.Applicant.AvatarURL,
				AvatarUrl:   r.Applicant.AvatarURL,
			},
		}
	}

	return res, nil
}

func (s *projectService) ApproveCollabRequest(requestID, initiatorID uuid.UUID, input dto.ApproveCollaborationRequest) (*dto.ApproveCollaborationResponse, error) {
	req, proj, groupChat, err := s.projRepo.ApproveCollabRequest(requestID, initiatorID)
	if err != nil {
		return nil, err
	}

	var projectID *uuid.UUID
	projectTitle := "Collaboration Project"
	if proj != nil {
		projectID = &proj.ID
		if proj.Title != "" {
			projectTitle = proj.Title
		}
	}
	if proj != nil {
		if strings.TrimSpace(input.Title) != "" {
			proj.Title = input.Title
		}
		if strings.TrimSpace(input.Background) != "" {
			proj.Background = input.Background
		}
		if strings.TrimSpace(input.Objective) != "" {
			proj.Objective = input.Objective
		}
		if strings.TrimSpace(input.ExpectedOutput) != "" {
			proj.ExpectedOutput = input.ExpectedOutput
		}
		if strings.TrimSpace(input.CoverURL) != "" {
			proj.CoverURL = input.CoverURL
		}
		if strings.TrimSpace(input.Visibility) != "" {
			visibility, visibilityErr := normalizeProjectVisibility(input.Visibility)
			if visibilityErr != nil {
				return nil, visibilityErr
			}
			proj.Visibility = visibility
		}
		proj.Status = "IN_PROGRESS"
		if err := s.projRepo.Update(proj); err != nil {
			return nil, err
		}
		if refreshed, refreshErr := s.projRepo.GetByID(proj.ID); refreshErr == nil && refreshed != nil {
			proj = refreshed
		}
	}

	var groupChatID uuid.UUID
	if groupChat != nil {
		groupChatID = groupChat.ID
	}
	visibility := "open"
	var discussionID *uuid.UUID
	if req.Discussion != nil {
		discussionID = &req.Discussion.ID
		if strings.TrimSpace(req.Discussion.Visibility) != "" {
			visibility = req.Discussion.Visibility
		}
	}
	collaborationID := uuid.Nil
	if projectID != nil {
		collaborationID = *projectID
	}
	if s.notifRepo != nil {
		notifPayload, _ := json.Marshal(map[string]interface{}{
			"title":   "Collaboration Request Approved",
			"message": fmt.Sprintf("Your collaboration request on '%s' has been approved! You have been added to the Project Collaboration Group.", projectTitle),
		})

		notif := model.Notification{
			UserID:       req.ApplicantID, // Sent to APPLICANT
			Type:         constant.TypeCollaboration,
			ActorID:      &initiatorID, // Project Initiator
			ResourceType: constant.ResourceProject,
			ResourceID:   projectID,
			Payload:      string(notifPayload),
		}
		_ = s.notifRepo.Create(&notif)
	}

	return &dto.ApproveCollaborationResponse{
		RequestID:      req.ID,
		RequestIDSnake: req.ID,
		Status:         req.Status,
		ProjectID:      projectID,
		GroupChatID:    groupChatID,
		Collaboration: dto.CollaborationResponse{
			ID:           collaborationID,
			DiscussionID: discussionID,
			InitiatorID:  initiatorID,
			Members:      []uuid.UUID{initiatorID, req.ApplicantID},
			Status:       "ACTIVE",
			Visibility:   visibility,
			GroupChatID:  groupChatID,
		},
		Project: func() dto.ProjectResponse {
			if proj == nil {
				return dto.ProjectResponse{}
			}
			return toProjectResponse(proj)
		}(),
	}, nil
}

func (s *projectService) WithdrawCollabRequest(requestID, applicantID uuid.UUID) error {
	return s.projRepo.WithdrawCollabRequest(requestID, applicantID)
}

func (s *projectService) RejectCollabRequest(requestID, initiatorID uuid.UUID, reason string) (*dto.RejectCollaborationResponse, error) {
	collabReq, err := s.projRepo.RejectCollabRequest(requestID, initiatorID, reason)
	if err != nil {
		if collabReq == nil {
			return nil, err
		}
		notifPayload, _ := json.Marshal(map[string]interface{}{
			"title":   "Collaboration Request Rejected",
			"message": "Your collaboration request was rejected.",
		})

		notif := model.Notification{
			UserID:       collabReq.ApplicantID, // Sent to APPLICANT
			Type:         constant.TypeCollaboration,
			ActorID:      &initiatorID, // Project Initiator
			ResourceType: constant.ResourceProject,
			ResourceID:   &requestID, // Using requestID as resourceID for rejection context
			Payload:      string(notifPayload),
		}
		_ = s.notifRepo.Create(&notif)

		return &dto.RejectCollaborationResponse{
			RequestID: collabReq.ID,
			Status:    collabReq.Status,
		}, err
	}

	reasonStr := ""
	if collabReq.RejectionReason != nil {
		reasonStr = *collabReq.RejectionReason
	}
	if s.notifRepo != nil {
		msg := "Your collaboration request was declined."
		if reasonStr != "" {
			msg = fmt.Sprintf("Your collaboration request was declined: %s", reasonStr)
		}

		notifPayload, _ := json.Marshal(map[string]interface{}{
			"title":   "Collaboration Request Declined",
			"message": msg,
		})

		notif := model.Notification{
			UserID:       collabReq.ApplicantID, // Sent to APPLICANT
			Type:         constant.TypeCollaboration,
			ActorID:      &initiatorID, // Project Initiator
			ResourceType: constant.ResourceCollaborationRequest,
			ResourceID:   &collabReq.ID,
			Payload:      string(notifPayload),
		}
		_ = s.notifRepo.Create(&notif)
	}

	return &dto.RejectCollaborationResponse{
		RequestID:      collabReq.ID,
		RequestIDSnake: collabReq.ID,
		Status:         collabReq.Status,
	}, nil
}
