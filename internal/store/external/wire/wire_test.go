package wire_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

var stamp = time.Date(2026, 3, 4, 5, 6, 7, 123456000, time.UTC)

func roundTrip[T any](t *testing.T, in T) T {
	t.Helper()
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return out
}

func author(t *testing.T, raw string) domain.Author {
	t.Helper()
	a, err := domain.ParseAuthor(raw)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestDTORoundTrips(t *testing.T) {
	mark, claude := author(t, "mark:7"), author(t, "claude:abc")
	list := domain.List{
		ID: 4, Name: "Work", Assignee: "sam", Archived: true, AutoArchive: true, AutoDelete: false,
		Authorship: domain.Authorship{Meta: domain.Meta{"mark.run": "7"}, CreatedBy: domain.UserAuthor, UpdatedBy: mark},
		CreatedAt:  stamp, UpdatedAt: stamp.Add(time.Hour), ArchivedAt: stamp.Add(time.Hour), ActivityAt: stamp.Add(2 * time.Hour),
	}
	item := domain.Item{
		ID: 9, ListID: 4, Title: "t", Notes: "n\nmulti", Status: "done", Assignee: "a", Rank: "a0V",
		Authorship: domain.Authorship{Meta: domain.Meta{"claude.session": "abc"}, CreatedBy: domain.UserAuthor, UpdatedBy: claude},
		CreatedAt:  stamp, UpdatedAt: stamp,
	}
	status := domain.Status{Key: "k", Name: "K", Category: domain.CategoryActive, Builtin: true, Position: 7}
	summary := domain.ListSummary{List: list, Open: 1, Active: 2, Closed: 3}
	change := domain.Change{Entity: domain.EntityItem, Op: domain.OpDeleted, ListID: 4, Ref: "9"}
	moved := domain.Change{Entity: domain.EntityItem, Op: domain.OpUpdated, ListID: 4, Ref: "9", PreviousListID: 3, Item: &item}
	listChanged := domain.Change{Entity: domain.EntityList, Op: domain.OpUpdated, ListID: 4, Ref: "4", List: &list}
	statusChanged := domain.Change{Entity: domain.EntityStatus, Op: domain.OpCreated, Ref: "k", Status: &status}
	listScope := domain.ListScope{AllLists: true, IncludeArchived: true}
	lists := []domain.ListItems{{ListID: 4, Items: []domain.Item{item}}, {ListID: 5, Items: []domain.Item{}}}
	written := domain.ItemsWritten{Items: []domain.Item{item}, Respaced: []domain.Item{}}
	scope := domain.ChangeScope{AllLists: true, ListIDs: []int64{1, 2}}
	filter := domain.ItemFilter{Statuses: []string{"todo"}, Assignee: "sam"}

	checks := map[string][2]any{
		"list":          {list, roundTrip(t, wire.ListFromDomain(list)).ToDomain()},
		"item":          {item, roundTrip(t, wire.ItemFromDomain(item)).ToDomain()},
		"status":        {status, roundTrip(t, wire.StatusFromDomain(status)).ToDomain()},
		"summary":       {summary, roundTrip(t, wire.SummaryFromDomain(summary)).ToDomain()},
		"change":        {change, roundTrip(t, wire.ChangeFromDomain(change)).ToDomain()},
		"move":          {moved, roundTrip(t, wire.ChangeFromDomain(moved)).ToDomain()},
		"list change":   {listChanged, roundTrip(t, wire.ChangeFromDomain(listChanged)).ToDomain()},
		"status change": {statusChanged, roundTrip(t, wire.ChangeFromDomain(statusChanged)).ToDomain()},
		"list scope":    {listScope, roundTrip(t, wire.ListScopeFromDomain(listScope)).ToDomain()},
		"list items":    {lists, wire.ListItemsToDomain(roundTrip(t, wire.ListItemsFromDomain(lists)))},
		"written":       {written, roundTrip(t, wire.ItemsWrittenFromDomain(written)).ToDomain()},
		"scope":         {scope, roundTrip(t, wire.ScopeFromDomain(scope)).ToDomain()},
		"filter":        {filter, roundTrip(t, wire.FilterFromDomain(filter)).ToDomain()},
	}
	for name, pair := range checks {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Errorf("%s: got %+v, want %+v", name, pair[1], pair[0])
		}
	}
}

func TestRetentionDTORoundTrips(t *testing.T) {
	seven := 7
	sweep := domain.Sweep{Now: stamp, By: author(t, "mark:7"), ArchiveIdleBefore: stamp.Add(-time.Hour)}
	idle := domain.List{
		ID: 1, Name: "Idle", AutoArchive: true, AutoDelete: true,
		Authorship: domain.Authorship{Meta: domain.Meta{}, CreatedBy: domain.UserAuthor, UpdatedBy: domain.UserAuthor},
		CreatedAt:  stamp, UpdatedAt: stamp, ActivityAt: stamp,
	}
	archived := idle
	archived.SetArchived(true, domain.RetentionAuthor, stamp.Add(time.Hour))
	archived.ActivityAt = archived.UpdatedAt
	old := archived
	old.ID, old.Name = 3, "Old"
	swept := domain.SweepResult{Archived: []domain.ArchivedList{{Before: idle, After: archived}}, Deleted: []domain.List{old}}
	settings := domain.RetentionSettings{ArchiveAfterDays: &seven}
	patch := domain.RetentionPatch{DeleteAfterDays: &seven}
	checks := map[string][2]any{
		"sweep":    {sweep, roundTrip(t, wire.SweepFromDomain(sweep)).ToDomain()},
		"swept":    {swept, roundTrip(t, wire.SweepResultFromDomain(swept)).ToDomain()},
		"settings": {settings, roundTrip(t, wire.RetentionFromDomain(settings)).ToDomain()},
		"patch":    {patch, roundTrip(t, wire.RetentionPatchFromDomain(patch)).ToDomain()},
	}
	for name, pair := range checks {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Errorf("%s: got %+v, want %+v", name, pair[1], pair[0])
		}
	}
}

func TestRetentionDTOsLeaveOutWhatIsNotSet(t *testing.T) {
	sweep, _ := json.Marshal(wire.SweepFromDomain(domain.Sweep{Now: stamp, By: domain.UserAuthor}))
	if want := `{"now":"2026-03-04T05:06:07.123456Z","by":"user"}`; string(sweep) != want {
		t.Errorf("a sweep without cut-offs = %s, want %s", sweep, want)
	}
	swept, _ := json.Marshal(wire.SweepResultFromDomain(domain.SweepResult{}))
	if want := `{"archived":[],"deleted":[]}`; string(swept) != want {
		t.Errorf("an empty sweep result = %s, want %s", swept, want)
	}
	settings, _ := json.Marshal(wire.RetentionFromDomain(domain.RetentionSettings{}))
	if want := `{"archive_after_days":null,"delete_after_days":null}`; string(settings) != want {
		t.Errorf("settings never set = %s, want %s", settings, want)
	}
	patch, _ := json.Marshal(wire.RetentionPatchFromDomain(domain.RetentionPatch{}))
	if string(patch) != `{}` {
		t.Errorf("an empty retention patch = %s, want {}", patch)
	}
}

func TestAListWithoutRetentionFields(t *testing.T) {
	var l wire.List
	if err := json.Unmarshal([]byte(`{"id":1,"name":"Work","archived":false,"meta":{},"created_by":"user","updated_by":"user"}`), &l); err != nil {
		t.Fatal(err)
	}
	got := l.ToDomain()
	if !got.AutoArchive || !got.AutoDelete || !got.ArchivedAt.IsZero() || !got.ActivityAt.IsZero() {
		t.Errorf("a list without retention fields = %+v, want both switches on and no times", got)
	}
	raw, _ := json.Marshal(wire.ListFromDomain(domain.List{Name: "Work"}))
	for _, want := range []string{`"auto_archive":false`, `"auto_delete":false`, `"archived_at":null`} {
		if !bytes.Contains(raw, []byte(want)) {
			t.Errorf("%s does not contain %s", raw, want)
		}
	}
	if bytes.Contains(raw, []byte(`"activity_at"`)) {
		t.Errorf("%s carries an activity_at that was never set", raw)
	}
}

func TestDTOUsesSnakeCaseAndRFC3339(t *testing.T) {
	raw, _ := json.Marshal(wire.ItemFromDomain(domain.Item{ListID: 1, CreatedAt: stamp, UpdatedAt: stamp}))
	for _, want := range []string{`"list_id":1`, `"created_at":"2026-03-04T05:06:07.123456Z"`, `"updated_at"`} {
		if !bytes.Contains(raw, []byte(want)) {
			t.Errorf("%s does not contain %s", raw, want)
		}
	}
	summary, _ := json.Marshal(wire.SummaryFromDomain(domain.ListSummary{Open: 1}))
	if !bytes.Contains(summary, []byte(`"open":1`)) || !bytes.Contains(summary, []byte(`"name"`)) {
		t.Errorf("summary must flatten the list fields: %s", summary)
	}
}

func TestDTOEncodesEmptyMetadataAsObject(t *testing.T) {
	item, _ := json.Marshal(wire.ItemFromDomain(domain.Item{}))
	list, _ := json.Marshal(wire.ListFromDomain(domain.List{}))
	for _, raw := range [][]byte{item, list} {
		if !bytes.Contains(raw, []byte(`"meta":{}`)) {
			t.Errorf("%s must carry an empty meta object, not null", raw)
		}
	}
}

func TestErrorKinds(t *testing.T) {
	cases := []struct {
		err  error
		kind string
		is   error
	}{
		{domain.NotFound("list", "x"), wire.KindNotFound, domain.ErrNotFound},
		{fmt.Errorf("wrapped: %w", domain.AlreadyExists("list", "x")), wire.KindAlreadyExists, domain.ErrAlreadyExists},
		{domain.Invalid("bad"), wire.KindInvalid, domain.ErrInvalid},
		{domain.InUse("status", "x", "3 items"), wire.KindInUse, domain.ErrInUse},
		{domain.Conflict("item", "3"), wire.KindConflict, domain.ErrConflict},
	}
	for _, tc := range cases {
		rpc := wire.ErrorFor(tc.err)
		if rpc.Code != wire.CodeServer || rpc.Data == nil || rpc.Data.Kind != tc.kind {
			t.Errorf("ErrorFor(%v) = %+v, want kind %s", tc.err, rpc, tc.kind)
		}
		back := roundTrip(t, rpc).ToError()
		if !errors.Is(back, tc.is) || back.Error() != tc.err.Error() {
			t.Errorf("round trip of %v = %v (is %v: %v)", tc.err, back, tc.is, errors.Is(back, tc.is))
		}
	}
}

func TestErrorFor_UnknownErrorsAreInternal(t *testing.T) {
	rpc := wire.ErrorFor(errors.New("disk exploded"))
	if rpc.Data.Kind != wire.KindInternal {
		t.Fatalf("kind = %s", rpc.Data.Kind)
	}
	back := rpc.ToError()
	for _, sentinel := range []error{domain.ErrNotFound, domain.ErrAlreadyExists, domain.ErrInvalid, domain.ErrInUse, domain.ErrConflict} {
		if errors.Is(back, sentinel) {
			t.Errorf("internal error must not match %v", sentinel)
		}
	}
}

func TestToError_MethodNotFoundSaysTheMethodIsMissing(t *testing.T) {
	err := (&wire.RPCError{Code: wire.CodeMethodNotFound, Message: "method not found: x"}).ToError()
	if !strings.Contains(err.Error(), "does not implement") || errors.Is(err, domain.ErrNotFound) {
		t.Errorf("got %v, want a missing method and not a domain not-found", err)
	}
	if !strings.Contains(err.Error(), "method not found: x") {
		t.Errorf("message %q drops the backend's message", err)
	}
	other := (&wire.RPCError{Code: wire.CodeInvalidParams, Message: "bad"}).ToError()
	if strings.Contains(other.Error(), "does not implement") {
		t.Errorf("another protocol fault must not look like a missing method: %v", other)
	}
}

func TestBatchErrorsNameTheEntry(t *testing.T) {
	cases := []struct {
		name  string
		err   error
		index int
		id    int64
		kind  error
	}{
		{"the first entry", domain.InEntry(0, 12, domain.Conflict("item", "12")), 0, 12, domain.ErrConflict},
		{"an entry without an id", domain.InEntry(2, 0, domain.Invalid("status \"x\" does not exist")), 2, 0, domain.ErrInvalid},
	}
	for _, tc := range cases {
		rpc := roundTrip(t, wire.ErrorFor(tc.err))
		if rpc.Data == nil || rpc.Data.Index == nil || *rpc.Data.Index != tc.index || rpc.Data.ID != tc.id {
			t.Errorf("%s: data = %+v, want index %d and id %d", tc.name, rpc.Data, tc.index, tc.id)
		}
		var entry *domain.BatchError
		back := rpc.ToError()
		if !errors.As(back, &entry) || entry.Index != tc.index || entry.ID != tc.id || back.Error() != tc.err.Error() || !errors.Is(back, tc.kind) {
			t.Errorf("%s: round trip = %#v", tc.name, back)
		}
	}
	raw, _ := json.Marshal(wire.ErrorFor(domain.InEntry(0, 0, domain.Invalid("bad"))))
	if !bytes.Contains(raw, []byte(`"index":0`)) || bytes.Contains(raw, []byte(`"id"`)) {
		t.Errorf("%s: want index 0 sent and id left out", raw)
	}
	whole, _ := json.Marshal(wire.ErrorFor(domain.Invalid("bad")))
	if bytes.Contains(whole, []byte(`"index"`)) || bytes.Contains(whole, []byte(`"id"`)) {
		t.Errorf("%s: a failure of the whole request names no entry", whole)
	}
}

func TestPlacementsAndUpdates(t *testing.T) {
	for _, at := range []domain.Placement{domain.PlaceTop(), domain.PlaceBottom(), domain.PlaceBefore(3), domain.PlaceAfter(4)} {
		if back := roundTrip(t, wire.PlacementFromDomain(at)).ToDomain(); back != at {
			t.Errorf("placement %+v round trip = %+v", at, back)
		}
	}
	middle := (wire.Placement{Position: "middle"}).ToDomain()
	if err := domain.ValidateItemsCreate(middle, []domain.ItemInput{{Title: "t"}}); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("unknown position: got %v, want the store's check to reject it as invalid", err)
	}
	update := domain.ItemUpdate{
		Item:      domain.Item{ID: 9, ListID: 4, Title: "t", Status: "todo", Authorship: domain.Authorship{Meta: domain.Meta{}, CreatedBy: domain.UserAuthor, UpdatedBy: domain.UserAuthor}, UpdatedAt: stamp},
		ReadAt:    stamp.Add(-time.Second),
		Placement: &domain.Placement{Kind: domain.PlacedAfter, AnchorID: 3},
	}
	back := wire.ItemUpdatesToDomain(roundTrip(t, wire.ItemUpdatesFromDomain([]domain.ItemUpdate{update})))
	if !reflect.DeepEqual(back, []domain.ItemUpdate{update}) {
		t.Errorf("update round trip = %+v; want %+v", back, update)
	}
	if back := wire.ItemUpdatesToDomain([]wire.ItemUpdate{{ID: 9}}); !back[0].ReadAt.IsZero() {
		t.Errorf("an update without expected_updated_at = %+v; want it passed on for the store to reject", back)
	}
	raw, _ := json.Marshal(wire.ItemsWrittenFromDomain(domain.ItemsWritten{}))
	if !bytes.Contains(raw, []byte(`"items":[]`)) || !bytes.Contains(raw, []byte(`"respaced":[]`)) {
		t.Errorf("%s: empty results must be sent as []", raw)
	}
}

func TestTheStoresCheckNamesAnUnknownPositionAfterEarlierMalformedEntries(t *testing.T) {
	stamp := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	middle := &wire.Placement{Position: "middle"}
	for _, c := range []struct {
		what    string
		updates []wire.ItemUpdate
		index   int
		id      int64
	}{
		{"an unknown position first", []wire.ItemUpdate{{ID: 1, ExpectedUpdatedAt: stamp, Placement: middle}, {ID: 2}}, 0, 1},
		{"after a well formed entry", []wire.ItemUpdate{{ID: 1, ExpectedUpdatedAt: stamp}, {ID: 2, ExpectedUpdatedAt: stamp, Placement: middle}}, 1, 2},
		{"after an entry without expected_updated_at", []wire.ItemUpdate{{ID: 1}, {ID: 2, ExpectedUpdatedAt: stamp, Placement: middle}}, 0, 1},
		{"after a repeated id", []wire.ItemUpdate{{ID: 1, ExpectedUpdatedAt: stamp}, {ID: 1, ExpectedUpdatedAt: stamp}, {ID: 2, ExpectedUpdatedAt: stamp, Placement: middle}}, 1, 1},
	} {
		err := domain.ValidateItemsUpdate(wire.ItemUpdatesToDomain(c.updates))
		var entry *domain.BatchError
		if !errors.Is(err, domain.ErrInvalid) || !errors.As(err, &entry) || entry.Index != c.index || entry.ID != c.id {
			t.Errorf("%s: got %v, want invalid naming entry %d, id %d", c.what, err, c.index, c.id)
		}
	}
}

func TestAnExpectedUpdatedAtThatWasNotSetIsLeftOut(t *testing.T) {
	for name, v := range map[string]any{
		"items.update": wire.ItemsUpdateParams{Updates: wire.ItemUpdatesFromDomain([]domain.ItemUpdate{{Item: domain.Item{ID: 1}}})},
		"lists.update": wire.ListUpdateParams{List: wire.List{ID: 1}},
	} {
		raw, _ := json.Marshal(v)
		if bytes.Contains(raw, []byte("expected_updated_at")) {
			t.Errorf("%s: %s sends a zero expected_updated_at, want it left out", name, raw)
		}
	}
}

func TestMessageClassification(t *testing.T) {
	req, _ := wire.NewRequest(7, "lists.all", nil)
	note, _ := wire.NewNotification("changes.watch", wire.WatchParams{SubscriptionID: "s"})
	res, _ := wire.NewResult(json.RawMessage("7"), nil)
	if !req.IsRequest() || req.IsNotification() || req.IsResponse() {
		t.Errorf("request misclassified: %+v", req)
	}
	if !note.IsNotification() || note.IsRequest() {
		t.Errorf("notification misclassified: %+v", note)
	}
	if !res.IsResponse() || string(res.Result) != "null" {
		t.Errorf("response misclassified: %+v", res)
	}
}

func TestEncodeIsOneLine(t *testing.T) {
	req, _ := wire.NewRequest(1, "items.create", wire.ItemsCreateParams{Items: []wire.ItemInput{{Title: "line one\nline two", Notes: "a\r\nb"}}})
	line, err := wire.Encode(req)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(line, []byte("\n")) != 1 || line[len(line)-1] != '\n' {
		t.Errorf("encoded message must be exactly one line: %q", line)
	}
	decoded, err := wire.Decode(line)
	if err != nil {
		t.Fatal(err)
	}
	var params wire.ItemsCreateParams
	if err := wire.DecodeParams(decoded.Params, &params); err != nil || params.Items[0].Title != "line one\nline two" {
		t.Errorf("params = %+v, %v", params, err)
	}
}

func TestDecodeRejectsWrongVersion(t *testing.T) {
	if _, err := wire.Decode([]byte(`{"jsonrpc":"1.0","id":1,"method":"x"}`)); err == nil {
		t.Error("expected an error for jsonrpc 1.0")
	}
	if _, err := wire.Decode([]byte(`not json`)); err == nil {
		t.Error("expected an error for invalid JSON")
	}
}

func TestDecodeParams(t *testing.T) {
	var p wire.IDParams
	if err := wire.DecodeParams(nil, &p); err != nil {
		t.Errorf("absent params must be accepted: %v", err)
	}
	if err := wire.DecodeParams(json.RawMessage("null"), &p); err != nil {
		t.Errorf("null params must be accepted: %v", err)
	}
	err := wire.DecodeParams(json.RawMessage(`"nope"`), &p)
	var rpc *wire.RPCError
	if !errors.As(err, &rpc) || rpc.Code != wire.CodeInvalidParams {
		t.Errorf("got %v, want RPCError -32602", err)
	}
}

func TestNewErrorResponseDefaultsToNullID(t *testing.T) {
	msg := wire.NewErrorResponse(nil, &wire.RPCError{Code: wire.CodeParse, Message: "x"})
	line, _ := wire.Encode(msg)
	if !bytes.Contains(line, []byte(`"id":null`)) {
		t.Errorf("missing null id: %s", line)
	}
}
