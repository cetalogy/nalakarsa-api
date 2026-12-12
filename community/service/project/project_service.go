package projectservice

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"nalakarsa/community/access"
	communitymodel "nalakarsa/community/model"
	discussionrepository "nalakarsa/community/repository/discussion"
	notificationrepository "nalakarsa/community/repository/notification"
	projectrepository "nalakarsa/community/repository/project"
	identitymodel "nalakarsa/identity/model"
	"nalakarsa/internal/common/constant"
	"nalakarsa/internal/dto"

	"github.com/google/uuid"
)

type ProjectService interface {
	Create(userID uuid.UUID, req dto.CreateProjectRequest) (uuid.UUID, error)
	CreateFromDiscussion(userID uuid.UUID, discussionID uuid.UUID) (uuid.UUID, error)
	GetByID(id uuid.UUID, viewerID *uuid.UUID) (*dto.ProjectDetailResponse, error)
	GetMyProjects(userID uuid.UUID) (*dto.MyProjectsResponse, error)
	List(search, status, category string, page, limit int) ([]dto.ProjectResponse, int64, error)
	Update(userID uuid.UUID, id uuid.UUID, req dto.UpdateProjectRequest) error
	Delete(userID uuid.UUID, id uuid.UUID) error
	Apply(userID uuid.UUID, projectID uuid.UUID, req dto.ApplyProjectRequest) (uuid.UUID, error)
	ListApplications(userID uuid.UUID, projectID uuid.UUID) ([]dto.ProjectApplicationResponse, error)
	UpdateApplicationStatus(userID uuid.UUID, projectID uuid.UUID, appID uuid.UUID, req dto.UpdateApplicationStatusRequest) error
	ListMembers(projectID uuid.UUID, viewerID *uuid.UUID) ([]dto.ProjectMemberResponse, error)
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

type profileReader interface {
	GetByID(uuid.UUID) (*identitymodel.User, error)
}

type projectService struct {
	projRepo  projectrepository.ProjectRepository
	userRepo  profileReader
	discRepo  discussionrepository.DiscussionRepository
	notifRepo notificationrepository.NotificationRepository
}

func NewProjectService(
	projRepo projectrepository.ProjectRepository,
	userRepo profileReader,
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
	p := &communitymodel.Project{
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
	if disc == nil || !communityaccess.Discussion(disc.Visibility, disc.UserID, &userID) {
		return uuid.Nil, errors.New("discussion not found")
	}

	p := &communitymodel.Project{
		OwnerID:            userID,
		Title:              disc.Title,
		Description:        disc.Description,
		Category:           disc.Category,
		Status:             constant.ProjectStatusDraft,
		Visibility:         disc.Visibility,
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
	requestedVisibility := req.Visibility
	if !communityaccess.Public(disc.Visibility) {
		// A project derived from a private discussion may include its content.
		requestedVisibility = "private"
	}
	visibility, err := normalizeProjectVisibility(requestedVisibility)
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
	p := &communitymodel.Project{OwnerID: userID, Title: title, Description: description, Category: disc.Category, Status: "IN_PROGRESS", Visibility: visibility, CoverURL: req.CoverURL, Background: req.Background, Objective: req.Objective, ExpectedOutput: req.ExpectedOutput, SourceDiscussionID: &req.DiscussionID}
	members := make([]communitymodel.ProjectMember, 0, len(unique))
	for _, memberID := range unique {
		user, err := s.userRepo.GetByID(memberID)
		if err != nil {
			return nil, err
		}
		if user == nil {
			return nil, errors.New("invited user not found")
		}
		members = append(members, communitymodel.ProjectMember{UserID: memberID, Role: "Collaboration Partner", Contribution: req.ProposedContribution, Status: "active"})
	}
	if err := s.projRepo.CreateInvitedProject(p, members); err != nil {
		return nil, err
	}
	return s.GetByID(p.ID, &userID)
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
	members := make([]communitymodel.ProjectMember, 0, len(ids))
	seen := map[uuid.UUID]bool{userID: true}
	for _, id := range ids {
		if id == uuid.Nil || seen[id] {
			continue
		}
		seen[id] = true
		user, err := s.userRepo.GetByID(id)
		if err != nil {
			return err
		}
		if user == nil {
			return errors.New("invited user not found")
		}
		members = append(members, communitymodel.ProjectMember{UserID: id, Role: "Collaboration Partner", Contribution: req.Contribution, Status: "active"})
	}
	if len(members) == 0 {
		return nil
	}
	return s.projRepo.AddProjectMembers(projectID, userID, members)
}

func (s *projectService) GetByID(id uuid.UUID, viewerID *uuid.UUID) (*dto.ProjectDetailResponse, error) {
	p, err := s.projRepo.GetByID(id)
	if err != nil {
		return nil, err
	}
	if p == nil || !canReadProject(p, viewerID) {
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

func canReadProject(project *communitymodel.Project, viewerID *uuid.UUID) bool {
	if communityaccess.PublicProject(project.Visibility, project.Status) {
		return true
	}
	if viewerID == nil {
		return false
	}
	if *viewerID == project.OwnerID {
		return true
	}
	for _, member := range project.Members {
		if member.UserID == *viewerID && member.Status == constant.MemberStatusActive {
			return true
		}
	}
	return false
}

func (s *projectService) GetMyProjects(userID uuid.UUID) (*dto.MyProjectsResponse, error) {
	projects, err := s.projRepo.ListByUser(userID)
	if err != nil {
		return nil, err
	}
	results := make([]dto.ProjectResponse, len(projects))
	for i := range projects {
		results[i] = toProjectResponse(&projects[i])
		results[i].Visibility = projects[i].Visibility
	}
	return &dto.MyProjectsResponse{Projects: results, Total: int64(len(results))}, nil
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

	updates := make(map[string]interface{})
	if strings.TrimSpace(req.Title) != "" {
		updates["title"] = req.Title
	}
	if strings.TrimSpace(req.Description) != "" {
		updates["description"] = req.Description
	}
	if strings.TrimSpace(req.Category) != "" {
		updates["category"] = req.Category
	}
	if strings.TrimSpace(req.Status) != "" {
		updates["status"] = normalizeProjectStatus(req.Status)
	}
	if strings.TrimSpace(req.Needs) != "" {
		updates["needs"] = req.Needs
	}
	if strings.TrimSpace(req.FundingStatus) != "" {
		updates["funding_status"] = req.FundingStatus
	}
	if strings.TrimSpace(req.Location) != "" {
		updates["location"] = req.Location
	}
	if req.Deadline != nil {
		updates["deadline"] = req.Deadline
	}
	if strings.TrimSpace(req.Background) != "" {
		updates["background"] = req.Background
	}
	if strings.TrimSpace(req.Objective) != "" {
		updates["objective"] = req.Objective
	}
	if strings.TrimSpace(req.ExpectedOutput) != "" {
		updates["expected_output"] = req.ExpectedOutput
	}
	if strings.TrimSpace(req.Output) != "" {
		updates["expected_output"] = req.Output
	}
	if strings.TrimSpace(req.CoverURL) != "" {
		updates["cover_url"] = req.CoverURL
	}
	if strings.TrimSpace(req.Visibility) != "" {
		visibility, visibilityErr := normalizeProjectVisibility(req.Visibility)
		if visibilityErr != nil {
			return visibilityErr
		}
		updates["visibility"] = visibility
	}
	if req.Progress != nil {
		updates["progress"] = *req.Progress
	}

	return s.projRepo.Update(id, updates)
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
	if p == nil || !communityaccess.PublicProject(p.Visibility, p.Status) {
		return uuid.Nil, errors.New("project not found")
	}

	if p.OwnerID == userID {
		return uuid.Nil, errors.New("cannot apply to your own project")
	}

	if !strings.EqualFold(strings.TrimSpace(p.Status), constant.ProjectStatusOpen) {
		return uuid.Nil, errors.New("project is not open for applications")
	}

	app := &communitymodel.ProjectApplication{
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

	notif := communitymodel.Notification{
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

func (s *projectService) UpdateApplicationStatus(userID, projectID, appID uuid.UUID, req dto.UpdateApplicationStatusRequest) error {
	return s.projRepo.UpdateApplicationStatus(projectID, appID, userID, req.Status)
}

func (s *projectService) ListMembers(projectID uuid.UUID, viewerID *uuid.UUID) ([]dto.ProjectMemberResponse, error) {
	project, err := s.projRepo.GetByID(projectID)
	if err != nil {
		return nil, err
	}
	if project == nil || !canReadProject(project, viewerID) {
		return nil, errors.New("project not found")
	}
	members := project.Members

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

	milestone := &communitymodel.ProjectMilestone{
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

func toProjectResponse(p *communitymodel.Project) dto.ProjectResponse {
	members := make([]dto.ProjectMemberResponse, 0, len(p.Members))
	for _, member := range p.Members {
		members = append(members, dto.ProjectMemberResponse{
			ID: member.ID, UserID: member.UserID, FullName: member.User.FullName,
			Role: member.Role, Status: member.Status, JoinedAt: member.JoinedAt,
			AvatarURL: member.User.AvatarURL, Contribution: member.Contribution, IsOwner: member.UserID == p.OwnerID,
		})
	}
	initiator := dto.ProjectInitiatorResponse{ID: p.OwnerID, FullName: p.Owner.FullName, Email: p.Owner.Email, Role: p.Owner.Role, AvatarURL: p.Owner.AvatarURL}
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
	if (req.DiscussionID == nil) == (req.ProjectID == nil) {
		return nil, errors.New("exactly one discussionId or projectId is required")
	}

	applicant, _ := s.userRepo.GetByID(applicantID)
	if applicant == nil {
		applicant = &identitymodel.User{ID: applicantID}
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
		if !communityaccess.Public(disc.Visibility) {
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
		if !communityaccess.PublicProject(proj.Visibility, proj.Status) {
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

	collabReq := communitymodel.CollaborationRequest{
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

	notif := communitymodel.Notification{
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
		if r.Discussion != nil && r.Discussion.Title != "" && communityaccess.Discussion(r.Discussion.Visibility, r.Discussion.UserID, &userID) {
			title = r.Discussion.Title
		} else if r.Project != nil && r.Project.Title != "" && canReadProject(r.Project, &userID) {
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
	if strings.TrimSpace(input.Visibility) != "" {
		visibility, err := normalizeProjectVisibility(input.Visibility)
		if err != nil {
			return nil, err
		}
		input.Visibility = visibility
	}
	req, proj, groupChat, err := s.projRepo.ApproveCollabRequest(requestID, initiatorID, input)
	if err != nil {
		return nil, err
	}
	return &dto.ApproveCollaborationResponse{
		RequestID:      req.ID,
		RequestIDSnake: req.ID,
		Status:         req.Status,
		ProjectID:      &proj.ID,
		GroupChatID:    groupChat.ID,
		Collaboration: dto.CollaborationResponse{
			ID:           proj.ID,
			DiscussionID: req.DiscussionID,
			InitiatorID:  initiatorID,
			Members:      []uuid.UUID{initiatorID, req.ApplicantID},
			Status:       "ACTIVE",
			Visibility:   proj.Visibility,
			GroupChatID:  groupChat.ID,
		},
		Project: toProjectResponse(proj),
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

		notif := communitymodel.Notification{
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

		notif := communitymodel.Notification{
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
