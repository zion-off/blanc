package domain

// Authorship is shared by items and lists. Its JSON names are the ones used
// by the store protocol, the CLI output and the hook payloads.
type Authorship struct {
	Meta      Meta   `json:"meta"`
	CreatedBy Author `json:"created_by"`
	UpdatedBy Author `json:"updated_by"`
}
