// Package zones lists the IANA time zones, so members can pick theirs by typing a city.
package zones

import (
	"fmt"
	"strings"
	"time"
)

// Match returns up to max zones whose name holds what was typed ("london", "new york", "karachi").
func Match(typed string, max int) []string {
	q := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(typed), " ", "_"))
	var out []string
	for _, n := range Names {
		if q == "" || strings.Contains(strings.ToLower(n), q) {
			out = append(out, n)
			if len(out) == max {
				break
			}
		}
	}
	return out
}

// Valid says whether a name is a time zone Go can load.
func Valid(name string) bool {
	if name == "" {
		return false
	}
	_, err := time.LoadLocation(name)
	return err == nil
}

// Label is how a zone is shown: "Europe/London (UTC+0)".
func Label(name string, now time.Time) string {
	loc, err := time.LoadLocation(name)
	if err != nil {
		return name
	}
	_, off := now.In(loc).Zone()
	sign := "+"
	if off < 0 {
		sign, off = "-", -off
	}
	h, m := off/3600, off%3600/60
	if m != 0 {
		return fmt.Sprintf("%s (UTC%s%d:%02d)", name, sign, h, m)
	}
	return fmt.Sprintf("%s (UTC%s%d)", name, sign, h)
}
