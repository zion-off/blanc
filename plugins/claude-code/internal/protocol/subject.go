package protocol

type Record struct {
	ID       int64             `json:"id"`
	ListID   int64             `json:"list_id"`
	Title    string            `json:"title"`
	Name     string            `json:"name"`
	Notes    string            `json:"notes"`
	Status   string            `json:"status"`
	Assignee string            `json:"assignee"`
	Rank     string            `json:"rank"`
	Archived bool              `json:"archived"`
	Meta     map[string]string `json:"meta"`
}

type Kind string

const (
	KindItem Kind = "item"
	KindList Kind = "list"
)

type Subject struct {
	Kind       Kind    `json:"kind"`
	Item       *Record `json:"item"`
	List       *Record `json:"list"`
	AssigneeID string  `json:"assignee_id"`
}

func (s Subject) Record() (string, *Record) {
	if s.Item != nil {
		return "item", s.Item
	}
	return "list", s.List
}
