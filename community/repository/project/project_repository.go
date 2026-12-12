package projectrepository

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"nalakarsa/community/access"
	communitymodel "nalakarsa/community/model"
	identitymodel "nalakarsa/identity/model"
	"nalakarsa/internal/common/constant"
	"nalakarsa/internal/dto"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ProjectRepository interface {
	Create(p *communitymodel.Project) error
	GetByID(id uuid.UUID) (*communitymodel.Project, error)
	List(search, status, category string, page, limit int) ([]communitymodel.Project, int64, error)
	Update(id uuid.UUID, updates map[string]interface{}) error
	Delete(id uuid.UUID) error
	CountByOwner(ownerID uuid.UUID, status string) (int64, error)
	ListByUser(userID uuid.UUID) ([]communitymodel.Project, error)
	CreateApplication(app *communitymodel.ProjectApplication) error
	CreateInvitedProject(project *communitymodel.Project, members []communitymodel.ProjectMember) error
	AddProjectMembers(projectID, ownerID uuid.UUID, members []communitymodel.ProjectMember) error
	UpdateApplicationStatus(projectID, applicationID, ownerID uuid.UUID, status string) error
	ListApplications(projectID uuid.UUID) ([]communitymodel.ProjectApplication, error)
	CreateMilestone(milestone *communitymodel.ProjectMilestone) error
	GetMilestoneByID(id uuid.UUID) (*communitymodel.ProjectMilestone, error)
	UpdateMilestone(milestone *communitymodel.ProjectMilestone) error
	ListMilestones(projectID uuid.UUID) ([]communitymodel.ProjectMilestone, error)
	GetNextMilestone(projectID uuid.UUID) (*communitymodel.ProjectMilestone, error)
	CreateCollabRequest(req *communitymodel.CollaborationRequest) error
	GetCollabRequestByID(id uuid.UUID) (*communitymodel.CollaborationRequest, error)
	ListCollabRequestsForUser(userID uuid.UUID) ([]communitymodel.CollaborationRequest, error)
	HasPendingCollabRequest(applicantID uuid.UUID, discussionID, projectID *uuid.UUID) (bool, error)
	ApproveCollabRequest(requestID, initiatorID uuid.UUID, input dto.ApproveCollaborationRequest) (*communitymodel.CollaborationRequest, *communitymodel.Project, *communitymodel.GroupChat, error)
	RejectCollabRequest(requestID, initiatorID uuid.UUID, reason string) (*communitymodel.CollaborationRequest, error)
	WithdrawCollabRequest(requestID, applicantID uuid.UUID) error
}

type pgProjectRepository struct {
	db *gorm.DB
}

func NewProjectRepository(db *gorm.DB) ProjectRepository {
	return &pgProjectRepository{db: db}
}

func (r *pgProjectRepository) Create(p *communitymodel.Project) error {
	return r.db.Create(p).Error
}

func (r *pgProjectRepository) GetByID(id uuid.UUID) (*communitymodel.Project, error) {
	var p communitymodel.Project
	err := r.db.Preload("Owner").
		Preload("GroupChat").
		Preload("Members", func(db *gorm.DB) *gorm.DB { return db.Order("joined_at asc") }).
		Preload("Members.User").
		Preload("Milestones").
		Where("id = ?", id).First(&p).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}

func (r *pgProjectRepository) List(search, status, category string, page, limit int) ([]communitymodel.Project, int64, error) {
	var projects []communitymodel.Project
	var total int64

	query := r.db.Model(&communitymodel.Project{}).Preload("Owner").Preload("GroupChat").Preload("Members.User").
		Where("lower(trim(projects.visibility)) IN ('', 'open', 'public') AND lower(trim(projects.status)) NOT IN ('draft', 'archived')")

	if status != "" {
		query = query.Where("projects.status = ?", status)
	}

	if category != "" {
		query = query.Where("projects.category = ?", category)
	}

	if search != "" {
		searchTerm := "%" + search + "%"
		query = query.Where("projects.title ILIKE ? OR projects.description ILIKE ?", searchTerm, searchTerm)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * limit
	err := query.Limit(limit).Offset(offset).Order("projects.created_at desc").Find(&projects).Error
	return projects, total, err
}

func (r *pgProjectRepository) Update(id uuid.UUID, updates map[string]interface{}) error {
	result := r.db.Model(&communitymodel.Project{}).Where("id = ?", id).Updates(updates)
	if result.Error == nil && result.RowsAffected == 0 && len(updates) > 0 {
		return errors.New("project not found")
	}
	return result.Error
}

func (r *pgProjectRepository) Delete(id uuid.UUID) error {
	return r.db.Where("id = ?", id).Delete(&communitymodel.Project{}).Error
}

func (r *pgProjectRepository) CountByOwner(ownerID uuid.UUID, status string) (int64, error) {
	var count int64
	query := r.db.Model(&communitymodel.Project{}).Where("owner_id = ?", ownerID)
	if status != "" {
		query = query.Where("status = ?", status)
	}
	err := query.Count(&count).Error
	return count, err
}

func (r *pgProjectRepository) ListByUser(userID uuid.UUID) ([]communitymodel.Project, error) {
	var projects []communitymodel.Project
	err := r.db.Preload("Owner").Preload("Milestones").
		Where("owner_id = ? OR id IN (SELECT project_id FROM project_members WHERE user_id = ? AND status = 'active')", userID, userID).
		Where("lower(trim(status)) IN ('open', 'active', 'in_review', 'in_progress', 'partner confirmed', 'mitra terkonfirmasi', 'sedang berjalan')").
		Order("updated_at desc").Find(&projects).Error
	return projects, err
}

func (r *pgProjectRepository) CreateApplication(app *communitymodel.ProjectApplication) error {
	return r.db.Create(app).Error
}

func (r *pgProjectRepository) ListApplications(projectID uuid.UUID) ([]communitymodel.ProjectApplication, error) {
	var apps []communitymodel.ProjectApplication
	err := r.db.Preload("Applicant").
		Where("project_id = ?", projectID).
		Order("created_at desc").Find(&apps).Error
	return apps, err
}

func (r *pgProjectRepository) UpdateApplicationStatus(projectID, applicationID, ownerID uuid.UUID, status string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var project communitymodel.Project
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&project, "id = ?", projectID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("project not found")
			}
			return err
		}
		if project.OwnerID != ownerID {
			return errors.New("unauthorized to manage applications for this project")
		}
		var application communitymodel.ProjectApplication
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&application, "id = ? AND project_id = ?", applicationID, projectID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("application not found for this project")
			}
			return err
		}
		if application.Status == status {
			return nil
		}
		if application.Status != constant.ApplicationStatusPending {
			return errors.New("application has already been processed")
		}
		if err := tx.Model(&application).Update("status", status).Error; err != nil {
			return err
		}
		if status == constant.ApplicationStatusAccepted {
			if err := upsertProjectMember(tx, communitymodel.ProjectMember{ProjectID: projectID, UserID: application.ApplicantID, Role: "member", Status: constant.MemberStatusActive}); err != nil {
				return err
			}
			var chat communitymodel.GroupChat
			err := tx.First(&chat, "project_id = ?", projectID).Error
			if err == nil {
				if err := ensureGroupMember(tx, chat.ID, application.ApplicantID, "Collaboration Partner"); err != nil {
					return err
				}
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		title := "Project Application Accepted"
		if status == constant.ApplicationStatusRejected {
			title = "Project Application Rejected"
		}
		payload, err := json.Marshal(map[string]string{
			"title":   title,
			"message": fmt.Sprintf("Your application status for project '%s' has been updated to: %s", project.Title, status),
		})
		if err != nil {
			return err
		}
		return tx.Create(&communitymodel.Notification{
			UserID: application.ApplicantID, Type: constant.TypeCollaboration, ActorID: &ownerID,
			ResourceType: constant.ResourceProject, ResourceID: &projectID, Payload: string(payload),
		}).Error
	})
}

func (r *pgProjectRepository) CreateInvitedProject(project *communitymodel.Project, members []communitymodel.ProjectMember) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var discussion communitymodel.Discussion
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&discussion, "id = ?", *project.SourceDiscussionID).Error; err != nil {
			return err
		}
		if discussion.UserID != project.OwnerID {
			return errors.New("only the discussion owner can invite collaborators")
		}
		if !communityaccess.Public(discussion.Visibility) {
			project.Visibility = "private"
		}
		if err := tx.Create(project).Error; err != nil {
			return err
		}
		if err := addMembersAndChat(tx, project, members); err != nil {
			return err
		}
		return tx.Model(&discussion).Update("is_in_collaboration", true).Error
	})
}

func (r *pgProjectRepository) AddProjectMembers(projectID, ownerID uuid.UUID, members []communitymodel.ProjectMember) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var project communitymodel.Project
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&project, "id = ?", projectID).Error; err != nil {
			return err
		}
		if project.OwnerID != ownerID {
			return errors.New("only the project initiator can add members")
		}
		return addMembersAndChat(tx, &project, members)
	})
}

func addMembersAndChat(tx *gorm.DB, project *communitymodel.Project, members []communitymodel.ProjectMember) error {
	chat, err := getOrCreateProjectChat(tx, project)
	if err != nil {
		return err
	}
	members = append([]communitymodel.ProjectMember{{UserID: project.OwnerID, Role: "Initiator", Status: constant.MemberStatusActive}}, members...)
	for _, member := range members {
		member.ProjectID = project.ID
		if err := upsertProjectMember(tx, member); err != nil {
			return err
		}
		if err := ensureGroupMember(tx, chat.ID, member.UserID, member.Role); err != nil {
			return err
		}
	}
	return nil
}

func upsertProjectMember(tx *gorm.DB, member communitymodel.ProjectMember) error {
	return tx.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "project_id"}, {Name: "user_id"}},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"status":       constant.MemberStatusActive,
			"contribution": gorm.Expr("CASE WHEN project_members.status <> 'active' THEN EXCLUDED.contribution ELSE project_members.contribution END"),
		}),
	}).Create(&member).Error
}

func ensureGroupMember(tx *gorm.DB, groupID, userID uuid.UUID, role string) error {
	return tx.Clauses(clause.OnConflict{DoNothing: true}).
		Create(&communitymodel.GroupChatMember{GroupChatID: groupID, UserID: userID, Role: role}).Error
}

func getOrCreateProjectChat(tx *gorm.DB, project *communitymodel.Project) (*communitymodel.GroupChat, error) {
	var chat communitymodel.GroupChat
	err := tx.First(&chat, "project_id = ?", project.ID).Error
	if err == nil {
		return &chat, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	chat = communitymodel.GroupChat{ProjectID: &project.ID, TopicID: project.SourceDiscussionID, Title: project.Title, Badge: "Collaboration Group"}
	return &chat, tx.Create(&chat).Error
}

func (r *pgProjectRepository) CreateMilestone(milestone *communitymodel.ProjectMilestone) error {
	return r.db.Create(milestone).Error
}

func (r *pgProjectRepository) GetMilestoneByID(id uuid.UUID) (*communitymodel.ProjectMilestone, error) {
	var milestone communitymodel.ProjectMilestone
	err := r.db.Where("id = ?", id).First(&milestone).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &milestone, nil
}

func (r *pgProjectRepository) UpdateMilestone(milestone *communitymodel.ProjectMilestone) error {
	return r.db.Model(&communitymodel.ProjectMilestone{}).Where("id = ?", milestone.ID).
		Updates(map[string]interface{}{
			"title": milestone.Title, "due_at": milestone.DueAt, "status": milestone.Status,
			"assignee_id": milestone.AssigneeID, "completed_at": milestone.CompletedAt,
		}).Error
}

func (r *pgProjectRepository) ListMilestones(projectID uuid.UUID) ([]communitymodel.ProjectMilestone, error) {
	var milestones []communitymodel.ProjectMilestone
	err := r.db.Where("project_id = ?", projectID).Order("due_at asc NULLS LAST").Find(&milestones).Error
	return milestones, err
}

func (r *pgProjectRepository) GetNextMilestone(projectID uuid.UUID) (*communitymodel.ProjectMilestone, error) {
	var milestone communitymodel.ProjectMilestone
	err := r.db.Where("project_id = ? AND status != 'completed'", projectID).
		Order("due_at asc NULLS LAST").First(&milestone).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &milestone, nil
}

func (r *pgProjectRepository) CreateCollabRequest(req *communitymodel.CollaborationRequest) error {
	return r.db.Create(req).Error
}

func (r *pgProjectRepository) GetCollabRequestByID(id uuid.UUID) (*communitymodel.CollaborationRequest, error) {
	var req communitymodel.CollaborationRequest
	err := r.db.Preload("Applicant").
		Preload("Discussion").
		Preload("Project").
		Where("id = ?", id).First(&req).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &req, nil
}

func (r *pgProjectRepository) HasPendingCollabRequest(applicantID uuid.UUID, discussionID, projectID *uuid.UUID) (bool, error) {
	var count int64
	q := r.db.Model(&communitymodel.CollaborationRequest{}).
		Where("applicant_id = ? AND LOWER(status) = 'pending'", applicantID)

	if discussionID != nil {
		q = q.Where("discussion_id = ?", *discussionID)
	}
	if projectID != nil {
		q = q.Where("project_id = ?", *projectID)
	}

	err := q.Count(&count).Error
	return count > 0, err
}

func (r *pgProjectRepository) ListCollabRequestsForUser(userID uuid.UUID) ([]communitymodel.CollaborationRequest, error) {
	var requests []communitymodel.CollaborationRequest
	err := r.db.Preload("Applicant").
		Preload("Discussion").
		Preload("Project").
		Joins("LEFT JOIN discussions ON discussions.id = collaboration_requests.discussion_id").
		Joins("LEFT JOIN projects ON projects.id = collaboration_requests.project_id").
		Where("collaboration_requests.applicant_id = ? OR discussions.user_id = ? OR projects.owner_id = ?", userID, userID, userID).
		Order("collaboration_requests.created_at desc").
		Find(&requests).Error

	return requests, err
}

func (r *pgProjectRepository) ApproveCollabRequest(requestID, initiatorID uuid.UUID, input dto.ApproveCollaborationRequest) (*communitymodel.CollaborationRequest, *communitymodel.Project, *communitymodel.GroupChat, error) {
	var request communitymodel.CollaborationRequest
	var project communitymodel.Project
	var chat communitymodel.GroupChat
	err := r.db.Transaction(func(tx *gorm.DB) error {
		locked, err := lockCollabRequest(tx, requestID)
		if err != nil {
			return err
		}
		request = *locked
		discussion, target, err := lockCollabTargets(tx, request)
		if err != nil {
			return err
		}
		if !isCollabInitiator(initiatorID, discussion, target) {
			return errors.New("only project/topic initiator can approve collaboration requests")
		}
		if !strings.EqualFold(strings.TrimSpace(request.Status), constant.CollabStatusPending) {
			return errors.New("collaboration request has already been processed")
		}

		if target == nil && discussion != nil {
			target = &communitymodel.Project{}
			err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				First(target, "source_discussion_id = ? AND owner_id = ?", discussion.ID, initiatorID).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				target = nil
			} else if err != nil {
				return err
			}
		}
		if target == nil {
			// The initiator requirement above guarantees a discussion when there is no project.
			target = &communitymodel.Project{
				OwnerID: initiatorID, Title: discussion.Title, Description: discussion.Description,
				Category: discussion.Category, Visibility: discussion.Visibility, Needs: "Practitioner",
				SourceDiscussionID: &discussion.ID,
			}
		}

		target.Status = "IN_PROGRESS"
		for _, field := range []struct {
			value string
			dest  *string
		}{{input.Title, &target.Title}, {input.Background, &target.Background}, {input.Objective, &target.Objective},
			{input.ExpectedOutput, &target.ExpectedOutput}, {input.CoverURL, &target.CoverURL}, {input.Visibility, &target.Visibility}} {
			if strings.TrimSpace(field.value) != "" {
				*field.dest = field.value
			}
		}
		if discussion != nil && !communityaccess.Public(discussion.Visibility) {
			target.Visibility = "private"
		}

		if target.ID == uuid.Nil {
			if err := tx.Create(target).Error; err != nil {
				return err
			}
		} else if err := tx.Omit(clause.Associations).Save(target).Error; err != nil {
			return err
		}
		if discussion != nil {
			if err := tx.Model(discussion).Update("is_in_collaboration", true).Error; err != nil {
				return err
			}
		}
		request.Status, request.ProjectID = constant.CollabStatusAccepted, &target.ID
		if err := tx.Model(&request).Updates(map[string]interface{}{"status": request.Status, "project_id": target.ID}).Error; err != nil {
			return err
		}

		if err := addMembersAndChat(tx, target, []communitymodel.ProjectMember{{
			UserID: request.ApplicantID, Role: "Collaboration Partner", Status: constant.MemberStatusActive,
			Contribution: request.ProposedContribution,
		}}); err != nil {
			return err
		}

		if err := tx.First(&chat, "project_id = ?", target.ID).Error; err != nil {
			return err
		}
		var applicant identitymodel.User
		if err := tx.First(&applicant, "id = ?", request.ApplicantID).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		name := strings.TrimSpace(applicant.FullName)
		if name == "" {
			name = "A new collaborator"
		}
		message := fmt.Sprintf("Welcome %s to the Project Collaboration Group!", name)
		if err := tx.Create(&communitymodel.GroupMessage{GroupChatID: chat.ID, IsSystemMessage: true, Content: message}).Error; err != nil {
			return err
		}
		if err := tx.Model(&chat).Updates(map[string]interface{}{
			"title": target.Title, "last_message": message, "last_message_time": time.Now(),
		}).Error; err != nil {
			return err
		}
		payload, err := json.Marshal(map[string]string{
			"title": "Collaboration Request Approved", "message": "Your collaboration request has been approved by the initiator.",
			"projectId": target.ID.String(), "groupChatId": chat.ID.String(),
		})
		if err != nil {
			return err
		}
		if err := tx.Create(&communitymodel.Notification{
			UserID: request.ApplicantID, Type: constant.TypeCollaboration, ActorID: &initiatorID,
			ResourceType: "group_chat", ResourceID: &chat.ID, Payload: string(payload),
		}).Error; err != nil {
			return err
		}
		return tx.Preload("Owner").Preload("Members.User").Preload("GroupChat").First(&project, "id = ?", target.ID).Error
	})
	if err != nil {
		return nil, nil, nil, err
	}
	return &request, &project, &chat, nil
}

func lockCollabRequest(tx *gorm.DB, id uuid.UUID) (*communitymodel.CollaborationRequest, error) {
	var request communitymodel.CollaborationRequest
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&request, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("collaboration request not found")
		}
		return nil, err
	}
	return &request, nil
}

func lockCollabTargets(tx *gorm.DB, request communitymodel.CollaborationRequest) (*communitymodel.Discussion, *communitymodel.Project, error) {
	var discussion *communitymodel.Discussion
	if request.DiscussionID != nil {
		discussion = &communitymodel.Discussion{}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(discussion, "id = ?", *request.DiscussionID).Error; err != nil {
			return nil, nil, err
		}
	}
	var project *communitymodel.Project
	if request.ProjectID != nil {
		project = &communitymodel.Project{}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(project, "id = ?", *request.ProjectID).Error; err != nil {
			return nil, nil, err
		}
	}
	return discussion, project, nil
}

func isCollabInitiator(id uuid.UUID, discussion *communitymodel.Discussion, project *communitymodel.Project) bool {
	if project != nil {
		return project.OwnerID == id
	}
	return discussion != nil && discussion.UserID == id
}

func (r *pgProjectRepository) RejectCollabRequest(requestID, initiatorID uuid.UUID, reason string) (*communitymodel.CollaborationRequest, error) {
	var request *communitymodel.CollaborationRequest
	err := r.db.Transaction(func(tx *gorm.DB) error {
		locked, err := lockCollabRequest(tx, requestID)
		if err != nil {
			return err
		}
		discussion, project, err := lockCollabTargets(tx, *locked)
		if err != nil {
			return err
		}
		if !isCollabInitiator(initiatorID, discussion, project) {
			return errors.New("only project/topic initiator can reject collaboration requests")
		}
		if !strings.EqualFold(strings.TrimSpace(locked.Status), constant.CollabStatusPending) {
			return errors.New("collaboration request has already been processed")
		}
		request = locked
		request.Status = constant.CollabStatusRejected
		if reason = strings.TrimSpace(reason); reason != "" {
			request.RejectionReason = &reason
		}
		if err := tx.Model(request).Updates(map[string]interface{}{
			"status": request.Status, "rejection_reason": request.RejectionReason,
		}).Error; err != nil {
			return err
		}
		return tx.Create(&communitymodel.Notification{
			UserID: request.ApplicantID, Type: constant.TypeCollaboration, ActorID: &initiatorID,
			ResourceType: constant.ResourceCollaborationRequest, ResourceID: &request.ID,
			Payload: `{"title":"Collaboration Request Rejected","message":"Your collaboration request was not approved."}`,
		}).Error
	})
	return request, err
}

func (r *pgProjectRepository) WithdrawCollabRequest(requestID, applicantID uuid.UUID) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		request, err := lockCollabRequest(tx, requestID)
		if err != nil {
			return err
		}
		if request.ApplicantID != applicantID {
			return errors.New("only the applicant can withdraw this collaboration request")
		}
		status := strings.ToUpper(strings.TrimSpace(request.Status))
		if status != constant.CollabStatusPending && status != constant.CollabStatusAccepted {
			return errors.New("collaboration request cannot be withdrawn")
		}
		if err := tx.Model(request).Update("status", constant.CollabStatusWithdrawn).Error; err != nil {
			return err
		}
		if request.ProjectID == nil || status != constant.CollabStatusAccepted {
			return nil
		}
		if err := tx.Model(&communitymodel.ProjectMember{}).
			Where("project_id = ? AND user_id = ?", *request.ProjectID, applicantID).
			Update("status", "removed").Error; err != nil {
			return err
		}
		groups := tx.Model(&communitymodel.GroupChat{}).Select("id").Where("project_id = ?", *request.ProjectID)
		return tx.Where("group_chat_id IN (?) AND user_id = ?", groups, applicantID).Delete(&communitymodel.GroupChatMember{}).Error
	})
}
