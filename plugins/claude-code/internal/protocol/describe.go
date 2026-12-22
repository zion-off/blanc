package protocol

type Description struct {
	ProtocolVersion int      `json:"protocol_version"`
	Version         string   `json:"version"`
	Subscribe       []string `json:"subscribe,omitempty"`
	Identify        bool     `json:"identify,omitempty"`
}

type Identity struct {
	ID string `json:"id"`
}
