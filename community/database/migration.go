package database

import (
	"fmt"

	"nalakarsa/community/model"

	"gorm.io/gorm"
)

func Migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(
		&model.ProfileProjection{},
		&model.Discussion{}, &model.DiscussionReply{}, &model.DiscussionVote{},
		&model.Connection{}, &model.Project{}, &model.ProjectMember{}, &model.ProjectApplication{},
		&model.ProjectMilestone{}, &model.CollaborationRequest{},
		&model.Conversation{}, &model.ConversationMember{}, &model.Message{},
		&model.GroupChat{}, &model.GroupChatMember{}, &model.GroupMessage{}, &model.Notification{},
	); err != nil {
		return err
	}
	// Foreign keys only connect Community-owned domain records. Identity IDs
	// remain usable during replication gaps and do not cascade on profile deletion.
	for _, fk := range []struct{ table, column, target, action string }{
		{"discussion_replies", "discussion_id", "discussions", "CASCADE"},
		{"discussion_votes", "discussion_id", "discussions", "CASCADE"},
		{"project_members", "project_id", "projects", "CASCADE"},
		{"project_applications", "project_id", "projects", "CASCADE"},
		{"project_milestones", "project_id", "projects", "CASCADE"},
		{"collaboration_requests", "project_id", "projects", "SET NULL"},
		{"collaboration_requests", "discussion_id", "discussions", "SET NULL"},
		{"conversation_members", "conversation_id", "conversations", "CASCADE"},
		{"messages", "conversation_id", "conversations", "CASCADE"},
		{"group_chats", "topic_id", "discussions", "SET NULL"},
		{"group_chats", "project_id", "projects", "SET NULL"},
		{"group_chat_members", "group_chat_id", "group_chats", "CASCADE"},
		{"group_messages", "group_chat_id", "group_chats", "CASCADE"},
	} {
		statement := fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s_%s_fkey FOREIGN KEY (%s) REFERENCES %s(id) ON DELETE %s",
			fk.table, fk.table, fk.column, fk.column, fk.target, fk.action)
		if err := db.Exec(statement).Error; err != nil {
			return err
		}
	}

	for _, statement := range []string{
		"CREATE INDEX idx_notifications_user_created ON notifications (user_id, created_at DESC)",
		"CREATE INDEX idx_messages_conversation_created ON messages (conversation_id, created_at DESC)",
		"CREATE INDEX idx_connections_requester_status ON connections (requester_id, status)",
		"CREATE INDEX idx_connections_addressee_status ON connections (addressee_id, status)",
		"CREATE UNIQUE INDEX idx_connections_unordered_pair ON connections (LEAST(requester_id, addressee_id), GREATEST(requester_id, addressee_id))",
		feedPolicy,
		feedProducer,
		"CREATE TRIGGER discussion_feed_outbox AFTER INSERT OR UPDATE OR DELETE ON discussions FOR EACH ROW EXECUTE FUNCTION publish_community_feed('discussion', 'user_id')",
		"CREATE TRIGGER project_feed_outbox AFTER INSERT OR UPDATE OR DELETE ON projects FOR EACH ROW EXECUTE FUNCTION publish_community_feed('project', 'owner_id')",
	} {
		if err := db.Exec(statement).Error; err != nil {
			return err
		}
	}
	return nil
}

// Feed eligibility is shared by the transactional producer and the current
// visibility check. Directory/detail views also show completed public content.
const feedPolicy = `CREATE FUNCTION community_feed_visible(kind text, visibility text, status text, deleted_at timestamptz)
RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
	SELECT deleted_at IS NULL
	   AND lower(trim(visibility)) IN ('', 'open', 'public')
	   AND CASE kind
		WHEN 'discussion' THEN lower(trim(status)) = 'open'
		WHEN 'project' THEN lower(trim(status)) IN ('open', 'active', 'in_review', 'in_progress',
			'partner confirmed', 'mitra terkonfirmasi', 'sedang berjalan')
		ELSE false
	   END
$$`

const feedProducer = `CREATE FUNCTION publish_community_feed() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
	item jsonb;
	visible boolean;
BEGIN
	IF TG_OP = 'DELETE' THEN
		item := to_jsonb(OLD);
		visible := false;
	ELSE
		item := to_jsonb(NEW);
		IF TG_OP = 'UPDATE' AND
			ROW(OLD.title, OLD.description, OLD.category, OLD.visibility, OLD.status, OLD.updated_at, OLD.deleted_at)
			IS NOT DISTINCT FROM
			ROW(NEW.title, NEW.description, NEW.category, NEW.visibility, NEW.status, NEW.updated_at, NEW.deleted_at)
		THEN
			RETURN NEW;
		END IF;
		visible := community_feed_visible(TG_ARGV[0], NEW.visibility, NEW.status, NEW.deleted_at);
	END IF;

	INSERT INTO service_outbox (destination, kind, aggregate_key, payload)
	VALUES ('timeline', TG_ARGV[0] || '.changed.v1', item->>'id', jsonb_build_object(
		'id', item->'id',
		'author_id', item->TG_ARGV[1],
		'title', CASE WHEN visible THEN item->>'title' ELSE '' END,
		'summary', CASE WHEN visible THEN left(item->>'description', 500) ELSE '' END,
		'category', CASE WHEN visible THEN item->>'category' ELSE '' END,
		'visibility', item->'visibility',
		'status', item->'status',
		'created_at', item->'created_at',
		'updated_at', item->'updated_at',
		'deleted', NOT visible
	));
	RETURN NULL;
END
$$`
