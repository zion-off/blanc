package cli

import (
	"fmt"
	"io"
)

func writeWarnings(w io.Writer, warnings []string) {
	for _, warning := range warnings {
		fmt.Fprintf(w, "blanc: warning: %s\n", warning)
	}
}
