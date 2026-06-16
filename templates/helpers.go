package templates

import "strings"

func ReactionClass(value string) string {
	value = strings.TrimSpace(value)

	if strings.HasPrefix(value, "+") {
		return "reaction-positive"
	}

	if strings.HasPrefix(value, "-") {
		return "reaction-negative"
	}

	return "reaction-neutral"
}
