package render

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
)

type Table struct {
	Headers []string
	Rows    [][]string
}

func (t Table) Write(w io.Writer, aligned bool) error {
	if !aligned {
		return t.writeTabSeparated(w)
	}
	tw := tabwriter.NewWriter(w, 0, 8, 2, ' ', 0)
	upper := make([]string, len(t.Headers))
	for i, h := range t.Headers {
		upper[i] = strings.ToUpper(h)
	}
	fmt.Fprintln(tw, strings.Join(upper, "\t"))
	for _, row := range t.Rows {
		fmt.Fprintln(tw, strings.Join(oneLine(row), "\t"))
	}
	return tw.Flush()
}

func (t Table) writeTabSeparated(w io.Writer) error {
	for _, row := range t.Rows {
		if _, err := fmt.Fprintln(w, strings.Join(oneLine(row), "\t")); err != nil {
			return err
		}
	}
	return nil
}

var singleLine = strings.NewReplacer("\t", " ", "\r", " ", "\n", " ")

func oneLine(cells []string) []string {
	out := make([]string, len(cells))
	for i, c := range cells {
		out[i] = singleLine.Replace(c)
	}
	return out
}
