package wire

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

type ClientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type InitializeParams struct {
	ProtocolVersion int               `json:"protocol_version"`
	Client          ClientInfo        `json:"client"`
	Options         map[string]string `json:"options"`
	BuiltinStatuses []Status          `json:"builtin_statuses"`
}

type Capabilities struct {
	Changes bool `json:"changes"`
}

type InitializeResult struct {
	ProtocolVersion int          `json:"protocol_version"`
	Name            string       `json:"name"`
	Capabilities    Capabilities `json:"capabilities"`
}

type IDParams struct {
	ID int64 `json:"id"`
}

type KeyParams struct {
	Key string `json:"key"`
}

type NameParams struct {
	Name string `json:"name"`
}

type ListParams struct {
	List List `json:"list"`
}

type ListUpdateParams struct {
	List              List      `json:"list"`
	ExpectedUpdatedAt time.Time `json:"expected_updated_at"`
}

type ListResult struct {
	List List `json:"list"`
}

type ListsResult struct {
	Lists []List `json:"lists"`
}

type SummariesResult struct {
	Lists []ListSummary `json:"lists"`
}

type ItemParams struct {
	Item Item `json:"item"`
}

type ItemUpdateParams struct {
	Item              Item      `json:"item"`
	ExpectedUpdatedAt time.Time `json:"expected_updated_at"`
}

type ItemResult struct {
	Item Item `json:"item"`
}

type ByListParams struct {
	ListID int64  `json:"list_id"`
	Filter Filter `json:"filter"`
}

type IDsParams struct {
	IDs []int64 `json:"ids"`
}

type ItemsResult struct {
	Items []Item `json:"items"`
}

type ByListsParams struct {
	Scope  ListScope `json:"scope"`
	Filter Filter    `json:"filter"`
}

type ByListsResult struct {
	Lists []ListItems `json:"lists"`
}

type ItemsCreateParams struct {
	ListID    int64       `json:"list_id"`
	Placement *Placement  `json:"placement,omitempty"`
	Items     []ItemInput `json:"items"`
}

type ItemsUpdateParams struct {
	Updates []ItemUpdate `json:"updates"`
}

type ItemsWrittenResult struct {
	Items    []Item `json:"items"`
	Respaced []Item `json:"respaced"`
}

func ItemsWrittenFromDomain(w domain.ItemsWritten) ItemsWrittenResult {
	return ItemsWrittenResult{Items: ItemsFromDomain(w.Items), Respaced: ItemsFromDomain(w.Respaced)}
}

func (r ItemsWrittenResult) ToDomain() domain.ItemsWritten {
	return domain.ItemsWritten{Items: ItemsToDomain(r.Items), Respaced: ItemsToDomain(r.Respaced)}
}

type StatusParams struct {
	Status Status `json:"status"`
}

type StatusResult struct {
	Status Status `json:"status"`
}

type StatusesResult struct {
	Statuses []Status `json:"statuses"`
}

type SubscribeParams struct {
	SubscriptionID string `json:"subscription_id"`
}

type SubscribeResult struct {
	SubscriptionID string `json:"subscription_id"`
}

type EventParams struct {
	SubscriptionID string `json:"subscription_id"`
	Change         Change `json:"change"`
}

type WatchParams struct {
	SubscriptionID string `json:"subscription_id"`
	Scope          Scope  `json:"scope"`
}

type UnsubscribeParams struct {
	SubscriptionID string `json:"subscription_id"`
}

type Empty struct{}

type CancelParams struct {
	ID json.RawMessage `json:"id"`
}

func NewCancel(id int64) (Message, error) {
	return NewNotification(MethodCancel, CancelParams{ID: json.RawMessage(formatID(id))})
}

func (p CancelParams) Key() string { return strings.TrimSpace(string(p.ID)) }
