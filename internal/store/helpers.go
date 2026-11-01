package store

import (
	"encoding/json"
	"strings"

	"github.com/ratsdev/llm-proxy/internal/util"
)

// decodeJSON reads a nullable JSON column. An empty column leaves the target
// untouched, which is how older rows without a value are represented.
func decodeJSON(raw string, target any) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	return json.Unmarshal([]byte(raw), target)
}

// encodeJSON renders one column value.
func encodeJSON(value any) (string, error) {
	encoded, err := util.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

// boolInt renders a boolean for SQLite's integer columns.
func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
