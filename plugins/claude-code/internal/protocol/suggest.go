package protocol

type SuggestRequest struct {
	Subject Subject `json:"subject"`
	Query   string  `json:"query"`
}

type Suggestion struct {
	ID     string `json:"id"`
	Label  string `json:"label,omitempty"`
	Detail string `json:"detail,omitempty"`
}

type Suggestions struct {
	Suggestions []Suggestion `json:"suggestions"`
}
