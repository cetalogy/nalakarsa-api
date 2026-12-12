package boot

import "testing"

func TestTimelineRequiresOnlyItsOwnPeerCredentials(t *testing.T) {
	t.Setenv("IDENTITY_TO_TIMELINE_TOKEN", "from-identity")
	t.Setenv("COMMUNITY_TO_TIMELINE_TOKEN", "from-community")
	t.Setenv("TIMELINE_TO_COMMUNITY_TOKEN", "to-community")
	t.Setenv("COMMUNITY_BASE_URL", "http://community:8080")
	targets, err := serviceSettings("timeline", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 0 {
		t.Fatal("timeline should not dispatch outbox events")
	}
}

func TestCommunityDeliversOnlyWithItsCredentialForTimeline(t *testing.T) {
	t.Setenv("IDENTITY_TO_COMMUNITY_TOKEN", "from-identity")
	t.Setenv("TIMELINE_TO_COMMUNITY_TOKEN", "from-timeline")
	t.Setenv("COMMUNITY_TO_TIMELINE_TOKEN", "to-timeline")
	t.Setenv("COMMUNITY_TO_IDENTITY_TOKEN", "to-identity")
	t.Setenv("IDENTITY_BASE_URL", "https://identity.internal")
	t.Setenv("TIMELINE_BASE_URL", "http://timeline:8080")
	if _, err := serviceSettings("community", true); err == nil {
		t.Fatal("production requires a secure origin")
	}
	targets, err := serviceSettings("community", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 1 || targets["timeline"].Token != "to-timeline" {
		t.Fatal("wrong outbox credentials")
	}
}
