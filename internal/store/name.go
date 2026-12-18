package store

import "strings"

func IsBareName(backend string) bool {
	return backend != "" && backend != "." && backend != ".." && !strings.ContainsAny(backend, `/\`)
}
