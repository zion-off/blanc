package domain

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"unicode/utf8"
)

const (
	MaxMetaKeys     = 32
	MaxMetaKeyLen   = 64
	MaxMetaValueLen = 1024
)

type Meta map[string]string

type MetaPatch struct {
	Set   Meta
	Unset []string
}

func (p MetaPatch) Empty() bool { return len(p.Set) == 0 && len(p.Unset) == 0 }

func (m Meta) MarshalJSON() ([]byte, error) {
	if m == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(map[string]string(m))
}

func (m Meta) Keys() []string { return slices.Sorted(maps.Keys(m)) }

func (m Meta) With(p MetaPatch) (Meta, error) {
	if p.Empty() {
		return m, nil
	}
	next := make(Meta, len(m)+len(p.Set))
	maps.Copy(next, m)
	for _, key := range p.Unset {
		if err := ValidateMetaKey(key); err != nil {
			return nil, err
		}
		if _, both := p.Set[key]; both {
			return nil, Invalid("metadata key %q is both set and removed", key)
		}
		delete(next, key)
	}
	for _, key := range p.Set.Keys() {
		value := p.Set[key]
		if err := ValidateMetaKey(key); err != nil {
			return nil, err
		}
		if err := validMetaValue(key, value); err != nil {
			return nil, err
		}
		next[key] = value
	}
	if len(next) > MaxMetaKeys {
		return nil, Invalid("metadata must have at most %d keys", MaxMetaKeys)
	}
	return next, nil
}

func ValidateMetaKey(key string) error {
	if key == "" || len(key) > MaxMetaKeyLen {
		return Invalid("metadata key %q must be 1 to %d characters", key, MaxMetaKeyLen)
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		alnum := c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
		if !alnum && (i == 0 || c != '.' && c != '_' && c != '-') {
			return Invalid("metadata key %q may only use lowercase letters, digits, '.', '_' and '-', and must start with a letter or digit", key)
		}
	}
	return nil
}

func validMetaValue(key, value string) error {
	if err := validText("metadata "+strconv.Quote(key), value); err != nil {
		return err
	}
	if utf8.RuneCountInString(value) > MaxMetaValueLen {
		return Invalid("metadata %q must be at most %d characters", key, MaxMetaValueLen)
	}
	if hasControl(value) {
		return Invalid("metadata %q must be a single line without control characters", key)
	}
	return nil
}
