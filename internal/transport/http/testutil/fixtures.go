package testutil

import (
	"time"

	"go-api/internal/domain/port"
	appclock "go-api/internal/infrastructure/clock"

	"github.com/google/uuid"
)

// TestClock is a fixed clock for handler and application tests.
func TestClock() port.Clock {
	return appclock.FixedClock{T: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)}
}

// Stable UUIDs shared across handler tests.
var (
	TestUserID      = uuid.MustParse("01960000-0000-7000-8000-000000000001")
	TestOtherUserID = uuid.MustParse("01960000-0000-7000-8000-000000000006")
	TestProjectID   = uuid.MustParse("01960000-0000-7000-8000-000000000002")
	TestMediaID     = uuid.MustParse("01960000-0000-7000-8000-000000000003")
	TestTimelineID  = uuid.MustParse("01960000-0000-7000-8000-000000000004")
	TestOverrideID  = uuid.MustParse("01960000-0000-7000-8000-000000000005")
)
