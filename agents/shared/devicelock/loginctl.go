package devicelock

import (
	"regexp"
	"strings"
)

var loginctlSessionIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

func parseLoginctlSessionIDs(output string) []string {
	seen := map[string]bool{}
	ids := make([]string, 0)
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 || !loginctlSessionIDPattern.MatchString(fields[0]) || seen[fields[0]] {
			continue
		}
		seen[fields[0]] = true
		ids = append(ids, fields[0])
	}
	return ids
}

func parseLoginctlCanLock(output string) bool {
	for _, line := range strings.Split(output, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok && key == "CanLock" {
			return strings.EqualFold(strings.TrimSpace(value), "yes")
		}
	}
	return false
}
