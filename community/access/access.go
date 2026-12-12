// Package communityaccess keeps visibility aliases consistent across Community reads.
package communityaccess

import (
	"strings"

	"github.com/google/uuid"
)

// Public is the Go equivalent of the public visibility predicate used for SQL reads.
func Public(visibility string) bool {
	switch strings.ToLower(strings.TrimSpace(visibility)) {
	case "", "open", "public":
		return true
	default:
		return false
	}
}

func Discussion(visibility string, authorID uuid.UUID, viewerID *uuid.UUID) bool {
	return Public(visibility) || (viewerID != nil && *viewerID == authorID)
}

func PublicProject(visibility, status string) bool {
	normalized := strings.ToLower(strings.TrimSpace(status))
	return Public(visibility) && normalized != "draft" && normalized != "archived"
}
