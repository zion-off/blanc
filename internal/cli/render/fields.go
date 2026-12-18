package render

import (
	"fmt"
	"io"
	"strings"
)

type Field struct {
	Name  string
	Value string
}

func WriteFields(w io.Writer, fields []Field, aligned bool) error {
	if !aligned {
		return writeMachineFields(w, fields)
	}
	width := 0
	for _, f := range fields {
		width = max(width, len(f.Name))
	}
	indent := strings.Repeat(" ", width+3)
	for _, f := range fields {
		value := strings.ReplaceAll(f.Value, "\n", "\n"+indent)
		line := strings.TrimRight(fmt.Sprintf("%-*s  %s", width+1, f.Name+":", value), " ")
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	return nil
}

var escapeMachine = strings.NewReplacer(`\`, `\\`, "\t", `\t`, "\r", `\r`, "\n", `\n`)

func writeMachineFields(w io.Writer, fields []Field) error {
	for _, f := range fields {
		line := strings.ToLower(strings.ReplaceAll(f.Name, " ", "_")) + "\t" + escapeMachine.Replace(f.Value)
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	return nil
}
