package sqlite

import (
	"encoding/json"
	"fmt"

	"github.com/zion-off/blanc/internal/domain"
)

func encodeMeta(m domain.Meta) (string, error) {
	raw, err := json.Marshal(m)
	if err != nil {
		return "", fmt.Errorf("encode metadata: %w", err)
	}
	return string(raw), nil
}

func decodeMeta(raw string) (domain.Meta, error) {
	meta := domain.Meta{}
	if err := json.Unmarshal([]byte(raw), &meta); err != nil {
		return nil, fmt.Errorf("decode metadata %q: %w", raw, err)
	}
	return meta, nil
}

func decodeAuthorship(meta, createdBy, updatedBy string) (domain.Authorship, error) {
	decoded, err := decodeMeta(meta)
	if err != nil {
		return domain.Authorship{}, err
	}
	a := domain.Authorship{Meta: decoded}
	if err := decodeAuthor(&a.CreatedBy, "created_by", createdBy); err != nil {
		return domain.Authorship{}, err
	}
	if err := decodeAuthor(&a.UpdatedBy, "updated_by", updatedBy); err != nil {
		return domain.Authorship{}, err
	}
	return a, nil
}

func decodeAuthor(dst *domain.Author, column, raw string) error {
	if err := dst.UnmarshalText([]byte(raw)); err != nil {
		return fmt.Errorf("decode %s %q: %w", column, raw, err)
	}
	return nil
}
