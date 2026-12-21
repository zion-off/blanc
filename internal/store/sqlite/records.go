package sqlite

import (
	"encoding/json"
	"fmt"

	"github.com/zion-off/blanc/internal/domain"
)

// The change log keeps, for a created or updated record, the record as the
// triggers in the migrations saw it right after the change, as JSON with
// the column names as keys. These types decode it.

type listRecord struct {
	ID          int64           `json:"id"`
	Name        string          `json:"name"`
	Assignee    string          `json:"assignee"`
	Archived    int             `json:"archived"`
	AutoArchive int             `json:"auto_archive"`
	AutoDelete  int             `json:"auto_delete"`
	Meta        json.RawMessage `json:"meta"`
	CreatedBy   string          `json:"created_by"`
	UpdatedBy   string          `json:"updated_by"`
	CreatedAt   int64           `json:"created_at"`
	UpdatedAt   int64           `json:"updated_at"`
	ArchivedAt  *int64          `json:"archived_at"`
	ActivityAt  int64           `json:"activity_at"`
}

type itemRecord struct {
	ID        int64           `json:"id"`
	ListID    int64           `json:"list_id"`
	Title     string          `json:"title"`
	Notes     string          `json:"notes"`
	Status    string          `json:"status"`
	Assignee  string          `json:"assignee"`
	Rank      string          `json:"rank"`
	Meta      json.RawMessage `json:"meta"`
	CreatedBy string          `json:"created_by"`
	UpdatedBy string          `json:"updated_by"`
	CreatedAt int64           `json:"created_at"`
	UpdatedAt int64           `json:"updated_at"`
}

type statusRecord struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Builtin  int    `json:"builtin"`
	Position int    `json:"position"`
}

// attachRecord decodes the record of a change row into the field of c that
// matches its entity.
func attachRecord(c *domain.Change, raw []byte) error {
	var err error
	switch c.Entity {
	case domain.EntityList:
		c.List, err = decodeRecord(raw, listRecord.list)
	case domain.EntityItem:
		c.Item, err = decodeRecord(raw, itemRecord.item)
	case domain.EntityStatus:
		c.Status, err = decodeRecord(raw, statusRecord.status)
	}
	if err != nil {
		return fmt.Errorf("decode %s record of change %s %s: %w", c.Entity, c.Op, c.Ref, err)
	}
	return nil
}

func decodeRecord[R, T any](raw []byte, convert func(R) (T, error)) (*T, error) {
	var r R
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	v, err := convert(r)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func (r listRecord) list() (domain.List, error) {
	a, err := decodeAuthorship(string(r.Meta), r.CreatedBy, r.UpdatedBy)
	return domain.List{
		ID: r.ID, Name: r.Name, Assignee: r.Assignee, Archived: r.Archived != 0,
		AutoArchive: r.AutoArchive != 0, AutoDelete: r.AutoDelete != 0, Authorship: a,
		CreatedAt: fromMicro(r.CreatedAt), UpdatedAt: fromMicro(r.UpdatedAt),
		ArchivedAt: fromOptionalMicro(r.ArchivedAt), ActivityAt: fromMicro(r.ActivityAt),
	}, err
}

func (r itemRecord) item() (domain.Item, error) {
	a, err := decodeAuthorship(string(r.Meta), r.CreatedBy, r.UpdatedBy)
	return domain.Item{
		ID: r.ID, ListID: r.ListID, Title: r.Title, Notes: r.Notes, Status: r.Status, Assignee: r.Assignee,
		Rank: r.Rank, Authorship: a, CreatedAt: fromMicro(r.CreatedAt), UpdatedAt: fromMicro(r.UpdatedAt),
	}, err
}

func (r statusRecord) status() (domain.Status, error) {
	return domain.Status{
		Key: r.Key, Name: r.Name, Category: domain.Category(r.Category), Builtin: r.Builtin != 0, Position: r.Position,
	}, nil
}
