package biz

import (
	"strings"

	"github.com/google/uuid"
)

// uuidLength is the length of a UUID with its hyphens.
const uuidLength = 36

// CanonicalID returns a UUID the way the platform writes it, in lower case, and
// any other text as it is. IDs are compared, and used in cache keys, file names
// and as associated data of secrets, so whatever takes one from outside, a
// request or an agent's tool call, passes it through here once.
func CanonicalID(id string) string {
	if len(id) != uuidLength || uuid.Validate(id) != nil {
		return id
	}
	return strings.ToLower(id)
}
