package diag

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Severity represents the severity level of a compiler diagnostic.
type Severity int

const (
	Error Severity = iota + 1
	Warning
	Note
	Proof // Informational verification certificate (--proofs)
)

func (s Severity) String() string {
	switch s {
	case Error:
		return "error"
	case Warning:
		return "warning"
	case Note:
		return "note"
	case Proof:
		return "proof"
	default:
		return "info"
	}
}

// Span represents a byte range [Start, End) in a source file.
type Span struct {
	File  string `json:"file"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

func (s Span) IsValid() bool {
	return s.Start >= 0 && s.End >= s.Start
}

// Merge returns the smallest span covering both s and other.
func (s Span) Merge(other Span) Span {
	if !s.IsValid() {
		return other
	}
	if !other.IsValid() {
		return s
	}
	start := s.Start
	if other.Start < start {
		start = other.Start
	}
	end := s.End
	if other.End > end {
		end = other.End
	}
	file := s.File
	if file == "" {
		file = other.File
	}
	return Span{File: file, Start: start, End: end}
}

// Label attaches a secondary annotation to a specific source span.
type Label struct {
	Span    Span   `json:"span"`
	Message string `json:"message"`
	Primary bool   `json:"primary"`
}

// Diagnostic is a structured compiler message with multi-span labels and hints.
type Diagnostic struct {
	Severity Severity `json:"severity"`
	Code     string   `json:"code"`
	Message  string   `json:"message"`
	Span     Span     `json:"span"`
	Labels   []Label  `json:"labels,omitempty"`
	Help     string   `json:"help,omitempty"`
	Note     string   `json:"note,omitempty"`
}

// Bag collects diagnostics across compiler phases.
type Bag struct {
	Items []Diagnostic
}

func (b *Bag) Add(d Diagnostic) {
	b.Items = append(b.Items, d)
}

func (b *Bag) Error(code string, span Span, msg string, help ...string) {
	h := ""
	if len(help) > 0 {
		h = help[0]
	}
	b.Items = append(b.Items, Diagnostic{
		Severity: Error,
		Code:     code,
		Message:  msg,
		Span:     span,
		Help:     h,
	})
}

func (b *Bag) ErrorWithLabels(code string, span Span, msg string, labels []Label, help string) {
	b.Items = append(b.Items, Diagnostic{
		Severity: Error,
		Code:     code,
		Message:  msg,
		Span:     span,
		Labels:   labels,
		Help:     help,
	})
}

func (b *Bag) Warn(code string, span Span, msg string, help ...string) {
	h := ""
	if len(help) > 0 {
		h = help[0]
	}
	b.Items = append(b.Items, Diagnostic{
		Severity: Warning,
		Code:     code,
		Message:  msg,
		Span:     span,
		Help:     h,
	})
}

func (b *Bag) Proof(code string, span Span, msg string) {
	b.Items = append(b.Items, Diagnostic{
		Severity: Proof,
		Code:     code,
		Message:  msg,
		Span:     span,
	})
}

func (b *Bag) HasErrors() bool {
	for _, d := range b.Items {
		if d.Severity == Error {
			return true
		}
	}
	return false
}

func (b *Bag) ErrorCount() int {
	n := 0
	for _, d := range b.Items {
		if d.Severity == Error {
			n++
		}
	}
	return n
}

func (b *Bag) WarningCount() int {
	n := 0
	for _, d := range b.Items {
		if d.Severity == Warning {
			n++
		}
	}
	return n
}

func (b *Bag) ProofCount() int {
	n := 0
	for _, d := range b.Items {
		if d.Severity == Proof {
			n++
		}
	}
	return n
}

// LineCol maps a byte offset into 1-based (line, col) and returns the line text.
func LineCol(src string, offset int) (line int, col int, lineText string, lineStart int) {
	if offset < 0 {
		offset = 0
	}
	if offset > len(src) {
		offset = len(src)
	}
	line = 1
	lineStart = 0
	for i := 0; i < offset; i++ {
		if src[i] == '\n' {
			line++
			lineStart = i + 1
		}
	}
	col = offset - lineStart + 1
	lineEnd := len(src)
	for i := lineStart; i < len(src); i++ {
		if src[i] == '\n' {
			lineEnd = i
			break
		}
	}
	lineText = strings.TrimRight(src[lineStart:lineEnd], "\r")
	return line, col, lineText, lineStart
}

// Render formats diagnostics in crisp Ariadne/Rust style with optional ANSI color.
func (b *Bag) Render(sources map[string]string, color bool, showProofs bool) string {
	var sb strings.Builder
	red := ""
	yellow := ""
	cyan := ""
	green := ""
	bold := ""
	dim := ""
	reset := ""
	if color {
		red = "\x1b[1;31m"
		yellow = "\x1b[1;33m"
		cyan = "\x1b[1;36m"
		green = "\x1b[1;32m"
		bold = "\x1b[1m"
		dim = "\x1b[2m"
		reset = "\x1b[0m"
	}

	for _, d := range b.Items {
		if d.Severity == Proof && !showProofs {
			continue
		}
		sevColor := red
		switch d.Severity {
		case Warning:
			sevColor = yellow
		case Note:
			sevColor = cyan
		case Proof:
			sevColor = green
		}
		fmt.Fprintf(&sb, "%s%s[%s]%s: %s%s%s\n", sevColor, d.Severity.String(), d.Code, reset, bold, d.Message, reset)

		renderSpan := func(sp Span, msg string, caretColor string, caretChar byte) {
			src, ok := sources[sp.File]
			if !ok {
				if sp.File != "" {
					fmt.Fprintf(&sb, "  %s-->%s %s\n", cyan, reset, sp.File)
				}
				return
			}
			line, col, lineText, lineStart := LineCol(src, sp.Start)
			fmt.Fprintf(&sb, "  %s-->%s %s:%d:%d\n", cyan, reset, sp.File, line, col)
			gutter := fmt.Sprintf("%d", line)
			pad := strings.Repeat(" ", len(gutter))
			fmt.Fprintf(&sb, " %s%s |%s\n", dim, pad, reset)
			fmt.Fprintf(&sb, " %s%s |%s %s\n", dim, gutter, reset, lineText)

			spanLen := sp.End - sp.Start
			if spanLen < 1 {
				spanLen = 1
			}
			maxLen := len(lineText) - (sp.Start - lineStart)
			if maxLen < 1 {
				maxLen = 1
			}
			if spanLen > maxLen {
				spanLen = maxLen
			}
			carets := strings.Repeat(string(caretChar), spanLen)
			indent := strings.Repeat(" ", col-1)
			if msg != "" {
				fmt.Fprintf(&sb, " %s%s |%s %s%s%s %s%s\n", dim, pad, reset, indent, caretColor, carets, msg, reset)
			} else {
				fmt.Fprintf(&sb, " %s%s |%s %s%s%s%s\n", dim, pad, reset, indent, caretColor, carets, reset)
			}
		}

		if d.Span.IsValid() {
			renderSpan(d.Span, "", sevColor, '^')
		}
		for _, lbl := range d.Labels {
			c := cyan
			ch := byte('-')
			if lbl.Primary {
				c = sevColor
				ch = '^'
			}
			renderSpan(lbl.Span, lbl.Message, c, ch)
		}
		if d.Note != "" {
			fmt.Fprintf(&sb, "   %s= note:%s %s\n", cyan, reset, d.Note)
		}
		if d.Help != "" {
			fmt.Fprintf(&sb, "   %s= help:%s %s\n", green, reset, d.Help)
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

// RenderJSON renders diagnostics as machine-readable JSON (for CI / IDE integrations).
func (b *Bag) RenderJSON(sources map[string]string, includeProofs bool) string {
	type jsonDiag struct {
		Severity string `json:"severity"`
		Code     string `json:"code"`
		Message  string `json:"message"`
		File     string `json:"file"`
		Line     int    `json:"line"`
		Col      int    `json:"col"`
		EndLine  int    `json:"end_line"`
		EndCol   int    `json:"end_col"`
		Help     string `json:"help,omitempty"`
		Note     string `json:"note,omitempty"`
	}
	out := make([]jsonDiag, 0, len(b.Items))
	for _, d := range b.Items {
		if d.Severity == Proof && !includeProofs {
			continue
		}
		jd := jsonDiag{
			Severity: d.Severity.String(),
			Code:     d.Code,
			Message:  d.Message,
			File:     d.Span.File,
			Help:     d.Help,
			Note:     d.Note,
		}
		if src, ok := sources[d.Span.File]; ok {
			jd.Line, jd.Col, _, _ = LineCol(src, d.Span.Start)
			jd.EndLine, jd.EndCol, _, _ = LineCol(src, d.Span.End)
		}
		out = append(out, jd)
	}
	data, _ := json.MarshalIndent(out, "", "  ")
	return string(data)
}
