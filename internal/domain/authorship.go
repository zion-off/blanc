package domain

// Authorship is shared by items and lists. Its JSON names are the ones used
// by the store protocol, the CLI output and the hook payloads.
type Authorship struct {
	Meta      Meta   `json:"meta"`
	CreatedBy Author `json:"created_by"`
	UpdatedBy Author `json:"updated_by"`
}

func (a *Authorship) create(by Author) { a.CreatedBy, a.UpdatedBy = by, by }

func (a *Authorship) touch(by Author) { a.UpdatedBy = by }

func (a *Authorship) amend(p MetaPatch, by Author) error {
	meta, err := a.Meta.With(p)
	if err != nil {
		return err
	}
	a.Meta = meta
	a.touch(by)
	return nil
}
