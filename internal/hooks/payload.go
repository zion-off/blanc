package hooks

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

type listPayload struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Assignee string `json:"assignee"`
	Archived bool   `json:"archived"`
	domain.Authorship
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type itemPayload struct {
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

type statusPayload struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Builtin  bool   `json:"builtin"`
}

type eventPayload struct {
	Event          string         `json:"event"`
	Time           time.Time      `json:"time"`
	Author         string         `json:"author"`
	List           *listPayload   `json:"list,omitempty"`
	Item           *itemPayload   `json:"item,omitempty"`
	Status         *statusPayload `json:"status,omitempty"`
	PreviousStatus string         `json:"previous_status,omitempty"`
	PreviousListID int64          `json:"previous_list_id,omitempty"`
}

func encode(e domain.Event) ([]byte, error) {
	p := eventPayload{Event: e.Name, Time: e.At.UTC(), Author: e.Author.String(), PreviousStatus: e.PreviousStatus, PreviousListID: e.PreviousListID}
	if l := e.List; l != nil {
		p.List = &listPayload{
			ID: l.ID, Name: l.Name, Assignee: l.Assignee, Archived: l.Archived, Authorship: l.Authorship,
			CreatedAt: l.CreatedAt.UTC(), UpdatedAt: l.UpdatedAt.UTC(),
		}
	}
	if it := e.Item; it != nil {
		p.Item = &itemPayload{
			ID: it.ID, ListID: it.ListID, Title: it.Title, Notes: it.Notes, Status: it.Status,
			Assignee: it.Assignee, Rank: it.Rank, Authorship: it.Authorship,
			CreatedAt: it.CreatedAt.UTC(), UpdatedAt: it.UpdatedAt.UTC(),
		}
	}
	if s := e.Status; s != nil {
		p.Status = &statusPayload{Key: s.Key, Name: s.Name, Category: string(s.Category), Builtin: s.Builtin}
	}
	return json.Marshal(p)
}

func environment(e domain.Event) []string {
	env := []string{"BLANC_EVENT=" + e.Name, "BLANC_EVENT_AUTHOR=" + e.Author.String(), EnvInHook + "=1"}
	if l := e.List; l != nil {
		env = append(env, "BLANC_LIST_ID="+strconv.FormatInt(l.ID, 10), "BLANC_LIST_NAME="+l.Name)
	}
	if it := e.Item; it != nil {
		env = append(env,
			"BLANC_LIST_ID="+strconv.FormatInt(it.ListID, 10),
			"BLANC_ITEM_ID="+strconv.FormatInt(it.ID, 10),
			"BLANC_ITEM_TITLE="+it.Title,
			"BLANC_ITEM_STATUS="+it.Status,
			"BLANC_ITEM_PREVIOUS_STATUS="+e.PreviousStatus,
		)
	}
	if s := e.Status; s != nil {
		env = append(env, "BLANC_STATUS_KEY="+s.Key)
	}
	return env
}
