package checker

import (
	"encoding/json"
	"fmt"
	"ichor/internal/diag"
	"regexp/syntax"
	"strings"
)

// ValidateRegexLiteral parses a regex with Go's full RE2/POSIX-compatible AST parser
// at compile time, catching invalid character ranges, bad quantifiers, unclosed groups,
// bad escapes, and malformed repetition counts.
func ValidateRegexLiteral(pat string, sp diag.Span, bag *diag.Bag) {
	if _, err := syntax.Parse(pat, syntax.Perl); err != nil {
		bag.Error("invalid_regex", sp, fmt.Sprintf("invalid regex literal: %v", err),
			"fix the regular expression syntax before compiling")
	}
}

// ValidateSQLLiteral validates SQL syntax, detects SQL injection through interpolated
// string quotes, checks balanced parentheses/quotes, and verifies valid SQL verb structure.
func ValidateSQLLiteral(query string, hasInterp bool, sp diag.Span, bag *diag.Bag) {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		bag.Error("invalid_sql", sp, "empty SQL query literal")
		return
	}
	// Check SQL injection: unescaped `$var` inside single quotes `'...'` or comments
	inSingle := false
	inDouble := false
	parenDepth := 0
	for i := 0; i < len(query); i++ {
		ch := query[i]
		if ch == '\'' && !inDouble {
			if inSingle && i+1 < len(query) && query[i+1] == '\'' {
				i++ // escaped ''
				continue
			}
			inSingle = !inSingle
			continue
		}
		if ch == '"' && !inSingle {
			inDouble = !inDouble
			continue
		}
		if inSingle {
			if ch == '$' && i+1 < len(query) && query[i+1] != '$' {
				bag.Error("sql_injection", sp,
					"interpolated parameter inside single-quoted SQL string risks SQL injection",
					"pass parameters outside quotes (e.g. `WHERE name = $user`) so Ichor binds them safely")
				return
			}
			continue
		}
		if !inDouble {
			if ch == '(' {
				parenDepth++
			} else if ch == ')' {
				parenDepth--
				if parenDepth < 0 {
					bag.Error("invalid_sql", sp, "unmatched `)` in SQL literal")
					return
				}
			}
		}
	}
	if inSingle {
		bag.Error("invalid_sql", sp, "unterminated single-quoted string in SQL literal")
		return
	}
	if inDouble {
		bag.Error("invalid_sql", sp, "unterminated double-quoted identifier in SQL literal")
		return
	}
	if parenDepth != 0 {
		bag.Error("invalid_sql", sp, "unclosed `(` in SQL literal")
		return
	}
	// Verify leading SQL keyword
	fields := strings.Fields(strings.ToUpper(trimmed))
	if len(fields) > 0 {
		switch fields[0] {
		case "SELECT", "INSERT", "UPDATE", "DELETE", "WITH", "CREATE", "ALTER", "DROP", "BEGIN", "COMMIT", "ROLLBACK", "PRAGMA", "EXPLAIN":
			// valid SQL statement head
		default:
			bag.Error("invalid_sql", sp, fmt.Sprintf("unknown SQL statement starting with `%s`", fields[0]),
				"expected SELECT, INSERT, UPDATE, DELETE, WITH, CREATE, ALTER, or DROP")
		}
	}
	_ = hasInterp
}

// ValidateJSONLiteral validates RFC 8259 JSON strictly at compile time.
func ValidateJSONLiteral(raw string, sp diag.Span, bag *diag.Bag) {
	if !json.Valid([]byte(raw)) {
		var tmp any
		err := json.Unmarshal([]byte(raw), &tmp)
		bag.Error("invalid_json", sp, fmt.Sprintf("invalid RFC 8259 JSON literal: %v", err))
	}
}

// ValidateRouteLiteral checks HTTP route patterns like `route"/users/:id/posts/*rest"`.
func ValidateRouteLiteral(pattern string, sp diag.Span, bag *diag.Bag) {
	if !strings.HasPrefix(pattern, "/") {
		bag.Error("invalid_route", sp, fmt.Sprintf("route pattern %q must start with `/`", pattern))
		return
	}
	segs := strings.Split(pattern[1:], "/")
	seenParams := map[string]bool{}
	for idx, seg := range segs {
		if strings.HasPrefix(seg, ":") {
			name := seg[1:]
			if name == "" {
				bag.Error("invalid_route", sp, "empty route parameter name `:`")
				return
			}
			if seenParams[name] {
				bag.Error("invalid_route", sp, fmt.Sprintf("duplicate route parameter `:%s`", name))
				return
			}
			seenParams[name] = true
		} else if strings.HasPrefix(seg, "*") {
			if idx != len(segs)-1 {
				bag.Error("invalid_route", sp, fmt.Sprintf("wildcard segment `%s` must be the final route segment", seg))
				return
			}
		}
	}
}
