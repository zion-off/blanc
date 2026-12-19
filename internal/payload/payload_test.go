package payload_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/payload"
)

func TestFromEvent_ItemHasEveryRecordFieldAndAnEmptyMetaObject(t *testing.T) {
	at := time.Date(2026, 3, 4, 5, 6, 7, 0, time.FixedZone("x", 3600))
	item := domain.Item{ID: 12, ListID: 1, Title: "Write the report", Status: "todo", Rank: "a0", CreatedAt: at, UpdatedAt: at}
	raw, err := json.Marshal(payload.FromEvent(domain.Event{Name: domain.EventItemCreated, At: at, Item: &item}))
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	for _, want := range []string{`"event":"item.created"`, `"time":"2026-03-04T04:06:07Z"`, `"meta":{}`, `"list_id":1`, `"rank":"a0"`, `"created_at":"2026-03-04T04:06:07Z"`} {
		if !strings.Contains(got, want) {
			t.Errorf("payload lacks %s: %s", want, got)
		}
	}
	for _, absent := range []string{`"list":`, `"status":{`, `"previous_status"`} {
		if strings.Contains(got, absent) {
			t.Errorf("payload has %s for an item event: %s", absent, got)
		}
	}
}
