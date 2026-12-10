package dto

import (
	"time"

	"github.com/google/uuid"
)

type CreateProjectRequest struct {
	Title         string     `json:"title" binding:"required,min=1"`
	Description   string     `json:"description" binding:"required,min=1"`
	Category      string     `json:"category" binding:"required"`
	Needs         string     `json:"needs" binding:"omitempty,oneof=Akademisi Praktisi Profesional"`
	FundingStatus string     `json:"funding_status"`
	Location      string     `json:"location"`
	Deadline      *time.Time `json:"deadline"`
}

type CreateCollaborationRequest struct {
	DiscussionID uuid.UUID `json:"discussionId" binding:"required"`
}

type InviteCollaborationRequest struct {
	DiscussionID         uuid.UUID   `json:"discussion_id" binding:"required"`
	InvitedUserID        *uuid.UUID  `json:"invited_user_id"`
	MemberIDs            []uuid.UUID `json:"member_ids"`
	Title                string      `json:"title"`
	CoverURL             string      `json:"cover_url"`
	Description          string      `json:"description"`
	Background           string      `json:"background"`
	Objective            string      `json:"objective"`
	ExpectedOutput       string      `json:"expected_output"`
	Visibility           string      `json:"visibility"`
	ProposedContribution string      `json:"proposed_contribution"`
}

type AddProjectMemberRequest struct {
	UserID       *uuid.UUID  `json:"user_id"`
	MemberIDs    []uuid.UUID `json:"member_ids"`
	Contribution string      `json:"contribution"`
}

type UpdateProjectRequest struct {
	Title          string     `json:"title"`
	Description    string     `json:"description"`
	Category       string     `json:"category"`
	Status         string     `json:"status"`
	Needs          string     `json:"needs"`
	FundingStatus  string     `json:"funding_status"`
	Location       string     `json:"location"`
	Deadline       *time.Time `json:"deadline"`
	Progress       *int       `json:"progress" binding:"omitempty,min=0,max=100"`
	Background     string     `json:"background"`
	Objective      string     `json:"objective"`
	ExpectedOutput string     `json:"expected_output"`
	Output         string     `json:"output"`
	CoverURL       string     `json:"cover_url"`
	Visibility     string     `json:"visibility"`
}

type ProjectInitiatorResponse struct {
	ID        uuid.UUID `json:"id"`
	FullName  string    `json:"fullName"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	AvatarURL string    `json:"avatar_url"`
}

type ProjectResponse struct {
	ID                 uuid.UUID                `json:"id"`
	Title              string                   `json:"title"`
	Description        string                   `json:"description"`
	Background         string                   `json:"background"`
	Objective          string                   `json:"objective"`
	ExpectedOutput     string                   `json:"expected_output"`
	CoverURL           string                   `json:"cover_url"`
	Category           string                   `json:"category"`
	Status             string                   `json:"status"`
	Visibility         string                   `json:"visibility"`
	Needs              string                   `json:"needs"`
	FundingStatus      string                   `json:"funding_status"`
	Location           string                   `json:"location"`
	Deadline           *time.Time               `json:"deadline"`
	Progress           int                      `json:"progress"`
	CreatedAt          time.Time                `json:"created_at"`
	Initiator          ProjectInitiatorResponse `json:"initiator"`
	InitiatorName      string                   `json:"initiator_name,omitempty"`
	InitiatorID        uuid.UUID                `json:"initiator_id"`
	SourceDiscussionID *uuid.UUID               `json:"source_discussion_id"`
	GroupChatID        *uuid.UUID               `json:"group_chat_id,omitempty"`
	Members            []ProjectMemberResponse  `json:"members"`
	MemberCount        int                      `json:"member_count"`
}

type ProjectDetailResponse struct {
	ProjectResponse
	Members    []ProjectMemberResponse    `json:"members"`
	Milestones []ProjectMilestoneResponse `json:"milestones"`
}

type ApplyProjectRequest struct {
	Message string `json:"message" binding:"required,min=1"`
}

type ApplicantResponse struct {
	ID        uuid.UUID `json:"id"`
	FullName  string    `json:"fullName"`
	Role      string    `json:"role"`
	Afiliasi  string    `json:"afiliasi"`
	Lokasi    string    `json:"lokasi"`
	AvatarURL string    `json:"avatar_url"`
}

type ProjectApplicationResponse struct {
	ID        uuid.UUID         `json:"id"`
	Message   string            `json:"message"`
	Status    string            `json:"status"`
	CreatedAt time.Time         `json:"created_at"`
	Applicant ApplicantResponse `json:"applicant"`
}

type UpdateApplicationStatusRequest struct {
	Status string `json:"status" binding:"required,oneof=accepted rejected"`
}

type SubmitCollaborationRequest struct {
	DiscussionID              *uuid.UUID `json:"discussionId"`
	DiscussionIDSnake         *uuid.UUID `json:"discussion_id"`
	ProjectID                 *uuid.UUID `json:"projectId"`
	ProjectIDSnake            *uuid.UUID `json:"project_id"`
	ProposedContribution      string     `json:"proposedContribution"`
	ProposedContributionSnake string     `json:"proposed_contribution"`
}

type CollabApplicantResponse struct {
	ID          uuid.UUID `json:"id"`
	FullName    string    `json:"fullName"`
	Role        string    `json:"role"`
	Affiliation string    `json:"affiliation"`
	AvatarURL   string    `json:"avatar_url,omitempty"`
	AvatarUrl   string    `json:"avatarUrl,omitempty"`
}

type CollaborationRequestItemResponse struct {
	ID                        uuid.UUID               `json:"id"`
	DiscussionID              *uuid.UUID              `json:"discussionId,omitempty"`
	DiscussionIDSnake         *uuid.UUID              `json:"discussion_id,omitempty"`
	ProjectID                 *uuid.UUID              `json:"projectId,omitempty"`
	ProjectIDSnake            *uuid.UUID              `json:"project_id,omitempty"`
	Title                     string                  `json:"title,omitempty"`
	ProposedContribution      string                  `json:"proposedContribution"`
	ProposedContributionSnake string                  `json:"proposed_contribution"`
	ApplicantID               uuid.UUID               `json:"applicant_id"`
	Status                    string                  `json:"status"`
	RejectionReason           *string                 `json:"rejectionReason,omitempty"`
	CreatedAt                 time.Time               `json:"createdAt"`
	CreatedAtSnake            time.Time               `json:"created_at"`
	Applicant                 CollabApplicantResponse `json:"applicant"`
}

type ApproveCollaborationResponse struct {
	RequestID      uuid.UUID             `json:"requestId"`
	RequestIDSnake uuid.UUID             `json:"request_id"`
	Status         string                `json:"status"`
	ProjectID      *uuid.UUID            `json:"projectId"`
	GroupChatID    uuid.UUID             `json:"groupChatId"`
	Collaboration  CollaborationResponse `json:"collaboration"`
	Project        ProjectResponse       `json:"project"`
}

type ApproveCollaborationRequest struct {
	Title          string `json:"title"`
	Background     string `json:"background"`
	Objective      string `json:"objective"`
	ExpectedOutput string `json:"expected_output"`
	Visibility     string `json:"visibility"`
	CoverURL       string `json:"cover_url"`
}

type RejectCollaborationRequest struct {
	Reason string `json:"reason"`
}

type CollaborationResponse struct {
	ID           uuid.UUID   `json:"id"`
	DiscussionID *uuid.UUID  `json:"discussion_id,omitempty"`
	InitiatorID  uuid.UUID   `json:"initiator_id"`
	Members      []uuid.UUID `json:"members"`
	Status       string      `json:"status"`
	Visibility   string      `json:"visibility"`
	GroupChatID  uuid.UUID   `json:"group_chat_id"`
}

type RejectCollaborationResponse struct {
	RequestID      uuid.UUID `json:"requestId"`
	RequestIDSnake uuid.UUID `json:"request_id"`
	Status         string    `json:"status"`
}

type ProjectMemberResponse struct {
	ID           uuid.UUID `json:"id"`
	UserID       uuid.UUID `json:"user_id"`
	FullName     string    `json:"fullName"`
	Role         string    `json:"role"`
	Status       string    `json:"status"`
	JoinedAt     time.Time `json:"joined_at"`
	AvatarURL    string    `json:"avatar_url"`
	Contribution string    `json:"contribution,omitempty"`
	IsOwner      bool      `json:"is_owner"`
}

type CreateMilestoneRequest struct {
	Title      string     `json:"title" binding:"required"`
	DueAt      *time.Time `json:"due_at"`
	AssigneeID *uuid.UUID `json:"assignee_id"`
}

type UpdateMilestoneRequest struct {
	Title      string     `json:"title" binding:"required"`
	DueAt      *time.Time `json:"due_at"`
	Status     string     `json:"status" binding:"required,oneof=pending in_progress completed"`
	AssigneeID *uuid.UUID `json:"assignee_id"`
}

type ProjectMilestoneResponse struct {
	ID          uuid.UUID  `json:"id"`
	Title       string     `json:"title"`
	DueAt       *time.Time `json:"due_at"`
	Status      string     `json:"status"`
	AssigneeID  *uuid.UUID `json:"assignee_id"`
	CompletedAt *time.Time `json:"completed_at"`
	CreatedAt   time.Time  `json:"created_at"`
}
