package lexer

import (
	"fmt"
	"ichor/internal/diag"
	"strings"
)

// Kind identifies every lexical token in Ichor.
type Kind int

const (
	EOF Kind = iota
	Illegal

	// Identifiers & Literals
	Ident
	IntLit     // 42, 0xFF, 0b1010, 1_000_000
	FloatLit   // 3.14, 1e-5
	DurationLit // 10.ms, 5.s, 200.us, 50.ns
	StrLit     // "hello" (may contain $var or ${expr} interpolations)
	RawStrLit  // r"raw"
	TagStrLit  // re"...", sql"...", json"...", route"..."
	CharLit    // 'a'
	ByteLit    // b'a'
	ByteStrLit // b"bytes"

	// Keywords
	KwFn
	KwPub
	KwLet
	KwVar
	KwMut
	KwTake
	KwRef
	KwOf
	KwOrigin
	KwStruct
	KwCopy
	KwMust
	KwEnum
	KwTrait
	KwImpl
	KwFor
	KwIn
	KwIf
	KwElse
	KwWhile
	KwLoop
	KwMatch
	KwIs
	KwReturn
	KwBreak
	KwContinue
	KwBecome
	KwEffect
	KwHandler
	KwHandle
	KwWith
	KwResume
	KwAbort
	KwSync
	KwCtl
	KwThrows
	KwThrow
	KwTry
	KwCatch
	KwUse
	KwAs
	KwType
	KwWhere
	KwRequires
	KwEnsures
	KwCheck
	KwAssert
	KwDefer
	KwErrdefer
	KwConst
	KwStatic
	KwComptime
	KwExtern
	KwDyn
	KwOwn
	KwOnce
	KwTest
	KwProperty
	KwHtml
	KwUi
	KwTrue
	KwFalse
	KwSelf
	KwSelfType
	KwAnd
	KwOr

	// Delimiters
	LParen   // (
	RParen   // )
	LBrace   // {
	RBrace   // }
	LBracket // [
	RBracket // ]

	// Punctuation & Operators
	Comma      // ,
	Semi       // ;
	Colon      // :
	ColonColon // ::
	Dot        // .
	DotDot     // ..
	DotDotEq   // ..=
	Arrow      // ->
	FatArrow   // =>
	Question   // ?
	Coalesce   // ??
	At         // @
	Hash       // #
	Dollar     // $

	Plus       // +
	Minus      // -
	Star       // *
	Slash      // /
	Percent    // %
	PlusEq     // +=
	MinusEq    // -=
	StarEq     // *=
	SlashEq    // /=
	PercentEq  // %=
	AmpEq      // &=
	PipeEq     // |=
	CaretEq    // ^=
	ShlEq      // <<=
	ShrEq      // >>=

	Eq         // =
	EqEq       // ==
	BangEq     // !=
	Lt         // <
	LtEq       // <=
	Gt         // >
	GtEq       // >=
	Bang       // !
	Amp        // &
	AmpAmp     // &&
	Pipe       // |
	PipePipe   // ||
	Caret      // ^
	Tilde      // ~
	Shl        // <<
	Shr        // >>
)

var keywords = map[string]Kind{
	"fn":       KwFn,
	"pub":      KwPub,
	"let":      KwLet,
	"var":      KwVar,
	"mut":      KwMut,
	"take":     KwTake,
	"ref":      KwRef,
	"of":       KwOf,
	"origin":   KwOrigin,
	"struct":   KwStruct,
	"copy":     KwCopy,
	"must":     KwMust,
	"enum":     KwEnum,
	"trait":    KwTrait,
	"impl":     KwImpl,
	"for":      KwFor,
	"in":       KwIn,
	"if":       KwIf,
	"else":     KwElse,
	"while":    KwWhile,
	"loop":     KwLoop,
	"match":    KwMatch,
	"is":       KwIs,
	"return":   KwReturn,
	"break":    KwBreak,
	"continue": KwContinue,
	"become":   KwBecome,
	"effect":   KwEffect,
	"handler":  KwHandler,
	"handle":   KwHandle,
	"with":     KwWith,
	"resume":   KwResume,
	"abort":    KwAbort,
	"sync":     KwSync,
	"ctl":      KwCtl,
	"throws":   KwThrows,
	"throw":    KwThrow,
	"try":      KwTry,
	"catch":    KwCatch,
	"use":      KwUse,
	"as":       KwAs,
	"type":     KwType,
	"where":    KwWhere,
	"requires": KwRequires,
	"ensures":  KwEnsures,
	"check":    KwCheck,
	"assert":   KwAssert,
	"defer":    KwDefer,
	"errdefer": KwErrdefer,
	"const":    KwConst,
	"static":   KwStatic,
	"comptime": KwComptime,
	"extern":   KwExtern,
	"dyn":      KwDyn,
	"own":      KwOwn,
	"once":     KwOnce,
	"test":     KwTest,
	"property": KwProperty,
	"html":     KwHtml,
	"ui":       KwUi,
	"true":     KwTrue,
	"false":    KwFalse,
	"self":     KwSelf,
	"Self":     KwSelfType,
}

func (k Kind) String() string {
	switch k {
	case EOF:
		return "EOF"
	case Illegal:
		return "ILLEGAL"
	case Ident:
		return "identifier"
	case IntLit:
		return "integer"
	case FloatLit:
		return "float"
	case DurationLit:
		return "duration"
	case StrLit:
		return "string"
	case RawStrLit:
		return "raw string"
	case TagStrLit:
		return "tagged string"
	case CharLit:
		return "char"
	case ByteLit:
		return "byte"
	case ByteStrLit:
		return "byte string"
	case LParen:
		return "("
	case RParen:
		return ")"
	case LBrace:
		return "{"
	case RBrace:
		return "}"
	case LBracket:
		return "["
	case RBracket:
		return "]"
	case Comma:
		return ","
	case Semi:
		return ";"
	case Colon:
		return ":"
	case ColonColon:
		return "::"
	case Dot:
		return "."
	case DotDot:
		return ".."
	case DotDotEq:
		return "..="
	case Arrow:
		return "->"
	case FatArrow:
		return "=>"
	case Question:
		return "?"
	case Coalesce:
		return "??"
	case At:
		return "@"
	case Hash:
		return "#"
	case Dollar:
		return "$"
	case Plus:
		return "+"
	case Minus:
		return "-"
	case Star:
		return "*"
	case Slash:
		return "/"
	case Percent:
		return "%"
	case PlusEq:
		return "+="
	case MinusEq:
		return "-="
	case StarEq:
		return "*="
	case SlashEq:
		return "/="
	case PercentEq:
		return "%="
	case AmpEq:
		return "&="
	case PipeEq:
		return "|="
	case CaretEq:
		return "^="
	case ShlEq:
		return "<<="
	case ShrEq:
		return ">>="
	case Eq:
		return "="
	case EqEq:
		return "=="
	case BangEq:
		return "!="
	case Lt:
		return "<"
	case LtEq:
		return "<="
	case Gt:
		return ">"
	case GtEq:
		return ">="
	case Bang:
		return "!"
	case Amp:
		return "&"
	case AmpAmp:
		return "&&"
	case Pipe:
		return "|"
	case PipePipe:
		return "||"
	case Caret:
		return "^"
	case Tilde:
		return "~"
	case Shl:
		return "<<"
	case Shr:
		return ">>"
	default:
		for name, kw := range keywords {
			if kw == k {
				return name
			}
		}
		return fmt.Sprintf("tok(%d)", int(k))
	}
}

// Comment holds preserved trivia for AST formatting and doc generation.
type Comment struct {
	Text string
	Span diag.Span
	Doc  bool
}

// Token represents a single lexed token with source span and metadata.
type Token struct {
	Kind       Kind
	Text       string // Raw or decoded payload
	Tag        string // For TagStrLit (e.g. "re", "sql", "json", "route") or DurationLit unit
	HasInterp  bool   // True when StrLit/TagStrLit contains unescaped $var or ${expr}
	NewlinePre bool   // True if preceded by a newline (enables clean optional semicolons)
	Span       diag.Span
}

// Lexer scans Ichor source code into tokens + preserved comments.
type Lexer struct {
	file     string
	src      string
	pos      int
	bag      *diag.Bag
	Comments []Comment
}

func New(file, src string, bag *diag.Bag) *Lexer {
	return &Lexer{file: file, src: src, bag: bag}
}

// LexAll tokenizes the entire input buffer.
func (l *Lexer) LexAll() []Token {
	tokens := make([]Token, 0, len(l.src)/4+16)
	for {
		tok := l.Next()
		tokens = append(tokens, tok)
		if tok.Kind == EOF {
			break
		}
	}
	return tokens
}

func (l *Lexer) peek(offset int) byte {
	idx := l.pos + offset
	if idx >= len(l.src) {
		return 0
	}
	return l.src[idx]
}

func (l *Lexer) skipTrivia() bool {
	sawNewline := false
	for l.pos < len(l.src) {
		ch := l.src[l.pos]
		if ch == '\n' {
			sawNewline = true
			l.pos++
			continue
		}
		if ch == ' ' || ch == '\t' || ch == '\r' {
			l.pos++
			continue
		}
		if ch == '/' && l.peek(1) == '/' {
			start := l.pos
			isDoc := l.peek(2) == '/' || l.peek(2) == '!'
			l.pos += 2
			for l.pos < len(l.src) && l.src[l.pos] != '\n' {
				l.pos++
			}
			l.Comments = append(l.Comments, Comment{
				Text: l.src[start:l.pos],
				Span: diag.Span{File: l.file, Start: start, End: l.pos},
				Doc:  isDoc,
			})
			continue
		}
		if ch == '/' && l.peek(1) == '*' {
			start := l.pos
			l.pos += 2
			depth := 1
			for l.pos < len(l.src) && depth > 0 {
				if l.src[l.pos] == '\n' {
					sawNewline = true
				}
				if l.src[l.pos] == '/' && l.peek(1) == '*' {
					depth++
					l.pos += 2
				} else if l.src[l.pos] == '*' && l.peek(1) == '/' {
					depth--
					l.pos += 2
				} else {
					l.pos++
				}
			}
			if depth > 0 {
				l.bag.Error("unterminated_comment", diag.Span{File: l.file, Start: start, End: l.pos}, "unterminated block comment")
			}
			l.Comments = append(l.Comments, Comment{
				Text: l.src[start:l.pos],
				Span: diag.Span{File: l.file, Start: start, End: l.pos},
			})
			continue
		}
		break
	}
	return sawNewline
}

func isIdentStart(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_'
}

func isIdentCont(ch byte) bool {
	return isIdentStart(ch) || (ch >= '0' && ch <= '9')
}

func isDigit(ch byte) bool {
	return ch >= '0' && ch <= '9'
}

func isHexDigit(ch byte) bool {
	return isDigit(ch) || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')
}

func (l *Lexer) Next() Token {
	nl := l.skipTrivia()
	start := l.pos
	if l.pos >= len(l.src) {
		return Token{Kind: EOF, NewlinePre: nl, Span: diag.Span{File: l.file, Start: start, End: start}}
	}

	ch := l.src[l.pos]

	// Identifiers, keywords, raw/byte/tagged strings
	if isIdentStart(ch) {
		for l.pos < len(l.src) && isIdentCont(l.src[l.pos]) {
			l.pos++
		}
		word := l.src[start:l.pos]
		// Check for r"...", b"...", b'...', or tagged strings: re"...", sql"...", json"...", route"..."
		if l.pos < len(l.src) && l.src[l.pos] == '"' {
			switch word {
			case "r":
				text := l.lexRawString(start)
				return Token{Kind: RawStrLit, Text: text, NewlinePre: nl, Span: diag.Span{File: l.file, Start: start, End: l.pos}}
			case "b":
				text, _ := l.lexString(start, false)
				return Token{Kind: ByteStrLit, Text: text, NewlinePre: nl, Span: diag.Span{File: l.file, Start: start, End: l.pos}}
			case "re", "sql", "json", "route", "html", "css":
				text, hasInterp := l.lexString(start, true)
				return Token{Kind: TagStrLit, Tag: word, Text: text, HasInterp: hasInterp, NewlinePre: nl, Span: diag.Span{File: l.file, Start: start, End: l.pos}}
			}
		}
		if word == "b" && l.pos < len(l.src) && l.src[l.pos] == '\'' {
			val := l.lexChar(start)
			return Token{Kind: ByteLit, Text: val, NewlinePre: nl, Span: diag.Span{File: l.file, Start: start, End: l.pos}}
		}
		if kw, ok := keywords[word]; ok {
			return Token{Kind: kw, Text: word, NewlinePre: nl, Span: diag.Span{File: l.file, Start: start, End: l.pos}}
		}
		return Token{Kind: Ident, Text: word, NewlinePre: nl, Span: diag.Span{File: l.file, Start: start, End: l.pos}}
	}

	// Numbers (int, hex, bin, oct, float, duration literals like 10.ms)
	if isDigit(ch) {
		return l.lexNumber(start, nl)
	}

	// Strings
	if ch == '"' {
		text, hasInterp := l.lexString(start, true)
		return Token{Kind: StrLit, Text: text, HasInterp: hasInterp, NewlinePre: nl, Span: diag.Span{File: l.file, Start: start, End: l.pos}}
	}

	// Char literals
	if ch == '\'' {
		val := l.lexChar(start)
		return Token{Kind: CharLit, Text: val, NewlinePre: nl, Span: diag.Span{File: l.file, Start: start, End: l.pos}}
	}

	// Multi-char and single-char operators
	l.pos++
	makeTok := func(k Kind) Token {
		return Token{Kind: k, Text: l.src[start:l.pos], NewlinePre: nl, Span: diag.Span{File: l.file, Start: start, End: l.pos}}
	}

	switch ch {
	case '(':
		return makeTok(LParen)
	case ')':
		return makeTok(RParen)
	case '{':
		return makeTok(LBrace)
	case '}':
		return makeTok(RBrace)
	case '[':
		return makeTok(LBracket)
	case ']':
		return makeTok(RBracket)
	case ',':
		return makeTok(Comma)
	case ';':
		return makeTok(Semi)
	case '@':
		return makeTok(At)
	case '#':
		return makeTok(Hash)
	case '$':
		return makeTok(Dollar)
	case '~':
		return makeTok(Tilde)
	case ':':
		if l.peek(0) == ':' {
			l.pos++
			return makeTok(ColonColon)
		}
		return makeTok(Colon)
	case '.':
		if l.peek(0) == '.' {
			l.pos++
			if l.peek(0) == '=' {
				l.pos++
				return makeTok(DotDotEq)
			}
			return makeTok(DotDot)
		}
		return makeTok(Dot)
	case '?':
		if l.peek(0) == '?' {
			l.pos++
			return makeTok(Coalesce)
		}
		return makeTok(Question)
	case '+':
		if l.peek(0) == '=' {
			l.pos++
			return makeTok(PlusEq)
		}
		return makeTok(Plus)
	case '-':
		if l.peek(0) == '>' {
			l.pos++
			return makeTok(Arrow)
		}
		if l.peek(0) == '=' {
			l.pos++
			return makeTok(MinusEq)
		}
		return makeTok(Minus)
	case '*':
		if l.peek(0) == '=' {
			l.pos++
			return makeTok(StarEq)
		}
		return makeTok(Star)
	case '/':
		if l.peek(0) == '=' {
			l.pos++
			return makeTok(SlashEq)
		}
		return makeTok(Slash)
	case '%':
		if l.peek(0) == '=' {
			l.pos++
			return makeTok(PercentEq)
		}
		return makeTok(Percent)
	case '=':
		if l.peek(0) == '=' {
			l.pos++
			return makeTok(EqEq)
		}
		if l.peek(0) == '>' {
			l.pos++
			return makeTok(FatArrow)
		}
		return makeTok(Eq)
	case '!':
		if l.peek(0) == '=' {
			l.pos++
			return makeTok(BangEq)
		}
		return makeTok(Bang)
	case '<':
		if l.peek(0) == '<' {
			l.pos++
			if l.peek(0) == '=' {
				l.pos++
				return makeTok(ShlEq)
			}
			return makeTok(Shl)
		}
		if l.peek(0) == '=' {
			l.pos++
			return makeTok(LtEq)
		}
		return makeTok(Lt)
	case '>':
		if l.peek(0) == '>' {
			l.pos++
			if l.peek(0) == '=' {
				l.pos++
				return makeTok(ShrEq)
			}
			return makeTok(Shr)
		}
		if l.peek(0) == '=' {
			l.pos++
			return makeTok(GtEq)
		}
		return makeTok(Gt)
	case '&':
		if l.peek(0) == '&' {
			l.pos++
			return makeTok(AmpAmp)
		}
		if l.peek(0) == '=' {
			l.pos++
			return makeTok(AmpEq)
		}
		return makeTok(Amp)
	case '|':
		if l.peek(0) == '|' {
			l.pos++
			return makeTok(PipePipe)
		}
		if l.peek(0) == '=' {
			l.pos++
			return makeTok(PipeEq)
		}
		return makeTok(Pipe)
	case '^':
		if l.peek(0) == '=' {
			l.pos++
			return makeTok(CaretEq)
		}
		return makeTok(Caret)
	}

	l.bag.Error("unexpected_char", diag.Span{File: l.file, Start: start, End: l.pos}, fmt.Sprintf("unexpected character %q", ch))
	return makeTok(Illegal)
}

func (l *Lexer) lexNumber(start int, nl bool) Token {
	isFloat := false
	if l.src[l.pos] == '0' && (l.peek(1) == 'x' || l.peek(1) == 'X') {
		l.pos += 2
		for l.pos < len(l.src) && (isHexDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
			l.pos++
		}
	} else if l.src[l.pos] == '0' && (l.peek(1) == 'b' || l.peek(1) == 'B') {
		l.pos += 2
		for l.pos < len(l.src) && (l.src[l.pos] == '0' || l.src[l.pos] == '1' || l.src[l.pos] == '_') {
			l.pos++
		}
	} else if l.src[l.pos] == '0' && (l.peek(1) == 'o' || l.peek(1) == 'O') {
		l.pos += 2
		for l.pos < len(l.src) && ((l.src[l.pos] >= '0' && l.src[l.pos] <= '7') || l.src[l.pos] == '_') {
			l.pos++
		}
	} else {
		for l.pos < len(l.src) && (isDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
			l.pos++
		}
		// Check for duration suffix: 10.ms, 5.s, 200.us, 50.ns
		if l.peek(0) == '.' && isIdentStart(l.peek(1)) {
			save := l.pos
			l.pos++
			uStart := l.pos
			for l.pos < len(l.src) && isIdentCont(l.src[l.pos]) {
				l.pos++
			}
			unit := l.src[uStart:l.pos]
			if unit == "ns" || unit == "us" || unit == "ms" || unit == "s" {
				return Token{
					Kind:       DurationLit,
					Text:       l.src[start:save],
					Tag:        unit,
					NewlinePre: nl,
					Span:       diag.Span{File: l.file, Start: start, End: l.pos},
				}
			}
			l.pos = save
		}
		if l.peek(0) == '.' && isDigit(l.peek(1)) {
			isFloat = true
			l.pos++
			for l.pos < len(l.src) && (isDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
				l.pos++
			}
		}
		if l.peek(0) == 'e' || l.peek(0) == 'E' {
			isFloat = true
			l.pos++
			if l.peek(0) == '+' || l.peek(0) == '-' {
				l.pos++
			}
			for l.pos < len(l.src) && (isDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
				l.pos++
			}
		}
	}
	kind := IntLit
	if isFloat {
		kind = FloatLit
	}
	return Token{
		Kind:       kind,
		Text:       l.src[start:l.pos],
		NewlinePre: nl,
		Span:       diag.Span{File: l.file, Start: start, End: l.pos},
	}
}

func (l *Lexer) lexRawString(start int) string {
	l.pos++ // skip opening "
	contentStart := l.pos
	for l.pos < len(l.src) && l.src[l.pos] != '"' {
		l.pos++
	}
	content := l.src[contentStart:l.pos]
	if l.pos < len(l.src) {
		l.pos++
	} else {
		l.bag.Error("unterminated_string", diag.Span{File: l.file, Start: start, End: l.pos}, "unterminated raw string literal")
	}
	return content
}

func (l *Lexer) lexString(start int, allowInterp bool) (string, bool) {
	l.pos++ // skip opening "
	var sb strings.Builder
	hasInterp := false
	for l.pos < len(l.src) {
		ch := l.src[l.pos]
		if ch == '"' {
			l.pos++
			return sb.String(), hasInterp
		}
		if ch == '\\' {
			l.pos++
			if l.pos >= len(l.src) {
				break
			}
			esc := l.src[l.pos]
			l.pos++
			if !allowInterp {
				sb.WriteByte(unescapeByte(esc))
			} else {
				// Keep raw escape decoded unless inside tagged regex where we preserve backslash
				switch esc {
				case 'n':
					sb.WriteByte('\n')
				case 'r':
					sb.WriteByte('\r')
				case 't':
					sb.WriteByte('\t')
				case '\\':
					sb.WriteByte('\\')
				case '"':
					sb.WriteByte('"')
				case '0':
					sb.WriteByte(0)
				case '$':
					sb.WriteString("$$") // escaped dollar
				default:
					// Preserve unknown escapes (vital for re"\d+\w+"!)
					sb.WriteByte('\\')
					sb.WriteByte(esc)
				}
			}
			continue
		}
		if ch == '$' && allowInterp {
			if l.peek(1) == '$' {
				sb.WriteString("$$")
				l.pos += 2
				continue
			}
			if l.peek(1) == '{' || isIdentStart(l.peek(1)) {
				hasInterp = true
			}
		}
		sb.WriteByte(ch)
		l.pos++
	}
	l.bag.Error("unterminated_string", diag.Span{File: l.file, Start: start, End: l.pos}, "unterminated string literal")
	return sb.String(), hasInterp
}

func unescapeByte(esc byte) byte {
	switch esc {
	case 'n':
		return '\n'
	case 'r':
		return '\r'
	case 't':
		return '\t'
	case '\\':
		return '\\'
	case '"':
		return '"'
	case '\'':
		return '\''
	case '0':
		return 0
	default:
		return esc
	}
}

func (l *Lexer) lexChar(start int) string {
	l.pos++ // skip opening '
	if l.pos >= len(l.src) {
		l.bag.Error("unterminated_char", diag.Span{File: l.file, Start: start, End: l.pos}, "unterminated character literal")
		return ""
	}
	var val byte
	if l.src[l.pos] == '\\' {
		l.pos++
		if l.pos < len(l.src) {
			val = unescapeByte(l.src[l.pos])
			l.pos++
		}
	} else {
		val = l.src[l.pos]
		l.pos++
	}
	if l.pos < len(l.src) && l.src[l.pos] == '\'' {
		l.pos++
	} else {
		l.bag.Error("unterminated_char", diag.Span{File: l.file, Start: start, End: l.pos}, "expected closing `'` in character literal")
	}
	return string([]byte{val})
}
