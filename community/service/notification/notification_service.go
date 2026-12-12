package notificationservice

import (
	"encoding/json"

	notificationrepository "nalakarsa/community/repository/notification"
	"nalakarsa/internal/dto"

	"github.com/google/uuid"
)

type NotificationService interface {
	ListNotifications(userID uuid.UUID, page, limit int) ([]dto.NotificationResponse, int64, error)
	MarkRead(userID uuid.UUID, notifID uuid.UUID) error
	MarkAllRead(userID uuid.UUID) error
	CountUnread(userID uuid.UUID) (int64, error)
	Delete(userID, notifID uuid.UUID) error
	DeleteAll(userID uuid.UUID) error
}

type notificationService struct {
	notifRepo notificationrepository.NotificationRepository
}

type notificationPayload struct {
	Title             string     `json:"title"`
	Message           string     `json:"message"`
	DiscussionID      *uuid.UUID `json:"discussionId"`
	DiscussionIDSnake *uuid.UUID `json:"discussion_id"`
	ProjectID         *uuid.UUID `json:"projectId"`
	ProjectIDSnake    *uuid.UUID `json:"project_id"`
	RequestID         *uuid.UUID `json:"requestId"`
	RequestIDSnake    *uuid.UUID `json:"request_id"`
	Status            string     `json:"status"`
}

func decodeNotificationPayload(raw []byte) notificationPayload {
	var payload notificationPayload
	_ = json.Unmarshal(raw, &payload)
	if payload.DiscussionID == nil {
		payload.DiscussionID = payload.DiscussionIDSnake
	}
	if payload.ProjectID == nil {
		payload.ProjectID = payload.ProjectIDSnake
	}
	if payload.RequestID == nil {
		payload.RequestID = payload.RequestIDSnake
	}
	return payload
}

func NewNotificationService(notifRepo notificationrepository.NotificationRepository) NotificationService {
	return &notificationService{notifRepo: notifRepo}
}

func (s *notificationService) ListNotifications(userID uuid.UUID, page, limit int) ([]dto.NotificationResponse, int64, error) {
	notifs, total, err := s.notifRepo.ListByUser(userID, page, limit)
	if err != nil {
		return nil, 0, err
	}

	res := make([]dto.NotificationResponse, len(notifs))
	for i, n := range notifs {
		actorName := ""
		payload := decodeNotificationPayload([]byte(n.Payload))
		if n.Actor != nil {
			actorName = n.Actor.FullName
		}

		var actor *dto.NotificationActor
		if n.Actor != nil {
			actor = &dto.NotificationActor{
				ID: n.Actor.ID, FullName: n.Actor.FullName, Role: n.Actor.Role,
				Affiliation: n.Actor.Affiliation, AvatarURL: n.Actor.AvatarURL, AvatarURLSnake: n.Actor.AvatarURL,
			}
		}
		res[i] = dto.NotificationResponse{
			ID:                n.ID,
			Type:              n.Type,
			ActorID:           n.ActorID,
			ActorName:         actorName,
			ResourceType:      n.ResourceType,
			ResourceID:        n.ResourceID,
			Message:           payload.Message,
			Title:             payload.Title,
			Actor:             actor,
			DiscussionID:      payload.DiscussionID,
			DiscussionIDSnake: payload.DiscussionID,
			ProjectID:         payload.ProjectID,
			ProjectIDSnake:    payload.ProjectID,
			RequestID:         payload.RequestID,
			RequestIDSnake:    payload.RequestID,
			Status:            payload.Status,
			ReadAt:            n.ReadAt,
			IsRead:            n.ReadAt != nil,
			IsReadCamel:       n.ReadAt != nil,
			CreatedAt:         n.CreatedAt,
			CreatedAtCamel:    n.CreatedAt,
		}
	}

	return res, total, nil
}

func (s *notificationService) MarkRead(userID uuid.UUID, notifID uuid.UUID) error {
	return s.notifRepo.MarkRead(userID, notifID)
}

func (s *notificationService) MarkAllRead(userID uuid.UUID) error {
	return s.notifRepo.MarkAllRead(userID)
}

func (s *notificationService) CountUnread(userID uuid.UUID) (int64, error) {
	return s.notifRepo.CountUnread(userID)
}

func (s *notificationService) Delete(userID, notifID uuid.UUID) error {
	return s.notifRepo.Delete(userID, notifID)
}

func (s *notificationService) DeleteAll(userID uuid.UUID) error {
	return s.notifRepo.DeleteAll(userID)
}
