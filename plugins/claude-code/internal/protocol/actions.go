package protocol

type ActionInput struct {
	Prompt  string `json:"prompt"`
	Default string `json:"default,omitempty"`
}

type Action struct {
	ID    string       `json:"id"`
	Label string       `json:"label"`
	Input *ActionInput `json:"input,omitempty"`
}

type ActionsRequest struct {
	Subject Subject `json:"subject"`
}

type Actions struct {
	Actions []Action `json:"actions"`
}

type RunRequest struct {
	Subject Subject `json:"subject"`
	Input   string  `json:"input"`
}

type RunResult struct {
	Message string `json:"message,omitempty"`
}
