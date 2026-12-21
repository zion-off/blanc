package wire

import (
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

// List is a list record. A write that leaves out auto_archive or
// auto_delete turns it on. archived_at is null while the list is not
// archived; the store keeps it and activity_at, and ignores them in a
// write.
type List struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Assignee    string `json:"assignee"`
	Archived    bool   `json:"archived"`
	AutoArchive *bool  `json:"auto_archive"`
	AutoDelete  *bool  `json:"auto_delete"`
	domain.Authorship
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	ArchivedAt *time.Time `json:"archived_at"`
	ActivityAt time.Time  `json:"activity_at,omitzero"`
}

type ListSummary struct {
	List
	Open   int `json:"open"`
	Active int `json:"active"`
	Closed int `json:"closed"`
}

type Item struct {
	ID       int64  `json:"id"`
	ListID   int64  `json:"list_id"`
	Title    string `json:"title"`
	Notes    string `json:"notes"`
	Status   string `json:"status"`
	Assignee string `json:"assignee"`
	Rank     string `json:"rank"`
	domain.Authorship
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Status struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Builtin  bool   `json:"builtin"`
	Position int    `json:"position"`
}

type Filter struct {
	Statuses []string `json:"statuses,omitempty"`
	Assignee string   `json:"assignee,omitempty"`
	Text     string   `json:"text,omitempty"`
}

// ItemInput is an item to create: the store assigns its id, list and rank.
type ItemInput struct {
	Title    string `json:"title"`
	Notes    string `json:"notes"`
	Status   string `json:"status"`
	Assignee string `json:"assignee"`
	domain.Authorship
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ItemUpdate is one entry of items.update.
type ItemUpdate struct {
	ID                int64     `json:"id"`
	ExpectedUpdatedAt time.Time `json:"expected_updated_at,omitzero"`
	Title             string    `json:"title"`
	Notes             string    `json:"notes"`
	Status            string    `json:"status"`
	Assignee          string    `json:"assignee"`
	domain.Authorship
	UpdatedAt time.Time  `json:"updated_at"`
	ListID    int64      `json:"list_id,omitempty"`
	Placement *Placement `json:"placement,omitempty"`
}

type Placement struct {
	Position string `json:"position"`
	AnchorID int64  `json:"anchor_id,omitempty"`
}

type ListScope struct {
	ListIDs         []int64 `json:"list_ids,omitempty"`
	AllLists        bool    `json:"all_lists,omitempty"`
	IncludeArchived bool    `json:"include_archived,omitempty"`
}

type ListItems struct {
	ListID int64  `json:"list_id"`
	Items  []Item `json:"items"`
}

type Change struct {
	Entity         string  `json:"entity"`
	Op             string  `json:"op"`
	ListID         int64   `json:"list_id"`
	Ref            string  `json:"ref"`
	PreviousListID int64   `json:"previous_list_id,omitempty"`
	List           *List   `json:"list,omitempty"`
	Item           *Item   `json:"item,omitempty"`
	Status         *Status `json:"status,omitempty"`
}

type Scope struct {
	AllLists bool    `json:"all_lists"`
	ListIDs  []int64 `json:"list_ids"`
}

func ListFromDomain(l domain.List) List {
	return List{
		ID: l.ID, Name: l.Name, Assignee: l.Assignee, Archived: l.Archived,
		AutoArchive: &l.AutoArchive, AutoDelete: &l.AutoDelete, Authorship: l.Authorship,
		CreatedAt: l.CreatedAt, UpdatedAt: l.UpdatedAt, ArchivedAt: optionalTime(l.ArchivedAt), ActivityAt: l.ActivityAt,
	}
}

func (l List) ToDomain() domain.List {
	return domain.List{
		ID: l.ID, Name: l.Name, Assignee: l.Assignee, Archived: l.Archived,
		AutoArchive: onUnlessFalse(l.AutoArchive), AutoDelete: onUnlessFalse(l.AutoDelete), Authorship: l.Authorship,
		CreatedAt: l.CreatedAt.UTC(), UpdatedAt: l.UpdatedAt.UTC(), ArchivedAt: timeOrZero(l.ArchivedAt), ActivityAt: l.ActivityAt.UTC(),
	}
}

// onUnlessFalse reads a switch that is on when it is left out.
func onUnlessFalse(v *bool) bool { return v == nil || *v }

// optionalTime is a time that is sent as null, or left out, when it is
// zero.
func optionalTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// timeOrZero reads an optional time, which is zero when it is absent.
func timeOrZero(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return t.UTC()
}

func SummaryFromDomain(s domain.ListSummary) ListSummary {
	return ListSummary{List: ListFromDomain(s.List), Open: s.Open, Active: s.Active, Closed: s.Closed}
}

func (s ListSummary) ToDomain() domain.ListSummary {
	return domain.ListSummary{List: s.List.ToDomain(), Open: s.Open, Active: s.Active, Closed: s.Closed}
}

func ItemFromDomain(it domain.Item) Item {
	return Item{
		ID: it.ID, ListID: it.ListID, Title: it.Title, Notes: it.Notes, Status: it.Status,
		Assignee: it.Assignee, Rank: it.Rank, Authorship: it.Authorship,
		CreatedAt: it.CreatedAt, UpdatedAt: it.UpdatedAt,
	}
}

func (it Item) ToDomain() domain.Item {
	return domain.Item{
		ID: it.ID, ListID: it.ListID, Title: it.Title, Notes: it.Notes, Status: it.Status,
		Assignee: it.Assignee, Rank: it.Rank, Authorship: it.Authorship,
		CreatedAt: it.CreatedAt.UTC(), UpdatedAt: it.UpdatedAt.UTC(),
	}
}

func StatusFromDomain(s domain.Status) Status {
	return Status{Key: s.Key, Name: s.Name, Category: string(s.Category), Builtin: s.Builtin, Position: s.Position}
}

func (s Status) ToDomain() domain.Status {
	return domain.Status{Key: s.Key, Name: s.Name, Category: domain.Category(s.Category), Builtin: s.Builtin, Position: s.Position}
}

func FilterFromDomain(f domain.ItemFilter) Filter {
	return Filter{Statuses: f.Statuses, Assignee: f.Assignee, Text: f.Text}
}

func (f Filter) ToDomain() domain.ItemFilter {
	return domain.ItemFilter{Statuses: f.Statuses, Assignee: f.Assignee, Text: f.Text}
}

func ItemsFromDomain(in []domain.Item) []Item {
	return convertAll(in, ItemFromDomain)
}

func ItemsToDomain(in []Item) []domain.Item {
	return convertAll(in, Item.ToDomain)
}

func ItemInputsFromDomain(in []domain.ItemInput) []ItemInput {
	return convertAll(in, func(it domain.ItemInput) ItemInput {
		return ItemInput{
			Title: it.Title, Notes: it.Notes, Status: it.Status, Assignee: it.Assignee, Authorship: it.Authorship,
			CreatedAt: it.CreatedAt, UpdatedAt: it.UpdatedAt,
		}
	})
}

func ItemInputsToDomain(in []ItemInput) []domain.ItemInput {
	return convertAll(in, func(it ItemInput) domain.ItemInput {
		return domain.ItemInput{
			Title: it.Title, Notes: it.Notes, Status: it.Status, Assignee: it.Assignee, Authorship: it.Authorship,
			CreatedAt: it.CreatedAt.UTC(), UpdatedAt: it.UpdatedAt.UTC(),
		}
	})
}

func ItemUpdatesFromDomain(in []domain.ItemUpdate) []ItemUpdate {
	return convertAll(in, func(u domain.ItemUpdate) ItemUpdate {
		it := u.Item
		return ItemUpdate{
			ID: it.ID, ExpectedUpdatedAt: u.ReadAt, Title: it.Title, Notes: it.Notes, Status: it.Status, Assignee: it.Assignee,
			Authorship: it.Authorship, UpdatedAt: it.UpdatedAt, ListID: it.ListID,
			Placement: convertOptional(u.Placement, PlacementFromDomain),
		}
	})
}

// ItemUpdatesToDomain converts the entries of items.update. An entry with
// an unknown position cannot be converted. It is malformed like the
// entries domain.ValidateItemsUpdate rejects, so it is named only when no
// earlier entry is malformed, as the store would.
func ItemUpdatesToDomain(in []ItemUpdate) ([]domain.ItemUpdate, error) {
	out := make([]domain.ItemUpdate, 0, len(in))
	for i, u := range in {
		update, err := u.toDomain()
		if err != nil {
			return nil, firstMalformed(out, domain.InEntry(i, u.ID, err))
		}
		out = append(out, update)
	}
	return out, nil
}

// firstMalformed is the error of the first malformed entry among the
// converted entries before the one that failed with err, or err.
func firstMalformed(before []domain.ItemUpdate, err error) error {
	if len(before) == 0 {
		return err
	}
	if earlier := domain.ValidateItemsUpdate(before); earlier != nil {
		return earlier
	}
	return err
}

func (u ItemUpdate) toDomain() (domain.ItemUpdate, error) {
	out := domain.ItemUpdate{
		Item: domain.Item{
			ID: u.ID, ListID: u.ListID, Title: u.Title, Notes: u.Notes, Status: u.Status, Assignee: u.Assignee,
			Authorship: u.Authorship, UpdatedAt: u.UpdatedAt.UTC(),
		},
		ReadAt: u.ExpectedUpdatedAt.UTC(),
	}
	if u.Placement != nil {
		at, err := u.Placement.ToDomain()
		if err != nil {
			return domain.ItemUpdate{}, err
		}
		out.Placement = &at
	}
	return out, nil
}

func PlacementFromDomain(p domain.Placement) Placement {
	return Placement{Position: p.Position(), AnchorID: p.AnchorID}
}

func (p Placement) ToDomain() (domain.Placement, error) {
	return domain.ParsePlacement(p.Position, p.AnchorID)
}

func ListScopeFromDomain(s domain.ListScope) ListScope {
	return ListScope{ListIDs: s.ListIDs, AllLists: s.AllLists, IncludeArchived: s.IncludeArchived}
}

func (s ListScope) ToDomain() domain.ListScope {
	return domain.ListScope{ListIDs: s.ListIDs, AllLists: s.AllLists, IncludeArchived: s.IncludeArchived}
}

func ListItemsFromDomain(in []domain.ListItems) []ListItems {
	return convertAll(in, func(l domain.ListItems) ListItems {
		return ListItems{ListID: l.ListID, Items: ItemsFromDomain(l.Items)}
	})
}

func ListItemsToDomain(in []ListItems) []domain.ListItems {
	return convertAll(in, func(l ListItems) domain.ListItems {
		return domain.ListItems{ListID: l.ListID, Items: ItemsToDomain(l.Items)}
	})
}

func ChangeFromDomain(c domain.Change) Change {
	return Change{
		Entity: string(c.Entity), Op: string(c.Op), ListID: c.ListID, Ref: c.Ref, PreviousListID: c.PreviousListID,
		List: convertOptional(c.List, ListFromDomain), Item: convertOptional(c.Item, ItemFromDomain), Status: convertOptional(c.Status, StatusFromDomain),
	}
}

func (c Change) ToDomain() domain.Change {
	return domain.Change{
		Entity: domain.Entity(c.Entity), Op: domain.Op(c.Op), ListID: c.ListID, Ref: c.Ref, PreviousListID: c.PreviousListID,
		List: convertOptional(c.List, List.ToDomain), Item: convertOptional(c.Item, Item.ToDomain), Status: convertOptional(c.Status, Status.ToDomain),
	}
}

// convertAll converts every element, giving an empty slice, never nil, so
// an empty array is sent as [].
func convertAll[T, R any](in []T, convert func(T) R) []R {
	out := make([]R, len(in))
	for i, v := range in {
		out[i] = convert(v)
	}
	return out
}

func convertOptional[T, R any](in *T, convert func(T) R) *R {
	if in == nil {
		return nil
	}
	out := convert(*in)
	return &out
}

func ScopeFromDomain(s domain.ChangeScope) Scope {
	return Scope{AllLists: s.AllLists, ListIDs: append([]int64{}, s.ListIDs...)}
}

func (s Scope) ToDomain() domain.ChangeScope {
	return domain.ChangeScope{AllLists: s.AllLists, ListIDs: s.ListIDs}
}

func StatusesFromDomain(in []domain.Status) []Status {
	return convertAll(in, StatusFromDomain)
}

func StatusesToDomain(in []Status) []domain.Status {
	return convertAll(in, Status.ToDomain)
}
