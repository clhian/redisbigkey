package analyzer

import "strings"

func PrefixForKey(key string, depth int) string {
	if key == "" || depth <= 0 {
		return key
	}

	parts := strings.Split(key, ":")
	if len(parts) <= depth {
		return key
	}

	return strings.Join(parts[:depth], ":")
}
