package feed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

const communityVisibilityTimeout = time.Second

type visibilityRef struct {
	Kind string    `json:"kind"`
	ID   uuid.UUID `json:"id"`
}

type visibilityRequest struct {
	Items []visibilityRef `json:"items"`
}

type visibleItem struct {
	visibilityRef
	UpdatedAt time.Time `json:"updated_at"`
}

type visibilityResponse struct {
	Items []visibleItem `json:"items"`
}

type visibilityClient struct {
	url    string
	token  string
	client *http.Client
}

func newVisibilityClient(baseURL, token string) visibilityClient {
	return visibilityClient{
		url:   strings.TrimRight(baseURL, "/"),
		token: token,
		client: &http.Client{
			Timeout: communityVisibilityTimeout,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (v visibilityClient) filter(ctx context.Context, items []feedItem) ([]feedItem, error) {
	request := visibilityRequest{}
	for _, item := range items {
		if item.Kind != publicationKind {
			request.Items = append(request.Items, visibilityRef{Kind: item.Kind, ID: item.ID})
		}
	}
	if len(request.Items) == 0 {
		return items, nil
	}
	if v.url == "" || v.token == "" {
		return nil, errors.New("community visibility endpoint is not configured")
	}
	body, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.url+"/internal/v1/feed/visible", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+v.token)
	res, err := v.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("community visibility returned HTTP %d", res.StatusCode)
	}
	var response visibilityResponse
	if err := json.NewDecoder(io.LimitReader(res.Body, 64*1024)).Decode(&response); err != nil {
		return nil, err
	}
	visible := make(map[visibilityRef]time.Time, len(response.Items))
	for _, item := range response.Items {
		visible[item.visibilityRef] = item.UpdatedAt
	}

	allowed := make([]feedItem, 0, len(items))
	for _, item := range items {
		updatedAt := visible[visibilityRef{Kind: item.Kind, ID: item.ID}]
		if item.Kind == publicationKind || (!updatedAt.IsZero() && updatedAt.Equal(item.UpdatedAt)) {
			allowed = append(allowed, item)
		}
	}
	return allowed, nil
}
