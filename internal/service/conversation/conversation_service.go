package conversationservice

import (
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"strings"
	"time"

	"nalakarsa/internal/common/constant"
	"nalakarsa/internal/config"
	"nalakarsa/internal/dto"
	"nalakarsa/internal/model"
	conversationrepository "nalakarsa/internal/repository/conversation"
	notificationrepository "nalakarsa/internal/repository/notification"
	userrepository "nalakarsa/internal/repository/user"
	"nalakarsa/internal/utils"

	"github.com/google/uuid"
)

type ConversationService interface {
	GetOrCreateDirect(userID uuid.UUID, req dto.CreateDirectConversationRequest) (*dto.ConversationResponse, error)
	StartChat(userID uuid.UUID, req dto.StartChatRequest) (*dto.ConversationResponse, error)
	ListConversations(userID uuid.UUID, page, limit int) ([]dto.ConversationResponse, int64, error)
	ListMessages(userID uuid.UUID, conversationID uuid.UUID, limit int, cursor string) ([]dto.MessageResponse, bool, error)
	SendMessage(userID uuid.UUID, conversationID uuid.UUID, req dto.SendMessageRequest) (*dto.MessageResponse, error)
	UploadAttachment(userID uuid.UUID, conversationID uuid.UUID, file *multipart.FileHeader) (*dto.AttachmentUploadResponse, error)
	MarkRead(userID uuid.UUID, conversationID uuid.UUID) error
	DeleteConversation(userID, conversationID uuid.UUID) error
	ListGroupChats(userID uuid.UUID) ([]dto.GroupChatResponse, error)
	ListGroupMessages(userID uuid.UUID, groupChatID uuid.UUID, page, limit int) ([]dto.GroupMessageResponse, int64, error)
	SendGroupMessage(userID uuid.UUID, groupChatID uuid.UUID, req dto.SendGroupMessageRequest) (*dto.GroupMessageResponse, error)
	UploadGroupAttachment(userID uuid.UUID, groupChatID uuid.UUID, file *multipart.FileHeader) (*dto.AttachmentUploadResponse, error)
	DeleteMessage(userID uuid.UUID, messageID uuid.UUID) error
	UpdateGroupChat(userID, groupChatID uuid.UUID, req dto.UpdateGroupChatRequest) error
	AddGroupMembers(userID, groupChatID uuid.UUID, req dto.GroupMembersRequest) error
	RemoveGroupMember(userID, groupChatID, memberID uuid.UUID) error
	UpdateGroupMemberRole(userID, groupChatID, memberID uuid.UUID, req dto.GroupRoleRequest) error
	LeaveGroup(userID, groupChatID uuid.UUID) error
}

type conversationService struct {
	convRepo  conversationrepository.ConversationRepository
	userRepo  userrepository.UserRepository
	cfg       *config.Config
	notifRepo notificationrepository.NotificationRepository
}

func NewConversationService(convRepo conversationrepository.ConversationRepository, userRepo userrepository.UserRepository, notifRepo notificationrepository.NotificationRepository, cfg *config.Config) ConversationService {
	return &conversationService{convRepo: convRepo, userRepo: userRepo, notifRepo: notifRepo, cfg: cfg}
}

func (s *conversationService) GetOrCreateDirect(userID uuid.UUID, req dto.CreateDirectConversationRequest) (*dto.ConversationResponse, error) {
	cleanID := strings.TrimPrefix(strings.TrimSpace(req.TargetUserID), "user_")
	targetUUID, err := uuid.Parse(cleanID)
	if err != nil {
		return nil, errors.New("invalid target user id format")
	}

	if userID == targetUUID {
		return nil, errors.New("cannot create conversation with yourself")
	}
	target, err := s.userRepo.GetByID(targetUUID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, errors.New("target user not found")
	}
	existing, err := s.convRepo.GetDirectByPair(userID, targetUUID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return s.buildConversationResponse(existing, userID)
	}
	conv := &model.Conversation{
		Type: constant.ConversationTypeDirect,
	}
	if err := s.convRepo.Create(conv); err != nil {
		return nil, err
	}
	if err := s.convRepo.AddMember(&model.ConversationMember{ConversationID: conv.ID, UserID: userID}); err != nil {
		return nil, err
	}
	if err := s.convRepo.AddMember(&model.ConversationMember{ConversationID: conv.ID, UserID: targetUUID}); err != nil {
		return nil, err
	}
	conv, err = s.convRepo.GetByID(conv.ID)
	if err != nil {
		return nil, err
	}

	return s.buildConversationResponse(conv, userID)
}

func (s *conversationService) StartChat(userID uuid.UUID, req dto.StartChatRequest) (*dto.ConversationResponse, error) {
	targetUserID, err := s.resolveTargetUserID(req.Name, req.Role)
	if err != nil {
		return nil, err
	}
	return s.GetOrCreateDirect(userID, dto.CreateDirectConversationRequest{
		TargetUserID: targetUserID.String(),
	})
}
func (s *conversationService) resolveTargetUserID(name, role string) (uuid.UUID, error) {
	cleanName := strings.TrimSpace(name)
	cleanRole := strings.TrimSpace(role)

	users, _, err := s.userRepo.ListUsers(cleanName, cleanRole, 1, 10)
	if err != nil {
		return uuid.Nil, err
	}
	if len(users) == 0 {
		return uuid.Nil, errors.New("target user not found")
	}

	candidates := make([]model.User, 0, len(users))
	for _, u := range users {
		if strings.EqualFold(strings.TrimSpace(u.FullName), cleanName) {
			candidates = append(candidates, u)
		}
	}

	switch len(candidates) {
	case 0:
		return uuid.Nil, errors.New("target user not found by exact name")
	case 1:
		return candidates[0].ID, nil
	default:
		return uuid.Nil, errors.New("multiple users found for the provided name and role, use conversations/direct with user id")
	}
}

func (s *conversationService) ListConversations(userID uuid.UUID, page, limit int) ([]dto.ConversationResponse, int64, error) {
	convs, total, err := s.convRepo.ListByUser(userID, page, limit)
	if err != nil {
		return nil, 0, err
	}

	res := make([]dto.ConversationResponse, len(convs))
	for i, c := range convs {
		r, err := s.buildConversationResponse(&c, userID)
		if err != nil {
			continue
		}
		res[i] = *r
	}

	return res, total, nil
}

func (s *conversationService) ListMessages(userID uuid.UUID, conversationID uuid.UUID, limit int, cursor string) ([]dto.MessageResponse, bool, error) {
	member, err := s.convRepo.GetMember(conversationID, userID)
	if err != nil {
		return nil, false, err
	}
	if member == nil {
		return nil, false, errors.New("not a member of this conversation")
	}

	if limit <= 0 {
		limit = 20
	}

	messages, err := s.convRepo.ListMessages(conversationID, limit+1, cursor)
	if err != nil {
		return nil, false, err
	}

	hasMore := len(messages) > limit
	if hasMore {
		messages = messages[:limit]
	}

	res := make([]dto.MessageResponse, len(messages))
	conversation, err := s.convRepo.GetByID(conversationID)
	if err != nil || conversation == nil {
		return nil, false, errors.New("conversation not found")
	}
	readAtByUser := make(map[uuid.UUID]time.Time)
	for _, conversationMember := range conversation.Members {
		lastRead, readErr := s.convRepo.GetLastReadMessage(conversationID, conversationMember.UserID)
		if readErr != nil {
			return nil, false, readErr
		}
		if lastRead != nil {
			readAtByUser[conversationMember.UserID] = lastRead.CreatedAt
		}
	}
	for i, m := range messages {
		sender := "them"
		if m.SenderID == userID {
			sender = "me"
		}
		isRead := false
		if sender == "me" {
			isRead = true
			for _, conversationMember := range conversation.Members {
				if conversationMember.UserID != userID {
					readAt, exists := readAtByUser[conversationMember.UserID]
					isRead = exists && !readAt.Before(m.CreatedAt)
					if !isRead {
						break
					}
				}
			}
		} else if readAt, exists := readAtByUser[userID]; exists {
			isRead = !readAt.Before(m.CreatedAt)
		}
		res[i] = dto.MessageResponse{
			ID: m.ID, Sender: sender, Text: m.Body, Time: m.CreatedAt,
			TimeLabel: formatMessageTime(m.CreatedAt), IsRead: isRead,
			Status: messageStatus(sender, isRead),
		}
		if m.AttachmentPath != "" {
			res[i].Attachment = s.buildAttachmentResponse(m.AttachmentPath, m.AttachmentName, m.AttachmentMimeType, m.AttachmentSize, m.AttachmentType)
		}
	}

	return res, hasMore, nil
}

func (s *conversationService) SendMessage(userID uuid.UUID, conversationID uuid.UUID, req dto.SendMessageRequest) (*dto.MessageResponse, error) {
	member, err := s.convRepo.GetMember(conversationID, userID)
	if err != nil {
		return nil, err
	}
	if member == nil {
		return nil, errors.New("not a member of this conversation")
	}
	if clientID := strings.TrimSpace(req.ClientMessageID); clientID != "" {
		existing, lookupErr := s.convRepo.GetMessageByClientID(conversationID, userID, clientID)
		if lookupErr != nil {
			return nil, lookupErr
		}
		if existing != nil {
			return &dto.MessageResponse{ID: existing.ID, ConversationID: existing.ConversationID, SenderID: &existing.SenderID, ClientMessageID: existing.ClientMessageID, Sender: "me", Text: existing.Body, Time: existing.CreatedAt, TimeLabel: formatMessageTime(existing.CreatedAt), Status: "sent", IsRead: true}, nil
		}
	}

	if strings.TrimSpace(req.AttachmentPath) == "" {
		req.AttachmentPath = strings.TrimSpace(req.AttachmentURL)
		if req.AttachmentPath == "" {
			req.AttachmentPath = strings.TrimSpace(req.FileURL)
		}
	}
	text := req.Text
	if text == "" {
		text = req.Body // fallback
	}
	if strings.TrimSpace(text) == "" && strings.TrimSpace(req.AttachmentPath) == "" {
		return nil, errors.New("message text or attachment is required")
	}
	req.AttachmentMimeType, req.AttachmentType = dto.NormalizeAttachmentMetadata(req.AttachmentMimeType, req.AttachmentType)
	if req.AttachmentPath != "" && !strings.HasPrefix(req.AttachmentPath, "http://") && !strings.HasPrefix(req.AttachmentPath, "https://") {
		prefix := fmt.Sprintf("conversations/%s/pending/", conversationID)
		if !strings.HasPrefix(req.AttachmentPath, prefix) {
			return nil, errors.New("attachment does not belong to this conversation")
		}
	}
	msg := &model.Message{
		ConversationID:     conversationID,
		SenderID:           userID,
		ClientMessageID:    strings.TrimSpace(req.ClientMessageID),
		Body:               text,
		Status:             "sent",
		AttachmentPath:     req.AttachmentPath,
		AttachmentName:     req.AttachmentName,
		AttachmentMimeType: req.AttachmentMimeType,
		AttachmentSize:     req.AttachmentSize,
		AttachmentType:     req.AttachmentType,
	}

	if err := s.convRepo.CreateMessage(msg); err != nil {
		return nil, err
	}
	_ = s.convRepo.UpdateLastMessageAt(conversationID)
	s.notifyConversationMembers(conversationID, userID, msg)

	sender := "them"
	if msg.SenderID == userID {
		sender = "me"
	}

	response := &dto.MessageResponse{
		ID: msg.ID, ConversationID: msg.ConversationID, SenderID: &msg.SenderID, ClientMessageID: msg.ClientMessageID, Sender: sender, Text: msg.Body, Time: msg.CreatedAt,
		TimeLabel: formatMessageTime(msg.CreatedAt), Status: "sent", IsRead: false,
	}
	if msg.AttachmentPath != "" {
		response.Attachment = s.buildAttachmentResponse(msg.AttachmentPath, msg.AttachmentName, msg.AttachmentMimeType, msg.AttachmentSize, msg.AttachmentType)
	}
	firebasePath := fmt.Sprintf("chats/direct/%s/messages/%s", conversationID.String(), msg.ID.String())
	utils.SetToFirebaseRealtime(firebasePath, response, s.cfg)

	return response, nil
}

func (s *conversationService) UploadAttachment(userID uuid.UUID, conversationID uuid.UUID, file *multipart.FileHeader) (*dto.AttachmentUploadResponse, error) {
	member, err := s.convRepo.GetMember(conversationID, userID)
	if err != nil {
		return nil, err
	}
	if member == nil {
		return nil, errors.New("not a member of this conversation")
	}

	path, err := utils.UploadChatAttachment(conversationID, file, s.cfg)
	if err != nil {
		return nil, err
	}
	attachmentType := "file"
	if strings.HasPrefix(file.Header.Get("Content-Type"), "image/") {
		attachmentType = "image"
	}
	return &dto.AttachmentUploadResponse{
		Path: path, URL: s.signedURL(path), Name: file.Filename, MimeType: file.Header.Get("Content-Type"),
		Size: file.Size, Type: attachmentType,
	}, nil
}

func (s *conversationService) signedURL(path string) string {
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	url, err := utils.CreateChatSignedURL(path, s.cfg)
	if err != nil {
		return ""
	}
	return url
}

func (s *conversationService) buildAttachmentResponse(path, name, mimeType string, size int64, attachmentType string) *dto.AttachmentResponse {
	return &dto.AttachmentResponse{
		Path: path, URL: s.signedURL(path), Name: name,
		MimeType: mimeType, Size: size, Type: attachmentType,
	}
}

func (s *conversationService) MarkRead(userID uuid.UUID, conversationID uuid.UUID) error {
	member, err := s.convRepo.GetMember(conversationID, userID)
	if err != nil {
		return err
	}
	if member == nil {
		return errors.New("not a member of this conversation")
	}
	messages, err := s.convRepo.ListMessages(conversationID, 1, "")
	if err != nil {
		return err
	}
	if len(messages) == 0 {
		return nil
	}

	return s.convRepo.UpdateLastRead(conversationID, userID, messages[0].ID)
}

func (s *conversationService) DeleteConversation(userID, conversationID uuid.UUID) error {
	member, err := s.convRepo.GetMember(conversationID, userID)
	if err != nil {
		return err
	}
	if member == nil {
		return errors.New("not a member of this conversation")
	}
	return s.convRepo.DeleteConversationMember(conversationID, userID)
}

func (s *conversationService) groupOwner(userID, groupChatID uuid.UUID) (*model.GroupChat, error) {
	gc, err := s.convRepo.GetGroupChatByID(groupChatID)
	if err != nil {
		return nil, err
	}
	if gc == nil {
		return nil, errors.New("group chat not found")
	}
	if gc.Project == nil || gc.Project.OwnerID != userID {
		return nil, errors.New("only the project owner can manage this group chat")
	}
	return gc, nil
}

func (s *conversationService) UpdateGroupChat(userID, groupChatID uuid.UUID, req dto.UpdateGroupChatRequest) error {
	gc, err := s.groupOwner(userID, groupChatID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(req.Title) != "" {
		gc.Title = strings.TrimSpace(req.Title)
	}
	if req.Description != "" {
		gc.Description = req.Description
	}
	return s.convRepo.UpdateGroupChat(gc)
}

func (s *conversationService) AddGroupMembers(userID, groupChatID uuid.UUID, req dto.GroupMembersRequest) error {
	if _, err := s.groupOwner(userID, groupChatID); err != nil {
		return err
	}
	for _, memberID := range req.MemberIDs {
		if memberID == uuid.Nil {
			continue
		}
		if err := s.convRepo.AddGroupMember(&model.GroupChatMember{GroupChatID: groupChatID, UserID: memberID, Role: "Collaboration Partner"}); err != nil {
			return err
		}
	}
	return nil
}

func (s *conversationService) RemoveGroupMember(userID, groupChatID, memberID uuid.UUID) error {
	if _, err := s.groupOwner(userID, groupChatID); err != nil {
		return err
	}
	if userID == memberID {
		return errors.New("group owner cannot remove itself; use leave only as a member")
	}
	return s.convRepo.RemoveGroupMember(groupChatID, memberID)
}

func (s *conversationService) UpdateGroupMemberRole(userID, groupChatID, memberID uuid.UUID, req dto.GroupRoleRequest) error {
	if _, err := s.groupOwner(userID, groupChatID); err != nil {
		return err
	}
	return s.convRepo.UpdateGroupMemberRole(groupChatID, memberID, strings.TrimSpace(req.Role))
}

func (s *conversationService) LeaveGroup(userID, groupChatID uuid.UUID) error {
	gc, err := s.convRepo.GetGroupChatByID(groupChatID)
	if err != nil {
		return err
	}
	if gc == nil {
		return errors.New("group chat not found")
	}
	return s.convRepo.RemoveGroupMember(gc.ID, userID)
}

func (s *conversationService) buildConversationResponse(conv *model.Conversation, currentUserID uuid.UUID) (*dto.ConversationResponse, error) {
	var name, role, avatar string
	for _, m := range conv.Members {
		if m.UserID != currentUserID {
			name = m.User.FullName
			role = m.User.Role
			avatar = m.User.AvatarURL
			break
		}
	}
	var lastMessageText string
	var lastMessageTime *time.Time
	messages, err := s.convRepo.ListMessages(conv.ID, 1, "")
	if err == nil && len(messages) > 0 {
		lastMessageText = messages[0].Body
		lastMessageTime = &messages[0].CreatedAt
	}
	unreadCount, _ := s.convRepo.CountUnread(conv.ID, currentUserID)

	return &dto.ConversationResponse{
		ID:                 conv.ID,
		Name:               name,
		Role:               role,
		Avatar:             avatar,
		LastMessage:        lastMessageText,
		LastMessageText:    lastMessageText,
		LastMessagePreview: lastMessageText,
		LastMessageTime:    lastMessageTime,
		UnreadCount:        unreadCount,
	}, nil
}

func (s *conversationService) notifyConversationMembers(conversationID, senderID uuid.UUID, message *model.Message) {
	if s.notifRepo == nil {
		return
	}
	conversation, err := s.convRepo.GetByID(conversationID)
	if err != nil || conversation == nil {
		return
	}
	sender, _ := s.userRepo.GetByID(senderID)
	senderName := "New message"
	if sender != nil && sender.FullName != "" {
		senderName = sender.FullName
	}
	payload, _ := json.Marshal(map[string]string{
		"title":   "New message",
		"message": fmt.Sprintf("%s sent you a new message", senderName),
		"preview": message.Body,
	})
	for _, member := range conversation.Members {
		if member.UserID == senderID {
			continue
		}
		recipientID := member.UserID
		notification := &model.Notification{
			UserID: recipientID, Type: constant.TypeMessage,
			ActorID: &senderID, ResourceType: constant.ResourceConversation,
			ResourceID: &conversationID, Payload: string(payload),
		}
		_ = s.notifRepo.Create(notification)
		utils.PushToFirebaseRealtime(fmt.Sprintf("notifications/%s", recipientID), map[string]interface{}{
			"type": constant.TypeMessage, "notification_id": notification.ID,
			"conversation_id": conversationID, "message_id": message.ID,
		}, s.cfg)
	}
}

func messageStatus(sender string, isRead bool) string {
	if sender == "me" && isRead {
		return "read"
	}
	return "sent"
}

func formatMessageTime(value time.Time) string {
	now := time.Now()
	localValue := value.Local()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	messageDate := time.Date(localValue.Year(), localValue.Month(), localValue.Day(), 0, 0, 0, 0, now.Location())
	if messageDate.Equal(today) {
		return localValue.Format("15:04")
	}
	if messageDate.Equal(today.AddDate(0, 0, -1)) {
		return "Kemarin " + localValue.Format("15:04")
	}
	if localValue.Year() == now.Year() {
		return localValue.Format("02 Jan 15:04")
	}
	return localValue.Format("02 Jan 2006 15:04")
}

func (s *conversationService) ListGroupChats(userID uuid.UUID) ([]dto.GroupChatResponse, error) {
	groupChats, err := s.convRepo.ListGroupChatsByUser(userID)
	if err != nil {
		return nil, err
	}

	res := make([]dto.GroupChatResponse, len(groupChats))
	for i, gc := range groupChats {
		var members []dto.GroupChatMemberResponse
		for _, m := range gc.Members {
			name := m.User.FullName
			if name == "" {
				name = m.User.FirstName + " " + m.User.LastName
			}
			members = append(members, dto.GroupChatMemberResponse{
				ID:        m.User.ID,
				Name:      strings.TrimSpace(name),
				Role:      m.Role,
				AvatarURL: m.User.AvatarURL,
			})
		}

		res[i] = dto.GroupChatResponse{
			ID:              gc.ID,
			TopicID:         gc.TopicID,
			ProjectID:       gc.ProjectID,
			Title:           gc.Title,
			Badge:           gc.Badge,
			LastMessage:     gc.LastMessage,
			LastMessageTime: gc.LastMessageTime,
			CreatedAt:       gc.CreatedAt,
			Members:         members,
		}
	}

	return res, nil
}

func (s *conversationService) ListGroupMessages(userID uuid.UUID, groupChatID uuid.UUID, page, limit int) ([]dto.GroupMessageResponse, int64, error) {
	gc, err := s.convRepo.GetGroupChatByID(groupChatID)
	if err != nil {
		return nil, 0, err
	}
	if gc == nil {
		return nil, 0, errors.New("group chat not found")
	}

	isMember, err := s.convRepo.IsGroupChatMember(gc.ID, userID)
	if err != nil {
		return nil, 0, err
	}
	if !isMember {
		return nil, 0, errors.New("unauthorized to view messages in this group chat")
	}

	messages, total, err := s.convRepo.ListGroupMessages(gc.ID, page, limit)
	if err != nil {
		return nil, 0, err
	}

	res := make([]dto.GroupMessageResponse, len(messages))
	for i, m := range messages {
		var senderName, senderRole, senderAvatar string
		if m.Sender != nil {
			senderName = m.Sender.FullName
			senderRole = m.Sender.Role
			senderAvatar = m.Sender.AvatarURL
		} else if m.IsSystemMessage {
			senderName = "Nalakarsa"
			senderRole = "System"
		}

		res[i] = dto.GroupMessageResponse{
			ID:              m.ID,
			GroupChatID:     m.GroupChatID,
			SenderID:        m.SenderID,
			SenderName:      senderName,
			SenderRole:      senderRole,
			SenderAvatar:    senderAvatar,
			IsSystemMessage: m.IsSystemMessage,
			Content:         m.Content,
			CreatedAt:       m.CreatedAt,
		}
		if m.AttachmentPath != "" {
			res[i].Attachment = s.buildAttachmentResponse(m.AttachmentPath, m.AttachmentName, m.AttachmentMimeType, m.AttachmentSize, m.AttachmentType)
		}
	}

	return res, total, nil
}

func (s *conversationService) SendGroupMessage(userID uuid.UUID, groupChatID uuid.UUID, req dto.SendGroupMessageRequest) (*dto.GroupMessageResponse, error) {
	if strings.TrimSpace(req.AttachmentPath) == "" {
		req.AttachmentPath = strings.TrimSpace(req.AttachmentURL)
		if req.AttachmentPath == "" {
			req.AttachmentPath = strings.TrimSpace(req.FileURL)
		}
	}
	content := strings.TrimSpace(req.Content)
	if content == "" {
		content = strings.TrimSpace(req.Text)
	}
	if content == "" {
		content = strings.TrimSpace(req.Message)
	}
	if content == "" {
		content = strings.TrimSpace(req.Body)
	}
	if content == "" && strings.TrimSpace(req.AttachmentPath) == "" {
		return nil, errors.New("message content is required")
	}

	gc, err := s.convRepo.GetGroupChatByID(groupChatID)
	if err != nil {
		return nil, err
	}
	if gc == nil {
		return nil, errors.New("group chat not found")
	}

	isMember, err := s.convRepo.IsGroupChatMember(gc.ID, userID)
	if err != nil {
		return nil, err
	}
	if !isMember {
		return nil, errors.New("unauthorized to send messages to this group chat")
	}
	if gc.Project != nil && strings.EqualFold(strings.TrimSpace(gc.Project.Status), "COMPLETED") {
		return nil, errors.New("completed project collaboration chat is read-only")
	}
	if clientID := strings.TrimSpace(req.ClientMessageID); clientID != "" {
		existing, lookupErr := s.convRepo.GetGroupMessageByClientID(gc.ID, userID, clientID)
		if lookupErr != nil {
			return nil, lookupErr
		}
		if existing != nil {
			return &dto.GroupMessageResponse{ID: existing.ID, ClientMessageID: existing.ClientMessageID, GroupChatID: existing.GroupChatID, SenderID: existing.SenderID, Content: existing.Content, CreatedAt: existing.CreatedAt}, nil
		}
	}
	if req.AttachmentPath != "" && !strings.HasPrefix(req.AttachmentPath, "http://") && !strings.HasPrefix(req.AttachmentPath, "https://") {
		prefix := fmt.Sprintf("conversations/%s/pending/", gc.ID)
		if !strings.HasPrefix(req.AttachmentPath, prefix) {
			return nil, errors.New("attachment does not belong to this group chat")
		}
	}
	req.AttachmentMimeType, req.AttachmentType = dto.NormalizeAttachmentMetadata(req.AttachmentMimeType, req.AttachmentType)

	sender, err := s.userRepo.GetByID(userID)
	if err != nil || sender == nil {
		return nil, errors.New("sender user not found")
	}

	msg := model.GroupMessage{
		GroupChatID:        gc.ID,
		SenderID:           &userID,
		ClientMessageID:    strings.TrimSpace(req.ClientMessageID),
		IsSystemMessage:    false,
		Content:            content,
		AttachmentPath:     req.AttachmentPath,
		AttachmentName:     req.AttachmentName,
		AttachmentMimeType: req.AttachmentMimeType,
		AttachmentSize:     req.AttachmentSize,
		AttachmentType:     req.AttachmentType,
	}

	if err := s.convRepo.CreateGroupMessage(&msg); err != nil {
		return nil, err
	}

	_ = s.convRepo.UpdateGroupChatLastMessage(gc.ID, content)
	s.notifyGroupMembers(gc, userID, &msg)

	response := &dto.GroupMessageResponse{
		ID:              msg.ID,
		ClientMessageID: msg.ClientMessageID,
		GroupChatID:     msg.GroupChatID,
		SenderID:        msg.SenderID,
		SenderName:      sender.FullName,
		SenderRole:      sender.Role,
		SenderAvatar:    sender.AvatarURL,
		IsSystemMessage: false,
		Content:         msg.Content,
		CreatedAt:       msg.CreatedAt,
	}
	if msg.AttachmentPath != "" {
		response.Attachment = s.buildAttachmentResponse(msg.AttachmentPath, msg.AttachmentName, msg.AttachmentMimeType, msg.AttachmentSize, msg.AttachmentType)
	}
	firebasePath := fmt.Sprintf("chats/groups/%s/messages/%s", gc.ID.String(), msg.ID.String())
	utils.SetToFirebaseRealtime(firebasePath, response, s.cfg)

	return response, nil
}

func (s *conversationService) notifyGroupMembers(groupChat *model.GroupChat, senderID uuid.UUID, message *model.GroupMessage) {
	if s.notifRepo == nil || groupChat == nil {
		return
	}
	senderName := "New message"
	if message.Sender != nil && message.Sender.FullName != "" {
		senderName = message.Sender.FullName
	} else if sender, _ := s.userRepo.GetByID(senderID); sender != nil && sender.FullName != "" {
		senderName = sender.FullName
	}
	payload, _ := json.Marshal(map[string]string{
		"title":   "New group message",
		"message": fmt.Sprintf("%s sent a new message in %s", senderName, groupChat.Title),
		"preview": message.Content,
	})
	for _, member := range groupChat.Members {
		if member.UserID == senderID {
			continue
		}
		recipientID := member.UserID
		notification := &model.Notification{
			UserID: recipientID, Type: constant.TypeMessage,
			ActorID: &senderID, ResourceType: constant.ResourceGroupChat,
			ResourceID: &groupChat.ID, Payload: string(payload),
		}
		_ = s.notifRepo.Create(notification)
		utils.PushToFirebaseRealtime(fmt.Sprintf("notifications/%s", recipientID), map[string]interface{}{
			"type": constant.TypeMessage, "notification_id": notification.ID,
			"group_chat_id": groupChat.ID, "message_id": message.ID,
		}, s.cfg)
	}
}

func (s *conversationService) UploadGroupAttachment(userID uuid.UUID, groupChatID uuid.UUID, file *multipart.FileHeader) (*dto.AttachmentUploadResponse, error) {
	gc, err := s.convRepo.GetGroupChatByID(groupChatID)
	if err != nil {
		return nil, err
	}
	if gc == nil {
		return nil, errors.New("group chat not found")
	}
	isMember, err := s.convRepo.IsGroupChatMember(gc.ID, userID)
	if err != nil {
		return nil, err
	}
	if !isMember {
		return nil, errors.New("unauthorized to upload attachment to this group chat")
	}
	if gc.Project != nil && strings.EqualFold(strings.TrimSpace(gc.Project.Status), "COMPLETED") {
		return nil, errors.New("completed project collaboration chat is read-only")
	}

	path, err := utils.UploadChatAttachment(gc.ID, file, s.cfg)
	if err != nil {
		return nil, err
	}
	attachmentType := "file"
	if strings.HasPrefix(file.Header.Get("Content-Type"), "image/") {
		attachmentType = "image"
	}
	return &dto.AttachmentUploadResponse{Path: path, URL: s.signedURL(path), Name: file.Filename, MimeType: file.Header.Get("Content-Type"), Size: file.Size, Type: attachmentType}, nil
}

func (s *conversationService) DeleteMessage(userID uuid.UUID, messageID uuid.UUID) error {
	msg, err := s.convRepo.GetMessageByID(messageID)
	if err == nil && msg != nil {
		if msg.SenderID != userID {
			return errors.New("unauthorized: you can only delete your own messages")
		}

		if err := s.convRepo.DeleteMessage(msg.ID); err != nil {
			return err
		}
		firebasePath := fmt.Sprintf("chats/direct/%s/messages/%s", msg.ConversationID.String(), msg.ID.String())
		utils.DeleteFromFirebaseRealtime(firebasePath, s.cfg)

		return nil
	}
	gmsg, err := s.convRepo.GetGroupMessageByID(messageID)
	if err == nil && gmsg != nil {
		if gmsg.SenderID == nil || *gmsg.SenderID != userID {
			return errors.New("unauthorized: you can only delete your own messages")
		}

		if err := s.convRepo.DeleteGroupMessage(gmsg.ID); err != nil {
			return err
		}
		firebasePath := fmt.Sprintf("chats/groups/%s/messages/%s", gmsg.GroupChatID.String(), gmsg.ID.String())
		utils.DeleteFromFirebaseRealtime(firebasePath, s.cfg)

		return nil
	}

	return errors.New("message not found")
}
