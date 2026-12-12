package conversationroutes

import (
	"nalakarsa/community/handler/conversation"

	"github.com/gin-gonic/gin"
)

func RegisterRoutes(protected *gin.RouterGroup, h *conversationhandler.ConversationHandler) {
	protected.GET("/conversations", h.ListConversations)
	protected.POST("/conversations/direct", h.GetOrCreateDirect)
	protected.POST("/conversations", h.GetOrCreateDirect)
	protected.GET("/conversations/:id/messages", h.ListMessages)
	protected.POST("/conversations/:id/messages", h.SendMessage)
	protected.POST("/conversations/:id/attachments", h.UploadAttachment)
	protected.PATCH("/conversations/:id/read", h.MarkRead)
	protected.DELETE("/conversations/:id", h.DeleteConversation)
	protected.PATCH("/chat/contacts/:id/read", h.MarkRead)
	protected.PATCH("/chat/:id/read", h.MarkRead)
	protected.GET("/chat/contacts", h.ListConversations)
	protected.POST("/chat/start", h.StartChat)
	protected.GET("/chat/contacts/:id/messages", h.ListMessages)
	protected.POST("/chat/contacts/:id/messages", h.SendMessage)
	protected.POST("/chat/contacts/:id/attachments", h.UploadAttachment)
	protected.GET("/chats/groups", h.ListGroupChats)
	protected.GET("/chats/groups/:groupId/messages", h.ListGroupMessages)
	protected.POST("/chats/groups/:groupId/messages", h.SendGroupMessage)
	protected.POST("/chats/groups/:groupId/attachments", h.UploadGroupAttachment)
	protected.PATCH("/chats/groups/:groupId", h.UpdateGroupChat)
	protected.POST("/chats/groups/:groupId/members", h.AddGroupMembers)
	protected.DELETE("/chats/groups/:groupId/members/:memberId", h.RemoveGroupMember)
	protected.PATCH("/chats/groups/:groupId/members/:memberId/role", h.UpdateGroupMemberRole)
	protected.POST("/chats/groups/:groupId/leave", h.LeaveGroup)
	protected.DELETE("/chats/messages/:id", h.DeleteMessage)
	protected.DELETE("/conversations/messages/:id", h.DeleteMessage)
	protected.DELETE("/chat/messages/:id", h.DeleteMessage)
}
