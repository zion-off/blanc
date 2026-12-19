package protocol

import (
	"encoding/json"
	"fmt"
	"io"
)

const Version = 1

func Decode[T any](in io.Reader) (T, error) {
	var value T
	if err := json.NewDecoder(in).Decode(&value); err != nil {
		return value, fmt.Errorf("decode input: %w", err)
	}
	return value, nil
}

func Encode(out io.Writer, value any) error {
	if err := json.NewEncoder(out).Encode(value); err != nil {
		return fmt.Errorf("encode output: %w", err)
	}
	return nil
}
