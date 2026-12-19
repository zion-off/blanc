package uuid_test

import (
	"regexp"
	"testing"

	"github.com/zion-off/blanc/plugins/claude-code/internal/uuid"
)

func TestNew_IsAVersion4UUIDAndDiffersEachTime(t *testing.T) {
	pattern := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	first, second := uuid.New(), uuid.New()
	if !pattern.MatchString(first) || first == second {
		t.Errorf("ids = %s, %s", first, second)
	}
}
