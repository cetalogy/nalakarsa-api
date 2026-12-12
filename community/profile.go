package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	communitymodel "nalakarsa/community/model"
	identitymodel "nalakarsa/identity/model"
	userrepository "nalakarsa/identity/repository/user"
	"nalakarsa/internal/common/constant"
	"nalakarsa/internal/servicebus"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func updateProjection(tx *gorm.DB, profile communitymodel.ProfileProjection, eventID int64) error {
	if profile.Deleted {
		if eventID == 0 {
			// Leave a local deletion marker even on a cache miss.
			return tx.Exec(`INSERT INTO users (id, deleted_at) VALUES (?, now()) ON CONFLICT (id) DO NOTHING`, profile.ID).Error
		}
		return tx.Exec(`
			INSERT INTO users (id, deleted_at, last_event_id) VALUES (?, now(), ?)
			ON CONFLICT (id) DO UPDATE SET full_name = '', first_name = '', last_name = '', prefix_title = '',
				suffix_title = '', role = '', affiliation = '', location = '', avatar_url = '', expertise = '',
				deleted_at = EXCLUDED.deleted_at, last_event_id = EXCLUDED.last_event_id
			WHERE users.last_event_id < EXCLUDED.last_event_id`, profile.ID, eventID).Error
	}

	statement := `INSERT INTO users (
		id, full_name, first_name, last_name, prefix_title, suffix_title, role, affiliation, location, avatar_url, expertise, last_event_id
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (id) `
	if eventID == 0 {
		statement += "DO NOTHING"
	} else {
		statement += `DO UPDATE SET full_name = EXCLUDED.full_name, first_name = EXCLUDED.first_name, last_name = EXCLUDED.last_name,
			prefix_title = EXCLUDED.prefix_title, suffix_title = EXCLUDED.suffix_title, role = EXCLUDED.role,
			affiliation = EXCLUDED.affiliation, location = EXCLUDED.location, avatar_url = EXCLUDED.avatar_url,
			expertise = EXCLUDED.expertise, deleted_at = NULL, last_event_id = EXCLUDED.last_event_id
			WHERE users.last_event_id < EXCLUDED.last_event_id`
	}
	return tx.Exec(statement, profile.ID, profile.FullName, profile.FirstName, profile.LastName,
		profile.PrefixTitle, profile.SuffixTitle, profile.Role, profile.Affiliation, profile.Location,
		profile.AvatarURL, profile.Expertise, eventID).Error
}

func consumeEvent(tx *gorm.DB, event servicebus.Event) error {
	switch event.Kind {
	case "profile.changed.v1":
		var profile communitymodel.ProfileProjection
		if err := json.Unmarshal(event.Payload, &profile); err != nil {
			return err
		}
		if profile.ID == uuid.Nil {
			return errors.New("missing profile ID")
		}
		return updateProjection(tx, profile, event.ID)
	case "follow.changed.v1":
		var follow struct {
			FollowerID  uuid.UUID `json:"follower_id"`
			FollowingID uuid.UUID `json:"following_id"`
			Following   bool      `json:"following"`
		}
		if err := json.Unmarshal(event.Payload, &follow); err != nil {
			return err
		}
		if follow.FollowerID == uuid.Nil || follow.FollowingID == uuid.Nil || follow.FollowerID == follow.FollowingID {
			return errors.New("invalid follow IDs")
		}
		if !follow.Following {
			return nil
		}

		var actor communitymodel.ProfileProjection
		err := tx.First(&actor, "id = ?", follow.FollowerID).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		name := actor.FullName
		if name == "" {
			name = "Someone"
		}
		payload, err := json.Marshal(map[string]string{
			"title":   "New Follower",
			"message": name + " is now following you",
		})
		if err != nil {
			return err
		}
		return tx.Create(&communitymodel.Notification{
			UserID: follow.FollowingID, Type: constant.TypeFollow, ActorID: &follow.FollowerID,
			ResourceType: constant.ResourceUser, ResourceID: &follow.FollowerID, Payload: string(payload),
		}).Error
	default:
		return fmt.Errorf("unsupported Community event %q", event.Kind)
	}
}

type profileReader struct {
	db     *gorm.DB
	local  userrepository.UserRepository
	url    string
	token  string
	client *http.Client
}

func (r *profileReader) ListUsers(search, role string, page, limit int) ([]identitymodel.User, int64, error) {
	return r.local.ListUsers(search, role, page, limit)
}

func (r *profileReader) GetByID(id uuid.UUID) (*identitymodel.User, error) {
	return r.getByID(context.Background(), id)
}

func (r *profileReader) getByID(ctx context.Context, id uuid.UUID) (*identitymodel.User, error) {
	db := r.db.WithContext(ctx)
	var user identitymodel.User
	err := db.Unscoped().First(&user, "id = ?", id).Error
	if err == nil {
		if user.DeletedAt.Valid {
			return nil, nil
		}
		return &user, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if r.url == "" || r.token == "" {
		return nil, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(r.url, "/")+"/internal/v1/profiles/"+url.PathEscape(id.String()), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+r.token)
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("identity profile returned HTTP %d", resp.StatusCode)
	}
	var profile communitymodel.ProfileProjection
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&profile); err != nil {
		return nil, err
	}
	if profile.ID != id {
		return nil, errors.New("identity profile ID mismatch")
	}
	if err := updateProjection(db, profile, 0); err != nil {
		return nil, err
	}
	// Read back the projection so a concurrently received event wins.
	return r.local.GetByID(id)
}

func (r *profileReader) hydrateActor(c *gin.Context) {
	if c.Request.Method == http.MethodPost || c.Request.Method == http.MethodPatch {
		if id, ok := c.Get("user_id"); ok {
			// A valid JWT authorizes writes during an Identity outage. Missing
			// display fields can be filled when the projection catches up.
			_, _ = r.getByID(c.Request.Context(), id.(uuid.UUID))
		}
	}
	c.Next()
}
