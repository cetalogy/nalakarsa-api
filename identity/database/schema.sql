ALTER TABLE refresh_tokens ADD CONSTRAINT fk_refresh_tokens_user
    FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_expires_at ON refresh_tokens (expires_at);

ALTER TABLE user_followers ADD CONSTRAINT fk_user_followers_follower
    FOREIGN KEY (follower_id) REFERENCES users (id) ON DELETE CASCADE;
ALTER TABLE user_followers ADD CONSTRAINT fk_user_followers_following
    FOREIGN KEY (following_id) REFERENCES users (id) ON DELETE CASCADE;

ALTER TABLE user_topics ADD CONSTRAINT fk_user_topics_user
    FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE;
ALTER TABLE user_topics ADD CONSTRAINT fk_topics_users
    FOREIGN KEY (topic_id) REFERENCES topics (id) ON DELETE CASCADE;

ALTER TABLE user_skills ADD CONSTRAINT fk_user_skills_user
    FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE;
ALTER TABLE user_skills ADD CONSTRAINT fk_user_skills_skill
    FOREIGN KEY (skill_id) REFERENCES skills (id) ON DELETE CASCADE;

CREATE FUNCTION identity_public_profile(profile users, removed boolean) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
    SELECT jsonb_build_object(
        'id', profile.id,
        'full_name', COALESCE(public_user.full_name, ''),
        'first_name', COALESCE(public_user.first_name, ''),
        'last_name', COALESCE(public_user.last_name, ''),
        'prefix_title', COALESCE(public_user.prefix_title, ''),
        'suffix_title', COALESCE(public_user.suffix_title, ''),
        'role', COALESCE(public_user.role, ''),
        'affiliation', COALESCE(public_user.affiliation, ''),
        'location', COALESCE(public_user.location, ''),
        'avatar_url', COALESCE(public_user.avatar_url, ''),
        'expertise', COALESCE(public_user.expertise, ''),
        'deleted', removed
    )
    FROM (SELECT (CASE WHEN removed THEN NULL::users ELSE profile END).*) AS public_user;
$$;

CREATE FUNCTION identity_enqueue_profile() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    payload jsonb;
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.deleted_at IS NOT NULL THEN
            RETURN NULL;
        END IF;
        payload := identity_public_profile(OLD, true);
    ELSE
        payload := identity_public_profile(NEW, NEW.deleted_at IS NOT NULL);
        IF TG_OP = 'UPDATE' AND payload = identity_public_profile(OLD, OLD.deleted_at IS NOT NULL) THEN
            RETURN NULL;
        END IF;
    END IF;

    INSERT INTO service_outbox (destination, kind, aggregate_key, payload) VALUES
        ('community', 'profile.changed.v1', payload->>'id', payload),
        ('timeline', 'profile.changed.v1', payload->>'id', payload);
    RETURN NULL;
END;
$$;

CREATE TRIGGER identity_profile_changed
AFTER INSERT OR UPDATE OR DELETE ON users
FOR EACH ROW EXECUTE FUNCTION identity_enqueue_profile();

CREATE FUNCTION identity_enqueue_follow(follower_id uuid, followed_id uuid, is_following boolean) RETURNS void
LANGUAGE sql AS $$
    INSERT INTO service_outbox (destination, kind, aggregate_key, payload)
    SELECT destination,
        'follow.changed.v1',
        follower_id::text || ':' || followed_id::text,
        jsonb_build_object('follower_id', follower_id, 'following_id', followed_id, 'following', is_following)
    FROM (VALUES ('community'), ('timeline')) AS peers(destination);
$$;

CREATE FUNCTION identity_enqueue_follow_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND (OLD.follower_id, OLD.following_id) = (NEW.follower_id, NEW.following_id) THEN
        RETURN NULL;
    END IF;
    IF TG_OP <> 'INSERT' THEN
        PERFORM identity_enqueue_follow(OLD.follower_id, OLD.following_id, false);
    END IF;
    IF TG_OP <> 'DELETE' THEN
        PERFORM identity_enqueue_follow(NEW.follower_id, NEW.following_id, true);
    END IF;
    RETURN NULL;
END;
$$;

CREATE TRIGGER identity_follow_changed
AFTER INSERT OR UPDATE OF follower_id, following_id OR DELETE ON user_followers
FOR EACH ROW EXECUTE FUNCTION identity_enqueue_follow_change();
