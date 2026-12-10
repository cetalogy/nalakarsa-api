package dto

import (
	"encoding/json"
	"testing"
)

func TestSendGroupMessageRequestAcceptsCommonMessageAliases(t *testing.T) {
	var req SendGroupMessageRequest
	if err := json.Unmarshal([]byte(`{"message":"hello","clientMessageId":"m-1"}`), &req); err != nil {
		t.Fatalf("unmarshal request: %v", err)
	}
	if req.Message != "hello" {
		t.Fatalf("message alias = %q, want hello", req.Message)
	}
	if req.ClientMessageID != "m-1" {
		t.Fatalf("client message id = %q, want m-1", req.ClientMessageID)
	}
}

func TestSendGroupMessageRequestAcceptsStringAttachmentSize(t *testing.T) {
	var req SendGroupMessageRequest
	if err := json.Unmarshal([]byte(`{"content":"file","attachment_size":"22600"}`), &req); err != nil {
		t.Fatalf("unmarshal request: %v", err)
	}
	if req.AttachmentSize != 22600 {
		t.Fatalf("attachment size = %d, want 22600", req.AttachmentSize)
	}
}

func TestSendGroupMessageRequestAcceptsHumanReadableAttachmentSize(t *testing.T) {
	var req SendGroupMessageRequest
	if err := json.Unmarshal([]byte(`{"content":"file","attachment_size":"0.02 MB"}`), &req); err != nil {
		t.Fatalf("unmarshal request: %v", err)
	}
	if req.AttachmentSize != 20972 {
		t.Fatalf("attachment size = %d, want 20972 bytes", req.AttachmentSize)
	}
}

func TestNormalizeAttachmentMetadataMovesMIMETypeOutOfAttachmentType(t *testing.T) {
	mimeType, attachmentType := NormalizeAttachmentMetadata("", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	if mimeType != "application/vnd.openxmlformats-officedocument.wordprocessingml.document" {
		t.Fatalf("mime type = %q", mimeType)
	}
	if attachmentType != "file" {
		t.Fatalf("attachment type = %q, want file", attachmentType)
	}
}
