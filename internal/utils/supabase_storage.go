package utils

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"nalakarsa/internal/config"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
)

type supabaseUploadResponse struct {
	Key string `json:"Key"`
}

type supabaseDeleteResponse struct {
	Message string `json:"message"`
}

type supabaseDeleteRequest struct {
	Prefixes []string `json:"prefixes"`
	Paths    []string `json:"paths,omitempty"`
}

type supabaseSignedURL struct {
	SignedURL string `json:"signedURL"`
}

type supabaseStorageObject struct {
	Name      string `json:"name"`
	CreatedAt string `json:"created_at"`
}

// NormalizeSupabaseStorageURL converts Storage API relative URLs into URLs
// that can be used directly by a browser.
func NormalizeSupabaseStorageURL(raw string, cfg *config.Config) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || cfg == nil || cfg.SupabaseURL == "" {
		return raw
	}
	if parsed, err := url.Parse(raw); err == nil && parsed.IsAbs() {
		return raw
	}
	base := strings.TrimRight(cfg.SupabaseURL, "/")
	if strings.HasPrefix(raw, "/storage/v1/") {
		return base + raw
	}
	if strings.HasPrefix(raw, "/object/") {
		return base + "/storage/v1" + raw
	}
	if strings.HasPrefix(raw, "object/") {
		return base + "/storage/v1/" + raw
	}
	return raw
}

func NormalizeSupabasePublicURL(raw, bucket string, cfg *config.Config) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || bucket == "" || cfg == nil || cfg.SupabaseURL == "" {
		return raw
	}
	if parsed, err := url.Parse(raw); err == nil && parsed.IsAbs() {
		return raw
	}
	base := strings.TrimRight(cfg.SupabaseURL, "/")
	if strings.HasPrefix(raw, "/storage/v1/") {
		return base + raw
	}
	if strings.HasPrefix(raw, "/object/") {
		return base + "/storage/v1" + raw
	}
	prefix := "/" + strings.Trim(bucket, "/") + "/"
	if strings.HasPrefix(raw, prefix) {
		return base + "/storage/v1/object/public/" + strings.Trim(bucket, "/") + "/" + strings.TrimPrefix(raw, prefix)
	}
	if strings.HasPrefix(raw, "/users/") || strings.HasPrefix(raw, "users/") {
		return base + "/storage/v1/object/public/" + strings.Trim(bucket, "/") + "/" + strings.TrimPrefix(raw, "/")
	}
	return raw
}

// FindLatestPublicObjectURL finds the newest object below prefix and returns
// its public URL. It is used to recover files uploaded before their URL was
// persisted in the application database.
func FindLatestPublicObjectURL(prefix, bucket string, cfg *config.Config) (string, error) {
	if cfg == nil || cfg.SupabaseURL == "" || cfg.SupabaseServiceRoleKey == "" || bucket == "" {
		return "", errors.New("supabase storage is not configured")
	}

	prefix = strings.Trim(prefix, "/")
	payload, err := json.Marshal(map[string]interface{}{
		"prefix": prefix,
		"limit":  1,
		"offset": 0,
		"sortBy": map[string]string{"column": "created_at", "order": "desc"},
	})
	if err != nil {
		return "", fmt.Errorf("failed to encode storage list request: %w", err)
	}

	endpoint := fmt.Sprintf("%s/storage/v1/object/list/%s", strings.TrimRight(cfg.SupabaseURL, "/"), bucket)
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.SupabaseServiceRoleKey)
	req.Header.Set("apikey", cfg.SupabaseServiceRoleKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to list supabase storage objects: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusBadRequest {
		return "", fmt.Errorf("supabase storage list error (%d): %s", resp.StatusCode, bytes.TrimSpace(body))
	}

	var objects []supabaseStorageObject
	if err := json.Unmarshal(body, &objects); err != nil {
		return "", fmt.Errorf("failed to parse supabase storage list response: %w", err)
	}
	if len(objects) == 0 || strings.TrimSpace(objects[0].Name) == "" {
		return "", nil
	}

	objectPath := strings.Trim(objects[0].Name, "/")
	if prefix != "" && objectPath != prefix && !strings.HasPrefix(objectPath, prefix+"/") {
		objectPath = prefix + "/" + objectPath
	}
	return NormalizeSupabasePublicURL(objectPath, bucket, cfg), nil
}

func parseSupabaseSignedURL(body []byte) (string, error) {
	var list []supabaseSignedURL
	if err := json.Unmarshal(body, &list); err == nil {
		if len(list) > 0 && list[0].SignedURL != "" {
			return list[0].SignedURL, nil
		}
		return "", errors.New("signed URL was not returned")
	}

	var single supabaseSignedURL
	if err := json.Unmarshal(body, &single); err == nil && single.SignedURL != "" {
		return single.SignedURL, nil
	}

	var wrapped struct {
		SignedURLs []supabaseSignedURL `json:"signedURLs"`
	}
	if err := json.Unmarshal(body, &wrapped); err != nil {
		return "", err
	}
	if len(wrapped.SignedURLs) == 0 || wrapped.SignedURLs[0].SignedURL == "" {
		return "", errors.New("signed URL was not returned")
	}
	return wrapped.SignedURLs[0].SignedURL, nil
}

func UploadAssetToSupabase(userID uuid.UUID, category string, fileHeader *multipart.FileHeader, cfg *config.Config) (string, string, error) {
	if cfg.SupabaseURL == "" || cfg.SupabaseServiceRoleKey == "" || cfg.SupabaseAssetBucket == "" {
		return "", "", errors.New("supabase asset storage is not configured")
	}
	normalizedCategory, err := normalizeAssetCategory(category)
	if err != nil {
		return "", "", err
	}
	category = normalizedCategory
	if cfg.SupabaseAssetMaxFileSize > 0 && fileHeader.Size > cfg.SupabaseAssetMaxFileSize {
		return "", "", errors.New("asset file size exceeds the maximum limit")
	}
	contentType := fileHeader.Header.Get("Content-Type")
	if !isAllowedAssetType(contentType) {
		return "", "", errors.New("unsupported asset file type")
	}
	file, err := fileHeader.Open()
	if err != nil {
		return "", "", err
	}
	defer file.Close()
	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	objectPath := fmt.Sprintf("users/%s/%s/%s%s", userID, category, uuid.New(), ext)
	uploadURL := fmt.Sprintf("%s/storage/v1/object/%s/%s", strings.TrimRight(cfg.SupabaseURL, "/"), cfg.SupabaseAssetBucket, objectPath)
	req, err := http.NewRequest(http.MethodPost, uploadURL, file)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.SupabaseServiceRoleKey)
	req.Header.Set("apikey", cfg.SupabaseServiceRoleKey)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("x-upsert", "false")
	req.ContentLength = fileHeader.Size
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return "", "", fmt.Errorf("failed to upload asset: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusBadRequest {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return "", "", fmt.Errorf("supabase asset upload error (%d): %s", resp.StatusCode, bytes.TrimSpace(body))
	}
	publicURL := NormalizeSupabasePublicURL(objectPath, cfg.SupabaseAssetBucket, cfg)
	return objectPath, publicURL, nil
}

func normalizeAssetCategory(category string) (string, error) {
	category = strings.ToLower(strings.Trim(strings.TrimSpace(category), "/"))
	switch category {
	case "":
		return "general", nil
	case "discussion", "discussions":
		return "discussion", nil
	case "avatar", "avatars":
		return "avatars", nil
	case "chat", "general":
		return category, nil
	default:
		return "", errors.New("unsupported asset category; use discussion, chat, avatars, or general")
	}
}

// NormalizeAssetCategoryForRequest validates and normalizes the public asset API category.
func NormalizeAssetCategoryForRequest(category string) (string, error) {
	return normalizeAssetCategory(category)
}

func CreateSignedURL(path, bucket string, cfg *config.Config) (string, error) {
	if cfg.SupabaseURL == "" || cfg.SupabaseServiceRoleKey == "" || bucket == "" {
		return "", errors.New("supabase signed URL storage is not configured")
	}
	payload, err := json.Marshal(map[string]interface{}{"expiresIn": 3600, "paths": []string{path}})
	if err != nil {
		return "", err
	}
	endpoint := fmt.Sprintf("%s/storage/v1/object/sign/%s", strings.TrimRight(cfg.SupabaseURL, "/"), bucket)
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.SupabaseServiceRoleKey)
	req.Header.Set("apikey", cfg.SupabaseServiceRoleKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusBadRequest {
		return "", fmt.Errorf("supabase signed URL error (%d): %s", resp.StatusCode, bytes.TrimSpace(body))
	}
	signedURL, err := parseSupabaseSignedURL(body)
	if err != nil {
		return "", err
	}
	return NormalizeSupabaseStorageURL(signedURL, cfg), nil
}

func isAllowedAssetType(contentType string) bool {
	allowed := map[string]bool{
		"image/jpeg": true, "image/jpg": true, "image/png": true, "image/webp": true,
		"application/pdf": true, "application/msword": true,
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document": true,
		"application/vnd.ms-excel": true,
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":         true,
		"application/vnd.ms-powerpoint":                                             true,
		"application/vnd.openxmlformats-officedocument.presentationml.presentation": true,
		"text/plain": true, "text/csv": true, "application/zip": true, "application/x-zip-compressed": true,
	}
	return allowed[strings.ToLower(strings.TrimSpace(contentType))]
}

func CreateChatSignedURL(path string, cfg *config.Config) (string, error) {
	if cfg.SupabaseURL == "" || cfg.SupabaseServiceRoleKey == "" || cfg.SupabaseChatBucket == "" {
		return "", errors.New("supabase chat storage is not configured")
	}

	payload, err := json.Marshal(map[string]interface{}{
		"expiresIn": 3600,
		"paths":     []string{path},
	})
	if err != nil {
		return "", err
	}

	endpoint := fmt.Sprintf("%s/storage/v1/object/sign/%s", strings.TrimRight(cfg.SupabaseURL, "/"), cfg.SupabaseChatBucket)
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.SupabaseServiceRoleKey)
	req.Header.Set("apikey", cfg.SupabaseServiceRoleKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusBadRequest {
		return "", fmt.Errorf("supabase signed URL error (%d): %s", resp.StatusCode, bytes.TrimSpace(body))
	}

	signedURL, err := parseSupabaseSignedURL(body)
	if err != nil {
		return "", err
	}
	return NormalizeSupabaseStorageURL(signedURL, cfg), nil
}

func UploadChatAttachment(conversationID uuid.UUID, fileHeader *multipart.FileHeader, cfg *config.Config) (string, error) {
	if cfg.SupabaseURL == "" || cfg.SupabaseServiceRoleKey == "" || cfg.SupabaseChatBucket == "" {
		return "", errors.New("supabase chat storage is not configured")
	}

	allowedTypes := map[string]bool{
		"image/jpeg": true, "image/jpg": true, "image/png": true,
		"application/pdf":    true,
		"application/msword": true,
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document": true,
	}
	mimeType := fileHeader.Header.Get("Content-Type")
	if !allowedTypes[mimeType] {
		return "", errors.New("unsupported file type")
	}
	if cfg.SupabaseChatMaxFileSize > 0 && fileHeader.Size > cfg.SupabaseChatMaxFileSize {
		return "", errors.New("file size exceeds the maximum limit")
	}

	file, err := fileHeader.Open()
	if err != nil {
		return "", err
	}
	defer file.Close()

	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	objectPath := fmt.Sprintf("conversations/%s/pending/%s%s", conversationID, uuid.New(), ext)
	baseURL := strings.TrimRight(cfg.SupabaseURL, "/")
	uploadURL := fmt.Sprintf("%s/storage/v1/object/%s/%s", baseURL, cfg.SupabaseChatBucket, objectPath)
	req, err := http.NewRequest(http.MethodPost, uploadURL, file)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.SupabaseServiceRoleKey)
	req.Header.Set("apikey", cfg.SupabaseServiceRoleKey)
	req.Header.Set("Content-Type", mimeType)
	req.Header.Set("x-upsert", "false")
	req.ContentLength = fileHeader.Size

	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to upload chat attachment: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusBadRequest {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return "", fmt.Errorf("supabase chat upload error (%d): %s", resp.StatusCode, bytes.TrimSpace(body))
	}
	return objectPath, nil
}

func UploadAvatarToSupabase(userID uuid.UUID, fileHeader *multipart.FileHeader, cfg *config.Config) (string, error) {
	bucket := supabaseAssetBucket(cfg)
	if cfg.SupabaseURL == "" || cfg.SupabaseServiceRoleKey == "" || bucket == "" {
		return "", errors.New("supabase storage configuration (URL, service role key, or storage bucket) is not configured")
	}

	file, err := fileHeader.Open()
	if err != nil {
		return "", err
	}
	defer file.Close()

	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	if ext == ".jpeg" {
		ext = ".jpg"
	}
	objectPath := fmt.Sprintf("users/%s/avatars/%s%s", userID.String(), userID.String(), ext)

	baseURL := strings.TrimRight(cfg.SupabaseURL, "/")
	uploadURL := fmt.Sprintf("%s/storage/v1/object/%s/%s", baseURL, bucket, objectPath)

	parsedUploadURL, err := url.Parse(uploadURL)
	if err != nil {
		return "", fmt.Errorf("invalid supabase URL: %w", err)
	}
	query := parsedUploadURL.Query()
	query.Set("upsert", "true")
	parsedUploadURL.RawQuery = query.Encode()

	req, err := http.NewRequest(http.MethodPost, parsedUploadURL.String(), file)
	if err != nil {
		return "", fmt.Errorf("failed to create upload request: %w", err)
	}

	contentType := fileHeader.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	req.Header.Set("Authorization", "Bearer "+cfg.SupabaseServiceRoleKey)
	req.Header.Set("apikey", cfg.SupabaseServiceRoleKey)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("x-upsert", "true")
	req.Header.Set("cache-control", "no-cache")
	req.ContentLength = fileHeader.Size

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to upload file to Supabase: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusBadRequest {
		return "", fmt.Errorf("supabase storage error (%d): %s", resp.StatusCode, bytes.TrimSpace(body))
	}

	if len(body) > 0 {
		var parsedResp supabaseUploadResponse
		if err := json.Unmarshal(body, &parsedResp); err != nil {
			return "", fmt.Errorf("failed to parse supabase response: %w", err)
		}
		if parsedResp.Key != "" && parsedResp.Key != objectPath {
			objectPath = parsedResp.Key
		}
	}

	publicURL := fmt.Sprintf("%s/storage/v1/object/public/%s/%s", baseURL, bucket, objectPath)
	return publicURL, nil
}

func supabaseAssetBucket(cfg *config.Config) string {
	if cfg == nil {
		return ""
	}
	if strings.TrimSpace(cfg.SupabaseAssetBucket) != "" {
		return strings.TrimSpace(cfg.SupabaseAssetBucket)
	}
	return strings.TrimSpace(cfg.SupabaseStorageBucket)
}

func CleanupOtherAvatarVariants(userID uuid.UUID, keepURL string, cfg *config.Config) error {
	bucket := supabaseAssetBucket(cfg)
	if cfg.SupabaseURL == "" || cfg.SupabaseServiceRoleKey == "" || bucket == "" {
		return errors.New("supabase storage configuration (URL, service role key, or storage bucket) is not configured")
	}

	baseURL := strings.TrimRight(cfg.SupabaseURL, "/")
	keepPath, err := extractSupabaseObjectPath(keepURL, cfg)
	if err != nil {
		return err
	}

	currentExt := strings.ToLower(filepath.Ext(keepPath))
	var paths []string
	for _, ext := range []string{".jpg", ".jpeg", ".png"} {
		if ext != currentExt {
			paths = append(paths,
				fmt.Sprintf("users/%s/avatars/%s%s", userID.String(), userID.String(), ext),
				fmt.Sprintf("%s%s", userID.String(), ext),
			)
		}
	}
	if len(paths) == 0 {
		return nil
	}

	payload, err := json.Marshal(supabaseDeleteRequest{
		Prefixes: paths,
		Paths:    paths,
	})
	if err != nil {
		return fmt.Errorf("failed to encode delete request: %w", err)
	}

	deleteURL := fmt.Sprintf("%s/storage/v1/object/%s", baseURL, bucket)
	req, err := http.NewRequest(http.MethodDelete, deleteURL, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("failed to create delete request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+cfg.SupabaseServiceRoleKey)
	req.Header.Set("apikey", cfg.SupabaseServiceRoleKey)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to delete old avatar from Supabase: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusBadRequest {
		return fmt.Errorf("supabase bulk delete error (%d): %s", resp.StatusCode, bytes.TrimSpace(body))
	}

	return nil
}

func extractSupabaseObjectPath(avatarURL string, cfg *config.Config) (string, error) {
	parsedAvatarURL, err := url.Parse(avatarURL)
	if err != nil {
		return "", fmt.Errorf("invalid avatar URL: %w", err)
	}

	parsedBaseURL, err := url.Parse(strings.TrimRight(cfg.SupabaseURL, "/"))
	if err != nil {
		return "", fmt.Errorf("invalid supabase URL: %w", err)
	}

	if !strings.EqualFold(parsedAvatarURL.Host, parsedBaseURL.Host) {
		return "", nil
	}

	publicPrefix := fmt.Sprintf("/storage/v1/object/public/%s/", supabaseAssetBucket(cfg))
	if !strings.HasPrefix(parsedAvatarURL.Path, publicPrefix) {
		return "", nil
	}

	objectPath := strings.TrimPrefix(parsedAvatarURL.Path, publicPrefix)
	objectPath, err = url.PathUnescape(objectPath)
	if err != nil {
		return "", fmt.Errorf("failed to decode object path: %w", err)
	}

	return objectPath, nil
}
