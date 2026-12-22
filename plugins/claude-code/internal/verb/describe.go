package verb

import (
	"context"
	"io"

	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
)

type Describe struct{ version string }

func NewDescribe(version string) Describe { return Describe{version: version} }

func (d Describe) Run(_ context.Context, _ []string, _ io.Reader, out io.Writer) error {
	return protocol.Encode(out, protocol.Description{ProtocolVersion: protocol.Version, Version: d.version, Identify: true})
}
