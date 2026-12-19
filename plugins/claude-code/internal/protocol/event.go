package protocol

type Before struct {
	Item *Record `json:"item"`
	List *Record `json:"list"`
}

type Event struct {
	Name             string   `json:"event"`
	Author           string   `json:"author"`
	Item             *Record  `json:"item"`
	List             *Record  `json:"list"`
	Before           *Before  `json:"before"`
	Changed          []string `json:"changed"`
	AssigneeID       string   `json:"assignee_id"`
	BeforeAssigneeID string   `json:"before_assignee_id"`
}
