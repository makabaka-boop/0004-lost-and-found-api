package repository

import "strconv"

// joinAnd joins where-clause fragments with " AND ".
func joinAnd(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += " AND "
		}
		out += p
	}
	return out
}

// fmtInt formats an int as a string.
func fmtInt(i int) string { return strconv.Itoa(i) }
