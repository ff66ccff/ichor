package ast

import (
	"ichor/internal/diag"
	"ichor/internal/lexer"
)

// Visibility controls symbol export scope.
type Visibility int

const (
	VisPrivate Visibility = iota // package-private (default)
	VisPub                       // exported everywhere
	VisPubRead                   // pub(read): readable everywhere, writable only in defining module
)

// ParamMode defines parameter passing ownership discipline.
type ParamMode int

const (
	ModeRead ParamMode = iota // shared borrow (default)
	ModeMut                   // exclusive mutable borrow
	ModeTake                  // consuming move
)

func (m ParamMode) String() string {
	switch m {
	case ModeMut:
		return "mut"
	case ModeTake:
		return "take"
	default:
		return "read"
	}
}

// TypeKind distinguishes value resource tiers.
type ResourceTier int

const (
	TierAffine ResourceTier = iota // default uniquely owned RAII (Drop)
	TierCopy                       // copy struct/enum (plain bitwise copy)
	TierMust                       // must linear obligation (must be explicitly consumed)
)

// EffectDiscipline describes resumption semantics of an effect operation.
type EffectDiscipline int

const (
	EffSync  EffectDiscipline = iota // tail-resumptive (direct evidence call)
	EffAbort                         // never resumes (Result ABI / unwind)
	EffCtl                           // general one-shot delimited continuation
)

func (d EffectDiscipline) String() string {
	switch d {
	case EffAbort:
		return "abort"
	case EffCtl:
		return "ctl"
	default:
		return "sync"
	}
}

// File is the root AST node for one .ichor source file.
type File struct {
	Path     string
	Module   string
	Items    []Item
	Comments []lexer.Comment
	Span     diag.Span
}

// Attribute represents @derive(Eq, Display), @overflow(wrap), etc.
type Attribute struct {
	Name string
	Args []string
	Span diag.Span
}

// GenericParam represents [T: Display + Eq], [effect e], or [origin src].
type GenericParam struct {
	Name     string
	IsEffect bool
	IsOrigin bool
	Bounds   []TypeExpr
	Span     diag.Span
}

// FieldProjection represents a modular split-borrow field access: `mut score` or `level`.
type FieldProjection struct {
	Name string
	Mut  bool
	Span diag.Span
}

// Param is a function or closure parameter.
type Param struct {
	Name        string
	Mode        ParamMode
	Type        TypeExpr
	IsSelf      bool
	Projections []FieldProjection // non-empty for `self.{mut score, level}` or `g.{mut score}: Game`
	Span        diag.Span
}

// EffectRef is an entry in a `with` effect row (e.g. `fs.Read`, `Clock`, `Yield[i64]`, or polymorphic `e`).
type EffectRef struct {
	Path     []string
	TypeArgs []TypeExpr
	Span     diag.Span
}

// Clause is a `requires` or `ensures` contract attached to a function or trait method.
type Contract struct {
	IsEnsures bool
	RetBinder string // e.g., `r` in `ensures r => r > 0`
	Cond      Expr
	Span      diag.Span
}

// ---------------------------------------------------------------------------
// Items (Top-Level Declarations)
// ---------------------------------------------------------------------------

type Item interface {
	itemNode()
	GetSpan() diag.Span
}

type UseSpec struct {
	Name  string
	Alias string
	Span  diag.Span
}

type UseDecl struct {
	Path  []string // e.g. ["std", "collections"]
	Alias string   // e.g. `use std.math as m`
	Items []UseSpec // selective imports `use std.str.{trim, from_i64 as i2s}`
	Glob  bool     // `use std.cli.*`
	Span  diag.Span
}

func (*UseDecl) itemNode()          {}
func (d *UseDecl) GetSpan() diag.Span { return d.Span }

type FnDecl struct {
	Attrs       []Attribute
	Vis         Visibility
	IsMust      bool
	IsComptime  bool
	Name        string
	Generics    []GenericParam
	Params      []Param
	RetType     TypeExpr
	Effects     []EffectRef
	Throws      []TypeExpr // sugar for Fail[E1] + Fail[E2]
	Contracts   []Contract
	Body        *BlockExpr // nil for trait method / extern signature
	ExprBody    Expr       // single-expression shorthand `= expr`
	Span        diag.Span
}

func (*FnDecl) itemNode()          {}
func (d *FnDecl) GetSpan() diag.Span { return d.Span }

type StructField struct {
	Vis     Visibility
	Name    string
	Type    TypeExpr
	Default Expr
	Span    diag.Span
}

type StructDecl struct {
	Attrs    []Attribute
	Vis      Visibility
	Tier     ResourceTier
	Name     string
	Generics []GenericParam
	Fields   []StructField
	Span     diag.Span
}

func (*StructDecl) itemNode()          {}
func (d *StructDecl) GetSpan() diag.Span { return d.Span }

type EnumVariant struct {
	Name   string
	Fields []StructField // named fields if Named==true, else positional types
	Named  bool
	Span   diag.Span
}

type EnumDecl struct {
	Attrs    []Attribute
	Vis      Visibility
	Tier     ResourceTier
	Name     string
	Generics []GenericParam
	Variants []EnumVariant
	Span     diag.Span
}

func (*EnumDecl) itemNode()          {}
func (d *EnumDecl) GetSpan() diag.Span { return d.Span }

type TypeAliasDecl struct {
	Vis       Visibility
	Name      string
	Generics  []GenericParam
	Target    TypeExpr
	Predicate Expr // optional `where self <= 100` refinement!
	Span      diag.Span
}

func (*TypeAliasDecl) itemNode()          {}
func (d *TypeAliasDecl) GetSpan() diag.Span { return d.Span }

type TraitDecl struct {
	Vis      Visibility
	Name     string
	Generics []GenericParam
	Supers   []TypeExpr
	Methods  []*FnDecl
	Span     diag.Span
}

func (*TraitDecl) itemNode()          {}
func (d *TraitDecl) GetSpan() diag.Span { return d.Span }

type ImplDecl struct {
	Generics []GenericParam
	Trait    TypeExpr // nil for inherent impl
	Target   TypeExpr
	Methods  []*FnDecl
	Span     diag.Span
}

func (*ImplDecl) itemNode()          {}
func (d *ImplDecl) GetSpan() diag.Span { return d.Span }

type EffectOp struct {
	Discipline EffectDiscipline
	Name       string
	Params     []Param
	RetType    TypeExpr
	Contracts  []Contract
	Span       diag.Span
}

type EffectDecl struct {
	Vis      Visibility
	Name     string
	Generics []GenericParam
	Ops      []EffectOp
	Span     diag.Span
}

func (*EffectDecl) itemNode()          {}
func (d *EffectDecl) GetSpan() diag.Span { return d.Span }

type HandlerArm struct {
	EffectName string // optional if inferred
	OpName     string
	Params     []string
	Body       Expr
	Span       diag.Span
}

type HandlerDecl struct {
	Vis      Visibility
	Name     string
	Params   []Param
	Effect   EffectRef
	Arms     []HandlerArm
	ReturnFn *HandlerArm // optional `return(x) => ...`
	Span     diag.Span
}

func (*HandlerDecl) itemNode()          {}
func (d *HandlerDecl) GetSpan() diag.Span { return d.Span }

type ConstDecl struct {
	Vis   Visibility
	Name  string
	Type  TypeExpr
	Value Expr
	Span  diag.Span
}

func (*ConstDecl) itemNode()          {}
func (d *ConstDecl) GetSpan() diag.Span { return d.Span }

type StaticDecl struct {
	Vis   Visibility
	IsMut bool
	Name  string
	Type  TypeExpr
	Value Expr
	Span  diag.Span
}

func (*StaticDecl) itemNode()          {}
func (d *StaticDecl) GetSpan() diag.Span { return d.Span }

type ExternDecl struct {
	ABI     string // "C"
	Sandbox string // "wasm" or "native"
	Fns     []*FnDecl
	Span    diag.Span
}

func (*ExternDecl) itemNode()          {}
func (d *ExternDecl) GetSpan() diag.Span { return d.Span }

type TestDecl struct {
	Name string
	Body *BlockExpr
	Span diag.Span
}

func (*TestDecl) itemNode()          {}
func (d *TestDecl) GetSpan() diag.Span { return d.Span }

type PropertyDecl struct {
	Name   string
	Params []Param
	Body   *BlockExpr
	Span   diag.Span
}

func (*PropertyDecl) itemNode()          {}
func (d *PropertyDecl) GetSpan() diag.Span { return d.Span }

// ---------------------------------------------------------------------------
// Type Expressions
// ---------------------------------------------------------------------------

type TypeExpr interface {
	typeNode()
	GetSpan() diag.Span
}

type NamedType struct {
	Path       []string
	TypeArgs   []TypeExpr
	Provenance []string // optional `of(a, b)`
	Span       diag.Span
}

func (*NamedType) typeNode()          {}
func (t *NamedType) GetSpan() diag.Span { return t.Span }

type RefType struct {
	Mut        bool
	Inner      TypeExpr
	Provenance []string // `of(a, b)` or `of(static)`
	Span       diag.Span
}

func (*RefType) typeNode()          {}
func (t *RefType) GetSpan() diag.Span { return t.Span }

type SliceType struct {
	Mut        bool
	Elem       TypeExpr
	Provenance []string
	Span       diag.Span
}

func (*SliceType) typeNode()          {}
func (t *SliceType) GetSpan() diag.Span { return t.Span }

type ArrayType struct {
	Elem TypeExpr
	Len  Expr
	Span diag.Span
}

func (*ArrayType) typeNode()          {}
func (t *ArrayType) GetSpan() diag.Span { return t.Span }

type TupleType struct {
	Elems []TypeExpr
	Span  diag.Span
}

func (*TupleType) typeNode()          {}
func (t *TupleType) GetSpan() diag.Span { return t.Span }

type FnType struct {
	IsOwn    bool
	IsOnce   bool
	IsMut    bool
	Params   []TypeExpr
	Ret      TypeExpr
	Effects  []EffectRef
	Throws   []TypeExpr
	Span     diag.Span
}

func (*FnType) typeNode()          {}
func (t *FnType) GetSpan() diag.Span { return t.Span }

type DynType struct {
	Trait TypeExpr
	Span  diag.Span
}

func (*DynType) typeNode()          {}
func (t *DynType) GetSpan() diag.Span { return t.Span }

type UnionType struct {
	Members []TypeExpr
	Span    diag.Span
}

func (*UnionType) typeNode()          {}
func (t *UnionType) GetSpan() diag.Span { return t.Span }

type RefinedType struct {
	Binder string // default "self"
	Base   TypeExpr
	Pred   Expr
	Span   diag.Span
}

func (*RefinedType) typeNode()          {}
func (t *RefinedType) GetSpan() diag.Span { return t.Span }

// ---------------------------------------------------------------------------
// Patterns
// ---------------------------------------------------------------------------

type Pattern interface {
	patNode()
	GetSpan() diag.Span
}

type WildcardPat struct {
	Span diag.Span
}

func (*WildcardPat) patNode()          {}
func (p *WildcardPat) GetSpan() diag.Span { return p.Span }

type IdentPat struct {
	Name string
	Mut  bool
	Span diag.Span
}

func (*IdentPat) patNode()          {}
func (p *IdentPat) GetSpan() diag.Span { return p.Span }

type LitPat struct {
	Value Expr
	Span  diag.Span
}

func (*LitPat) patNode()          {}
func (p *LitPat) GetSpan() diag.Span { return p.Span }

type RangePat struct {
	Start     Expr
	End       Expr
	Inclusive bool
	Span      diag.Span
}

func (*RangePat) patNode()          {}
func (p *RangePat) GetSpan() diag.Span { return p.Span }

type TuplePat struct {
	Elems []Pattern
	Span  diag.Span
}

func (*TuplePat) patNode()          {}
func (p *TuplePat) GetSpan() diag.Span { return p.Span }

type VariantPat struct {
	EnumName string // empty for leading-dot `.Some(x)`
	Variant  string
	Fields   []Pattern
	Named    map[string]Pattern
	Rest     bool // `..`
	Span     diag.Span
}

func (*VariantPat) patNode()          {}
func (p *VariantPat) GetSpan() diag.Span { return p.Span }

type OrPat struct {
	Alts []Pattern
	Span diag.Span
}

func (*OrPat) patNode()          {}
func (p *OrPat) GetSpan() diag.Span { return p.Span }

// ---------------------------------------------------------------------------
// Statements
// ---------------------------------------------------------------------------

type Stmt interface {
	stmtNode()
	GetSpan() diag.Span
}

type LetStmt struct {
	IsVar  bool // true for `var`
	IsUse  bool // true for `use` (checked Close obligation)
	IsRef  bool // true for `let &r = ...` / `var &r = mut ...`
	Pat    Pattern
	Type   TypeExpr
	Value  Expr
	Span   diag.Span
}

func (*LetStmt) stmtNode()          {}
func (s *LetStmt) GetSpan() diag.Span { return s.Span }

type ExprStmt struct {
	Expr Expr
	Span diag.Span
}

func (*ExprStmt) stmtNode()          {}
func (s *ExprStmt) GetSpan() diag.Span { return s.Span }

type DeferStmt struct {
	IsErrDefer bool
	Expr       Expr
	Span       diag.Span
}

func (*DeferStmt) stmtNode()          {}
func (s *DeferStmt) GetSpan() diag.Span { return s.Span }

type CheckStmt struct {
	Cond Expr
	Else Expr
	Span diag.Span
}

func (*CheckStmt) stmtNode()          {}
func (s *CheckStmt) GetSpan() diag.Span { return s.Span }

type AssertStmt struct {
	Cond Expr
	Msg  Expr
	Span diag.Span
}

func (*AssertStmt) stmtNode()          {}
func (s *AssertStmt) GetSpan() diag.Span { return s.Span }

// ---------------------------------------------------------------------------
// Expressions
// ---------------------------------------------------------------------------

type Expr interface {
	exprNode()
	GetSpan() diag.Span
}

type IntLitExpr struct {
	Raw   string
	Value int64
	Span  diag.Span
}

func (*IntLitExpr) exprNode()          {}
func (e *IntLitExpr) GetSpan() diag.Span { return e.Span }

type FloatLitExpr struct {
	Raw   string
	Value float64
	Span  diag.Span
}

func (*FloatLitExpr) exprNode()          {}
func (e *FloatLitExpr) GetSpan() diag.Span { return e.Span }

type DurationLitExpr struct {
	Nanos int64
	Raw   string
	Unit  string
	Span  diag.Span
}

func (*DurationLitExpr) exprNode()          {}
func (e *DurationLitExpr) GetSpan() diag.Span { return e.Span }

type BoolLitExpr struct {
	Value bool
	Span  diag.Span
}

func (*BoolLitExpr) exprNode()          {}
func (e *BoolLitExpr) GetSpan() diag.Span { return e.Span }

type StrLitExpr struct {
	Value string
	Raw   bool
	Span  diag.Span
}

func (*StrLitExpr) exprNode()          {}
func (e *StrLitExpr) GetSpan() diag.Span { return e.Span }

type InterpPart struct {
	Text string
	Expr Expr // nil when plain text chunk
}

type InterpStrExpr struct {
	Parts []InterpPart
	Span  diag.Span
}

func (*InterpStrExpr) exprNode()          {}
func (e *InterpStrExpr) GetSpan() diag.Span { return e.Span }

type TagStrExpr struct {
	Tag       string // "re", "sql", "json", "route", "html", "css"
	Value     string
	HasInterp bool
	Parts     []InterpPart
	Span      diag.Span
}

func (*TagStrExpr) exprNode()          {}
func (e *TagStrExpr) GetSpan() diag.Span { return e.Span }

type CharLitExpr struct {
	Value byte
	IsByte bool
	Span  diag.Span
}

func (*CharLitExpr) exprNode()          {}
func (e *CharLitExpr) GetSpan() diag.Span { return e.Span }

type ByteStrLitExpr struct {
	Value []byte
	Span  diag.Span
}

func (*ByteStrLitExpr) exprNode()          {}
func (e *ByteStrLitExpr) GetSpan() diag.Span { return e.Span }

type IdentExpr struct {
	Name string
	Span diag.Span
}

func (*IdentExpr) exprNode()          {}
func (e *IdentExpr) GetSpan() diag.Span { return e.Span }

type LeadingDotExpr struct {
	Name string
	Args []CallArg // non-nil when called like `.Some(42)`
	Call bool
	Span diag.Span
}

func (*LeadingDotExpr) exprNode()          {}
func (e *LeadingDotExpr) GetSpan() diag.Span { return e.Span }

type UnaryExpr struct {
	Op   lexer.Kind // Minus, Bang, Tilde, KwMut, KwTake, Amp
	Expr Expr
	Span diag.Span
}

func (*UnaryExpr) exprNode()          {}
func (e *UnaryExpr) GetSpan() diag.Span { return e.Span }

type BinaryExpr struct {
	Op    lexer.Kind
	Left  Expr
	Right Expr
	Span  diag.Span
}

func (*BinaryExpr) exprNode()          {}
func (e *BinaryExpr) GetSpan() diag.Span { return e.Span }

type AssignExpr struct {
	Op     lexer.Kind // Eq, PlusEq, MinusEq, ...
	Target Expr
	Value  Expr
	Span   diag.Span
}

func (*AssignExpr) exprNode()          {}
func (e *AssignExpr) GetSpan() diag.Span { return e.Span }

type CallArg struct {
	Name string // optional named arg `seed: 42`
	Mode ParamMode
	Val  Expr
	Span diag.Span
}

type CallExpr struct {
	Callee   Expr
	TypeArgs []TypeExpr
	Args     []CallArg
	Span     diag.Span
}

func (*CallExpr) exprNode()          {}
func (e *CallExpr) GetSpan() diag.Span { return e.Span }

type MethodCallExpr struct {
	Receiver Expr
	Method   string
	TypeArgs []TypeExpr
	Args     []CallArg
	Span     diag.Span
}

func (*MethodCallExpr) exprNode()          {}
func (e *MethodCallExpr) GetSpan() diag.Span { return e.Span }

type FieldAccessExpr struct {
	Object    Expr
	Field     string
	TupleIdx  int  // >= 0 for tuple index `t.0`
	Dynamic   Expr // non-nil for `val.(field)` comptime reflection access!
	Span      diag.Span
}

func (*FieldAccessExpr) exprNode()          {}
func (e *FieldAccessExpr) GetSpan() diag.Span { return e.Span }

type IndexExpr struct {
	Object Expr
	Index  Expr
	Span   diag.Span
}

func (*IndexExpr) exprNode()          {}
func (e *IndexExpr) GetSpan() diag.Span { return e.Span }

type StructFieldInit struct {
	Name  string
	Value Expr
	Span  diag.Span
}

type StructLitExpr struct {
	TypePath []string
	TypeArgs []TypeExpr
	Fields   []StructFieldInit
	Spread   Expr // optional `..other`
	Span     diag.Span
}

func (*StructLitExpr) exprNode()          {}
func (e *StructLitExpr) GetSpan() diag.Span { return e.Span }

type ArrayLitExpr struct {
	Elems  []Expr
	Repeat Expr // for `[0; 64]`
	Span   diag.Span
}

func (*ArrayLitExpr) exprNode()          {}
func (e *ArrayLitExpr) GetSpan() diag.Span { return e.Span }

type TupleLitExpr struct {
	Elems []Expr
	Span  diag.Span
}

func (*TupleLitExpr) exprNode()          {}
func (e *TupleLitExpr) GetSpan() diag.Span { return e.Span }

type MapEntry struct {
	Key Expr
	Val Expr
}

type MapLitExpr struct {
	Entries []MapEntry
	Span    diag.Span
}

func (*MapLitExpr) exprNode()          {}
func (e *MapLitExpr) GetSpan() diag.Span { return e.Span }

type BlockExpr struct {
	Stmts []Stmt
	Tail  Expr // optional implicit return expression
	Span  diag.Span
}

func (*BlockExpr) exprNode()          {}
func (e *BlockExpr) GetSpan() diag.Span { return e.Span }

type IfExpr struct {
	IsComptime bool
	Cond       Expr
	Then       *BlockExpr
	Else       Expr // *BlockExpr or *IfExpr or nil
	Span       diag.Span
}

func (*IfExpr) exprNode()          {}
func (e *IfExpr) GetSpan() diag.Span { return e.Span }

type WhileExpr struct {
	Cond Expr
	Body *BlockExpr
	Span diag.Span
}

func (*WhileExpr) exprNode()          {}
func (e *WhileExpr) GetSpan() diag.Span { return e.Span }

type LoopExpr struct {
	Body *BlockExpr
	Span diag.Span
}

func (*LoopExpr) exprNode()          {}
func (e *LoopExpr) GetSpan() diag.Span { return e.Span }

type ForExpr struct {
	IsComptime bool
	Mode       ParamMode // read, mut, take
	IndexVar   string    // optional `for i, x in ...`
	Var        string
	Iter       Expr
	Body       *BlockExpr
	Span       diag.Span
}

func (*ForExpr) exprNode()          {}
func (e *ForExpr) GetSpan() diag.Span { return e.Span }

type MatchArm struct {
	Pat   Pattern
	Guard Expr
	Body  Expr
	Span  diag.Span
}

type MatchExpr struct {
	Scrutinee Expr
	Arms      []MatchArm
	Span      diag.Span
}

func (*MatchExpr) exprNode()          {}
func (e *MatchExpr) GetSpan() diag.Span { return e.Span }

type ReturnExpr struct {
	Value Expr
	Span  diag.Span
}

func (*ReturnExpr) exprNode()          {}
func (e *ReturnExpr) GetSpan() diag.Span { return e.Span }

type BreakExpr struct {
	Value Expr
	Span  diag.Span
}

func (*BreakExpr) exprNode()          {}
func (e *BreakExpr) GetSpan() diag.Span { return e.Span }

type ContinueExpr struct {
	Span diag.Span
}

func (*ContinueExpr) exprNode()          {}
func (e *ContinueExpr) GetSpan() diag.Span { return e.Span }

type BecomeExpr struct {
	Call Expr // must be *CallExpr or *MethodCallExpr
	Span diag.Span
}

func (*BecomeExpr) exprNode()          {}
func (e *BecomeExpr) GetSpan() diag.Span { return e.Span }

type ThrowExpr struct {
	Value Expr
	Span  diag.Span
}

func (*ThrowExpr) exprNode()          {}
func (e *ThrowExpr) GetSpan() diag.Span { return e.Span }

type TryExpr struct {
	Expr     Expr
	Question bool // true for postfix `expr?`, false for `try expr`
	Span     diag.Span
}

func (*TryExpr) exprNode()          {}
func (e *TryExpr) GetSpan() diag.Span { return e.Span }

type CatchExpr struct {
	Expr    Expr
	Binder  string     // for `expr catch e => body`
	Body    Expr       // for single-arm catch
	Arms    []MatchArm // for `try { ... } catch { pat => ... }`
	Span    diag.Span
}

func (*CatchExpr) exprNode()          {}
func (e *CatchExpr) GetSpan() diag.Span { return e.Span }

type WithExpr struct {
	Handlers []Expr
	Body     *BlockExpr
	Span     diag.Span
}

func (*WithExpr) exprNode()          {}
func (e *WithExpr) GetSpan() diag.Span { return e.Span }

type HandleExpr struct {
	Body     Expr
	Arms     []HandlerArm
	ReturnFn *HandlerArm
	Span     diag.Span
}

func (*HandleExpr) exprNode()          {}
func (e *HandleExpr) GetSpan() diag.Span { return e.Span }

type ResumeExpr struct {
	Value Expr
	Span  diag.Span
}

func (*ResumeExpr) exprNode()          {}
func (e *ResumeExpr) GetSpan() diag.Span { return e.Span }

type ClosureExpr struct {
	IsOwn  bool
	IsOnce bool
	Params []Param
	Ret    TypeExpr
	Body   Expr
	Span   diag.Span
}

func (*ClosureExpr) exprNode()          {}
func (e *ClosureExpr) GetSpan() diag.Span { return e.Span }

type CastExpr struct {
	Expr Expr
	Type TypeExpr
	Span diag.Span
}

func (*CastExpr) exprNode()          {}
func (e *CastExpr) GetSpan() diag.Span { return e.Span }

type IsExpr struct {
	Expr Expr
	Pat  Pattern
	Span diag.Span
}

func (*IsExpr) exprNode()          {}
func (e *IsExpr) GetSpan() diag.Span { return e.Span }

type ComptimeExpr struct {
	Expr Expr
	Span diag.Span
}

func (*ComptimeExpr) exprNode()          {}
func (e *ComptimeExpr) GetSpan() diag.Span { return e.Span }

// ---------------------------------------------------------------------------
// Unified View DSL (`html { ... }` & `ui { ... }`)
// ---------------------------------------------------------------------------

type ViewAttr struct {
	Name  string
	Value Expr // nil for boolean attribute
	Span  diag.Span
}

type ViewNodeKind int

const (
	ViewElem ViewNodeKind = iota
	ViewText
	ViewExprNode
	ViewIf
	ViewFor
)

type ViewNode struct {
	Kind     ViewNodeKind
	Tag      string
	ID       string
	Classes  []string
	Attrs    []ViewAttr
	Expr     Expr // for ViewText/ViewExprNode/ViewIf cond/ViewFor iter
	LoopVar  string
	Children []ViewNode
	ElseBody []ViewNode
	Span     diag.Span
}

type ViewExpr struct {
	IsUI     bool // false = html { ... }, true = ui { ... }
	Children []ViewNode
	Span     diag.Span
}

func (*ViewExpr) exprNode()          {}
func (e *ViewExpr) GetSpan() diag.Span { return e.Span }
