package website

import (
	"regexp"
	"strings"
)

var (
	pageNumber  = regexp.MustCompile(`^[1-9]\d{0,5}$`)
	shareKey    = regexp.MustCompile(`^[\w.~-]{1,256}$`)
	phoneNumber = regexp.MustCompile(`^\+?\d{7,15}$`)
	separators  = regexp.MustCompile(`[\s()-]`)
	countryCode = regexp.MustCompile(`^(?:\+92|0092|92|0)`)
	localDigits = regexp.MustCompile(`^[1-9]\d{9}$`)
)

// localNumber reduces the ways a Pakistani number is written to the ten digits the
// contact API takes, and returns nothing for anything else.
func localNumber(value string) string {
	digits := countryCode.ReplaceAllString(separators.ReplaceAllString(strings.TrimSpace(value), ""), "")
	if !localDigits.MatchString(digits) {
		return ""
	}
	return digits
}
