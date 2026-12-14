package notificationservice

import (
	"testing"

	"github.com/google/uuid"
)

func TestDecodeNotificationPayloadSupportsSnakeCase(t *testing.T) {
	discussionID := uuid.New()
	payload := decodeNotificationPayload([]byte(`{"message":"New request","discussion_id":"` + discussionID.String() + `","status":"PENDING"}`))
	if payload.DiscussionID == nil || *payload.DiscussionID != discussionID {
		t.Fatalf("discussion_id was not decoded: %#v", payload.DiscussionID)
	}
	if payload.Message != "New request" || payload.Status != "PENDING" {
		t.Fatalf("unexpected payload: %#v", payload)
	}
}
