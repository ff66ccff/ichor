package types

import (
	"fmt"
	"ichor/internal/ast"
	"sort"
	"strings"
)

// Type is the interface implemented by all static types in Ichor.
type Type interface {
	typeTag()
	String() string
}

// ---------------------------------------------------------------------------
// Primitive Types
// ---------------------------------------------------------------------------

type PrimKind int

const (
	PrimUnit PrimKind = iota
	PrimNever
	PrimBool
	PrimChar
	PrimStr
	PrimI8
	PrimI16
	PrimI32
	PrimI64
	PrimU8
	PrimU16
	PrimU32
	PrimU64
	PrimIsize
	PrimUsize
	PrimF32
	PrimF64
	PrimDuration
	PrimError // sentinel for error recovery
)

type PrimType struct {
	Kind PrimKind
}

func (*PrimType) typeTag() {}

var (
	Unit     = &PrimType{Kind: PrimUnit}
	Never    = &PrimType{Kind: PrimNever}
	Bool     = &PrimType{Kind: PrimBool}
	Char     = &PrimType{Kind: PrimChar}
	Str      = &PrimType{Kind: PrimStr}
	I8       = &PrimType{Kind: PrimI8}
	I16      = &PrimType{Kind: PrimI16}
	I32      = &PrimType{Kind: PrimI32}
	I64      = &PrimType{Kind: PrimI64}
	U8       = &PrimType{Kind: PrimU8}
	U16      = &PrimType{Kind: PrimU16}
	U32      = &PrimType{Kind: PrimU32}
	U64      = &PrimType{Kind: PrimU64}
	Isize    = &PrimType{Kind: PrimIsize}
	Usize    = &PrimType{Kind: PrimUsize}
	F32      = &PrimType{Kind: PrimF32}
	F64      = &PrimType{Kind: PrimF64}
	Duration = &PrimType{Kind: PrimDuration}
	ErrType  = &PrimType{Kind: PrimError}
)

var PrimByName = map[string]*PrimType{
	"unit":     Unit,
	"never":    Never,
	"bool":     Bool,
	"char":     Char,
	"str":      Str,
	"i8":       I8,
	"i16":      I16,
	"i32":      I32,
	"i64":      I64,
	"u8":       U8,
	"u16":      U16,
	"u32":      U32,
	"u64":      U64,
	"isize":    Isize,
	"usize":    Usize,
	"f32":      F32,
	"f64":      F64,
	"Duration": Duration,
}

func (p *PrimType) String() string {
	switch p.Kind {
	case PrimUnit:
		return "()"
	case PrimNever:
		return "never"
	case PrimBool:
		return "bool"
	case PrimChar:
		return "char"
	case PrimStr:
		return "str"
	case PrimI8:
		return "i8"
	case PrimI16:
		return "i16"
	case PrimI32:
		return "i32"
	case PrimI64:
		return "i64"
	case PrimU8:
		return "u8"
	case PrimU16:
		return "u16"
	case PrimU32:
		return "u32"
	case PrimU64:
		return "u64"
	case PrimIsize:
		return "isize"
	case PrimUsize:
		return "usize"
	case PrimF32:
		return "f32"
	case PrimF64:
		return "f64"
	case PrimDuration:
		return "Duration"
	default:
		return "<error>"
	}
}

func IsInt(t Type) bool {
	t = UnwrapRefined(Resolve(t))
	p, ok := t.(*PrimType)
	if !ok {
		return false
	}
	return p.Kind >= PrimI8 && p.Kind <= PrimUsize || p.Kind == PrimDuration
}

func IsUnsignedInt(t Type) bool {
	t = UnwrapRefined(Resolve(t))
	p, ok := t.(*PrimType)
	if !ok {
		return false
	}
	return (p.Kind >= PrimU8 && p.Kind <= PrimU64) || p.Kind == PrimUsize
}

func IsFloat(t Type) bool {
	t = UnwrapRefined(Resolve(t))
	p, ok := t.(*PrimType)
	return ok && (p.Kind == PrimF32 || p.Kind == PrimF64)
}

func IsNumeric(t Type) bool {
	return IsInt(t) || IsFloat(t)
}

// IntBounds returns the exact [min, max] range for an integer primitive type.
func IntBounds(t Type) (min int64, max int64, ok bool) {
	t = UnwrapRefined(Resolve(t))
	p, isP := t.(*PrimType)
	if !isP {
		return 0, 0, false
	}
	switch p.Kind {
	case PrimI8:
		return -128, 127, true
	case PrimI16:
		return -32768, 32767, true
	case PrimI32:
		return -2147483648, 2147483647, true
	case PrimI64, PrimIsize, PrimDuration:
		return -1 << 62, (1 << 62) - 1, true // safe headroom for octagon arithmetic
	case PrimU8:
		return 0, 255, true
	case PrimU16:
		return 0, 65535, true
	case PrimU32:
		return 0, 4294967295, true
	case PrimU64, PrimUsize:
		return 0, (1 << 62) - 1, true
	default:
		return 0, 0, false
	}
}

// ---------------------------------------------------------------------------
// Inference Type Variables & Generic Type Parameters
// ---------------------------------------------------------------------------

type TypeVar struct {
	ID   int
	Link Type
}

func (*TypeVar) typeTag() {}
func (v *TypeVar) String() string {
	r := Resolve(v)
	if rv, ok := r.(*TypeVar); ok {
		return fmt.Sprintf("?T%d", rv.ID)
	}
	return r.String()
}

type TypeParam struct {
	Name   string
	Bounds []string
}

func (*TypeParam) typeTag()       {}
func (p *TypeParam) String() string { return p.Name }

// ---------------------------------------------------------------------------
// Composite, Algebraic, Reference, Callable & Refined Types
// ---------------------------------------------------------------------------

type FieldInfo struct {
	Name string
	Vis  ast.Visibility
	Type Type
}

type StructType struct {
	Module     string
	Name       string
	Tier       ast.ResourceTier
	TypeParams []string
	TypeArgs   []Type
	Origins    []string
	Fields     []FieldInfo
	Builtin    bool // true for Vec, Map, Set, Deque, BinaryHeap, Bytes, Arena, etc.
}

func (*StructType) typeTag() {}
func (s *StructType) String() string {
	var sb strings.Builder
	sb.WriteString(s.Name)
	if len(s.TypeArgs) > 0 {
		sb.WriteByte('[')
		for i, a := range s.TypeArgs {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(a.String())
		}
		sb.WriteByte(']')
	}
	if len(s.Origins) > 0 {
		sb.WriteString(" of(")
		sb.WriteString(strings.Join(s.Origins, ", "))
		sb.WriteByte(')')
	}
	return sb.String()
}

func (s *StructType) FieldByName(name string) (*FieldInfo, int) {
	for i := range s.Fields {
		if s.Fields[i].Name == name {
			return &s.Fields[i], i
		}
	}
	return nil, -1
}

type VariantInfo struct {
	Name   string
	Tag    int
	Fields []FieldInfo
	Named  bool
}

type EnumType struct {
	Module     string
	Name       string
	Tier       ast.ResourceTier
	TypeParams []string
	TypeArgs   []Type
	Variants   []VariantInfo
}

func (*EnumType) typeTag() {}
func (e *EnumType) String() string {
	if len(e.TypeArgs) == 0 {
		return e.Name
	}
	args := make([]string, len(e.TypeArgs))
	for i, a := range e.TypeArgs {
		args[i] = a.String()
	}
	return fmt.Sprintf("%s[%s]", e.Name, strings.Join(args, ", "))
}

func (e *EnumType) VariantByName(name string) (*VariantInfo, int) {
	for i := range e.Variants {
		if e.Variants[i].Name == name {
			return &e.Variants[i], i
		}
	}
	return nil, -1
}

type TupleType struct {
	Elems []Type
}

func (*TupleType) typeTag() {}
func (t *TupleType) String() string {
	parts := make([]string, len(t.Elems))
	for i, e := range t.Elems {
		parts[i] = e.String()
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

type ArrayType struct {
	Elem Type
	Len  int64
}

func (*ArrayType) typeTag() {}
func (a *ArrayType) String() string {
	return fmt.Sprintf("[%s; %d]", a.Elem.String(), a.Len)
}

type SliceType struct {
	Mut        bool
	Elem       Type
	Provenance []string
}

func (*SliceType) typeTag() {}
func (s *SliceType) String() string {
	prefix := ""
	if s.Mut {
		prefix = "mut "
	}
	res := fmt.Sprintf("%s[%s]", prefix, s.Elem.String())
	if len(s.Provenance) > 0 {
		res += " of(" + strings.Join(s.Provenance, ", ") + ")"
	}
	return res
}

type RefType struct {
	Mut        bool
	Inner      Type
	Provenance []string // modular provenance set `of(a, b)` or `of(static)`
}

func (*RefType) typeTag() {}
func (r *RefType) String() string {
	m := "ref "
	if r.Mut {
		m = "ref mut "
	}
	res := m + r.Inner.String()
	if len(r.Provenance) > 0 {
		res += " of(" + strings.Join(r.Provenance, ", ") + ")"
	}
	return res
}

type DynTraitType struct {
	TraitName string
	TypeArgs  []Type
}

func (*DynTraitType) typeTag() {}
func (d *DynTraitType) String() string {
	if len(d.TypeArgs) == 0 {
		return "dyn " + d.TraitName
	}
	args := make([]string, len(d.TypeArgs))
	for i, a := range d.TypeArgs {
		args[i] = a.String()
	}
	return fmt.Sprintf("dyn %s[%s]", d.TraitName, strings.Join(args, ", "))
}

type UnionType struct {
	Members []Type
}

func (*UnionType) typeTag() {}
func (u *UnionType) String() string {
	parts := make([]string, len(u.Members))
	for i, m := range u.Members {
		parts[i] = m.String()
	}
	return strings.Join(parts, " | ")
}

// MakeUnion flattens and deduplicates a structural error union `E1 | E2`.
func MakeUnion(members ...Type) Type {
	var flat []Type
	seen := map[string]bool{}
	var add func(Type)
	add = func(t Type) {
		t = Resolve(t)
		if u, ok := t.(*UnionType); ok {
			for _, m := range u.Members {
				add(m)
			}
			return
		}
		key := t.String()
		if !seen[key] {
			seen[key] = true
			flat = append(flat, t)
		}
	}
	for _, m := range members {
		add(m)
	}
	if len(flat) == 0 {
		return Never
	}
	if len(flat) == 1 {
		return flat[0]
	}
	return &UnionType{Members: flat}
}

type RefinedType struct {
	Name   string
	Binder string // default "self"
	Base   Type
	Pred   ast.Expr
}

func (*RefinedType) typeTag() {}
func (r *RefinedType) String() string {
	if r.Name != "" {
		return r.Name
	}
	return fmt.Sprintf("{ %s: %s | ... }", r.Binder, r.Base.String())
}

// EffectRow tracks concrete algebraic effects + optional polymorphic row var (`effect e`).
type EffectRow struct {
	Effects map[string]bool
	RowVar  string // e.g. "e" in `fn map[T, U, effect e](...) with e`
}

func PureRow() *EffectRow {
	return &EffectRow{Effects: map[string]bool{}}
}

func NewEffectRow(effs ...string) *EffectRow {
	r := &EffectRow{Effects: make(map[string]bool, len(effs))}
	for _, e := range effs {
		if e != "" {
			r.Effects[e] = true
		}
	}
	return r
}

func (r *EffectRow) IsPure() bool {
	return r == nil || (len(r.Effects) == 0 && r.RowVar == "")
}

func (r *EffectRow) Clone() *EffectRow {
	if r == nil {
		return PureRow()
	}
	out := &EffectRow{Effects: make(map[string]bool, len(r.Effects)), RowVar: r.RowVar}
	for k := range r.Effects {
		out.Effects[k] = true
	}
	return out
}

func (r *EffectRow) Union(other *EffectRow) *EffectRow {
	out := r.Clone()
	if other == nil {
		return out
	}
	for k := range other.Effects {
		out.Effects[k] = true
	}
	if out.RowVar == "" && other.RowVar != "" {
		out.RowVar = other.RowVar
	}
	return out
}

func (r *EffectRow) Has(eff string) bool {
	if r == nil {
		return false
	}
	if r.Effects[eff] || r.Effects["IO"] {
		return true
	}
	return false
}

func (r *EffectRow) Sorted() []string {
	if r == nil {
		return nil
	}
	out := make([]string, 0, len(r.Effects))
	for k := range r.Effects {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (r *EffectRow) String() string {
	if r.IsPure() {
		return "{}"
	}
	parts := r.Sorted()
	if r.RowVar != "" {
		parts = append(parts, r.RowVar)
	}
	return strings.Join(parts, " + ")
}

type FnType struct {
	TypeParams []string
	EffectVars []string
	Params     []Type
	ParamModes []ast.ParamMode
	Ret        Type
	Effects    *EffectRow
	Throws     []Type
	IsOwn      bool
	IsOnce     bool
	IsMut      bool
	IsMust     bool
}

func (*FnType) typeTag() {}
func (f *FnType) String() string {
	var sb strings.Builder
	if f.IsOwn {
		sb.WriteString("own ")
	} else if f.IsOnce {
		sb.WriteString("once ")
	} else if f.IsMut {
		sb.WriteString("mut ")
	}
	sb.WriteString("fn(")
	for i, p := range f.Params {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(p.String())
	}
	sb.WriteByte(')')
	if f.Ret != nil && f.Ret != Unit {
		sb.WriteString(" -> ")
		sb.WriteString(f.Ret.String())
	}
	if f.Effects != nil && !f.Effects.IsPure() {
		sb.WriteString(" with ")
		sb.WriteString(f.Effects.String())
	}
	if len(f.Throws) > 0 {
		sb.WriteString(" throws ")
		for i, t := range f.Throws {
			if i > 0 {
				sb.WriteString(" | ")
			}
			sb.WriteString(t.String())
		}
	}
	return sb.String()
}

// ---------------------------------------------------------------------------
// Resolution, Conditional Linearity (`must`), Copy, Substitution & Unification
// ---------------------------------------------------------------------------

func Resolve(t Type) Type {
	for {
		tv, ok := t.(*TypeVar)
		if !ok || tv.Link == nil {
			return t
		}
		t = tv.Link
	}
}

func UnwrapRefined(t Type) Type {
	for {
		t = Resolve(t)
		rt, ok := t.(*RefinedType)
		if !ok {
			return t
		}
		t = rt.Base
	}
}

func UnwrapRef(t Type) Type {
	t = Resolve(t)
	if r, ok := t.(*RefType); ok {
		return Resolve(r.Inner)
	}
	return t
}

// IsMust returns true if a value of type t carries a linear `must` obligation.
// Crucially, containers like Vec[File], Option[File], Result[File, E], tuples,
// and user structs AUTOMATICALLY inherit `must` iff any field/type-arg is `must`!
func IsMust(t Type) bool {
	return isMustVisited(t, map[string]bool{})
}

func isMustVisited(t Type, seen map[string]bool) bool {
	if t == nil {
		return false
	}
	t = UnwrapRefined(Resolve(t))
	switch x := t.(type) {
	case *StructType:
		if x.Tier == ast.TierMust {
			return true
		}
		key := x.String()
		if seen[key] {
			return false
		}
		seen[key] = true
		for _, a := range x.TypeArgs {
			if isMustVisited(a, seen) {
				return true
			}
		}
		for _, f := range x.Fields {
			if isMustVisited(f.Type, seen) {
				return true
			}
		}
		return false
	case *EnumType:
		if x.Tier == ast.TierMust {
			return true
		}
		key := x.String()
		if seen[key] {
			return false
		}
		seen[key] = true
		for _, a := range x.TypeArgs {
			if isMustVisited(a, seen) {
				return true
			}
		}
		for _, v := range x.Variants {
			for _, f := range v.Fields {
				if isMustVisited(f.Type, seen) {
					return true
				}
			}
		}
		return false
	case *TupleType:
		for _, e := range x.Elems {
			if isMustVisited(e, seen) {
				return true
			}
		}
		return false
	case *ArrayType:
		return isMustVisited(x.Elem, seen)
	default:
		return false
	}
}

// IsCopy returns true if values of type t are trivially bitwise-copyable.
func IsCopy(t Type) bool {
	if t == nil {
		return true
	}
	t = UnwrapRefined(Resolve(t))
	switch x := t.(type) {
	case *PrimType:
		return x.Kind != PrimStr // strings are owned UTF-8 buffers unless borrowed as `ref str`
	case *RefType:
		return !x.Mut
	case *SliceType:
		return !x.Mut
	case *StructType:
		return x.Tier == ast.TierCopy
	case *EnumType:
		return x.Tier == ast.TierCopy
	case *TupleType:
		for _, e := range x.Elems {
			if !IsCopy(e) {
				return false
			}
		}
		return true
	case *ArrayType:
		return IsCopy(x.Elem)
	default:
		return false
	}
}

func (r *RefType) IsMutRef() bool   { return r.Mut }
func (s *SliceType) IsMutRef() bool { return s.Mut }

type isMutRef interface {
	IsMutRef() bool
}

// Subst replaces TypeParams with concrete Types across an entire type tree.
func Subst(t Type, mapping map[string]Type) Type {
	if t == nil || len(mapping) == 0 {
		return t
	}
	t = Resolve(t)
	switch x := t.(type) {
	case *TypeParam:
		if repl, ok := mapping[x.Name]; ok {
			return repl
		}
		return x
	case *StructType:
		if len(x.TypeArgs) == 0 && len(x.Fields) == 0 {
			return x
		}
		cp := *x
		if len(x.TypeArgs) > 0 {
			cp.TypeArgs = make([]Type, len(x.TypeArgs))
			for i, a := range x.TypeArgs {
				cp.TypeArgs[i] = Subst(a, mapping)
			}
		}
		if len(x.Fields) > 0 {
			cp.Fields = make([]FieldInfo, len(x.Fields))
			for i, f := range x.Fields {
				cp.Fields[i] = FieldInfo{Name: f.Name, Vis: f.Vis, Type: Subst(f.Type, mapping)}
			}
		}
		return &cp
	case *EnumType:
		cp := *x
		if len(x.TypeArgs) > 0 {
			cp.TypeArgs = make([]Type, len(x.TypeArgs))
			for i, a := range x.TypeArgs {
				cp.TypeArgs[i] = Subst(a, mapping)
			}
		}
		if len(x.Variants) > 0 {
			cp.Variants = make([]VariantInfo, len(x.Variants))
			for i, v := range x.Variants {
				nv := v
				nv.Fields = make([]FieldInfo, len(v.Fields))
				for j, f := range v.Fields {
					nv.Fields[j] = FieldInfo{Name: f.Name, Vis: f.Vis, Type: Subst(f.Type, mapping)}
				}
				cp.Variants[i] = nv
			}
		}
		return &cp
	case *TupleType:
		elems := make([]Type, len(x.Elems))
		for i, e := range x.Elems {
			elems[i] = Subst(e, mapping)
		}
		return &TupleType{Elems: elems}
	case *ArrayType:
		return &ArrayType{Elem: Subst(x.Elem, mapping), Len: x.Len}
	case *SliceType:
		return &SliceType{Mut: x.Mut, Elem: Subst(x.Elem, mapping), Provenance: x.Provenance}
	case *RefType:
		return &RefType{Mut: x.Mut, Inner: Subst(x.Inner, mapping), Provenance: x.Provenance}
	case *DynTraitType:
		args := make([]Type, len(x.TypeArgs))
		for i, a := range x.TypeArgs {
			args[i] = Subst(a, mapping)
		}
		return &DynTraitType{TraitName: x.TraitName, TypeArgs: args}
	case *UnionType:
		mems := make([]Type, len(x.Members))
		for i, m := range x.Members {
			mems[i] = Subst(m, mapping)
		}
		return MakeUnion(mems...)
	case *RefinedType:
		return &RefinedType{Name: x.Name, Binder: x.Binder, Base: Subst(x.Base, mapping), Pred: x.Pred}
	case *FnType:
		cp := *x
		cp.Params = make([]Type, len(x.Params))
		for i, p := range x.Params {
			cp.Params[i] = Subst(p, mapping)
		}
		cp.Ret = Subst(x.Ret, mapping)
		if len(x.Throws) > 0 {
			cp.Throws = make([]Type, len(x.Throws))
			for i, th := range x.Throws {
				cp.Throws[i] = Subst(th, mapping)
			}
		}
		return &cp
	default:
		return t
	}
}

// Equal checks structural equality of two resolved types.
func Equal(a, b Type) bool {
	a = Resolve(a)
	b = Resolve(b)
	if a == b {
		return true
	}
	if a == ErrType || b == ErrType || a == Never || b == Never {
		return true
	}
	switch x := a.(type) {
	case *PrimType:
		if y, ok := b.(*PrimType); ok {
			return x.Kind == y.Kind
		}
	case *TypeParam:
		if y, ok := b.(*TypeParam); ok {
			return x.Name == y.Name
		}
	case *StructType:
		if y, ok := b.(*StructType); ok {
			if x.Name != y.Name || len(x.TypeArgs) != len(y.TypeArgs) {
				return false
			}
			for i := range x.TypeArgs {
				if !Equal(x.TypeArgs[i], y.TypeArgs[i]) {
					return false
				}
			}
			return true
		}
	case *EnumType:
		if y, ok := b.(*EnumType); ok {
			if x.Name != y.Name || len(x.TypeArgs) != len(y.TypeArgs) {
				return false
			}
			for i := range x.TypeArgs {
				if !Equal(x.TypeArgs[i], y.TypeArgs[i]) {
					return false
				}
			}
			return true
		}
	case *TupleType:
		if y, ok := b.(*TupleType); ok && len(x.Elems) == len(y.Elems) {
			for i := range x.Elems {
				if !Equal(x.Elems[i], y.Elems[i]) {
					return false
				}
			}
			return true
		}
	case *ArrayType:
		if y, ok := b.(*ArrayType); ok {
			return x.Len == y.Len && Equal(x.Elem, y.Elem)
		}
	case *SliceType:
		if y, ok := b.(*SliceType); ok {
			return x.Mut == y.Mut && Equal(x.Elem, y.Elem)
		}
	case *RefType:
		if y, ok := b.(*RefType); ok {
			return x.Mut == y.Mut && Equal(x.Inner, y.Inner)
		}
	case *DynTraitType:
		if y, ok := b.(*DynTraitType); ok {
			return x.TraitName == y.TraitName
		}
	case *RefinedType:
		if y, ok := b.(*RefinedType); ok {
			return x.Name == y.Name && Equal(x.Base, y.Base)
		}
		return Equal(x.Base, b)
	case *UnionType:
		if y, ok := b.(*UnionType); ok && len(x.Members) == len(y.Members) {
			for i := range x.Members {
				if !Equal(x.Members[i], y.Members[i]) {
					return false
				}
			}
			return true
		}
	case *FnType:
		if y, ok := b.(*FnType); ok && len(x.Params) == len(y.Params) {
			for i := range x.Params {
				if !Equal(x.Params[i], y.Params[i]) {
					return false
				}
			}
			return Equal(x.Ret, y.Ret)
		}
	}
	if yr, ok := b.(*RefinedType); ok {
		return Equal(a, yr.Base)
	}
	return false
}

// Unify performs Hindley-Milner unification of types a and b, updating TypeVars in place.
func Unify(a, b Type) error {
	a = Resolve(a)
	b = Resolve(b)
	if a == b || a == ErrType || b == ErrType || a == Never || b == Never {
		return nil
	}
	if tv, ok := a.(*TypeVar); ok {
		if occurs(tv, b) {
			return fmt.Errorf("infinite recursive type `%s`", b.String())
		}
		tv.Link = b
		return nil
	}
	if tv, ok := b.(*TypeVar); ok {
		if occurs(tv, a) {
			return fmt.Errorf("infinite recursive type `%s`", a.String())
		}
		tv.Link = a
		return nil
	}
	// Transparently allow refined type -> base type subtyping
	if ra, ok := a.(*RefinedType); ok {
		if rb, ok2 := b.(*RefinedType); ok2 && ra.Name == rb.Name {
			return Unify(ra.Base, rb.Base)
		}
		return Unify(ra.Base, b)
	}
	if rb, ok := b.(*RefinedType); ok {
		return Unify(a, rb.Base)
	}
	// Structural union inclusion: `E1` fits into `E1 | E2`
	if ub, ok := b.(*UnionType); ok {
		if ua, ok2 := a.(*UnionType); ok2 {
			for _, am := range ua.Members {
				if !unionContains(ub, am) {
					return fmt.Errorf("expected `%s`, found `%s`", b.String(), a.String())
				}
			}
			return nil
		}
		if unionContains(ub, a) {
			return nil
		}
	}
	// Auto-borrow coercion: owned `T` matches `ref T` (immutable borrow)
	if rb, ok := b.(*RefType); ok && !rb.Mut {
		if ra, ok2 := a.(*RefType); ok2 {
			return Unify(ra.Inner, rb.Inner)
		}
		return Unify(a, rb.Inner)
	}
	if ra, ok := a.(*RefType); ok && !ra.Mut {
		if rb, ok2 := b.(*RefType); ok2 {
			return Unify(ra.Inner, rb.Inner)
		}
		return Unify(ra.Inner, b)
	}
	// Slice coercion: Vec[T] or [T; N] coerces to borrowed slice [T]
	if sb, ok := b.(*SliceType); ok {
		if sa, ok2 := a.(*SliceType); ok2 {
			return Unify(sa.Elem, sb.Elem)
		}
		if aa, ok2 := a.(*ArrayType); ok2 {
			return Unify(aa.Elem, sb.Elem)
		}
		if st, ok2 := a.(*StructType); ok2 && st.Name == "Vec" && len(st.TypeArgs) == 1 {
			return Unify(st.TypeArgs[0], sb.Elem)
		}
	}

	switch x := a.(type) {
	case *PrimType:
		if y, ok := b.(*PrimType); ok {
			if x.Kind == y.Kind {
				return nil
			}
			// Allow integer literal / compatible int unification when explicitly widened or inferred
			if IsInt(x) && IsInt(y) && (x.Kind == PrimI64 || y.Kind == PrimI64) {
				// Exact integer mismatch between distinct explicit widths should fail unless one is default i64 literal;
				// handled cleanly in checker with literal coercion!
			}
		}
	case *TypeParam:
		if y, ok := b.(*TypeParam); ok && x.Name == y.Name {
			return nil
		}
	case *StructType:
		if y, ok := b.(*StructType); ok && x.Name == y.Name && len(x.TypeArgs) == len(y.TypeArgs) {
			for i := range x.TypeArgs {
				if err := Unify(x.TypeArgs[i], y.TypeArgs[i]); err != nil {
					return err
				}
			}
			return nil
		}
	case *EnumType:
		if y, ok := b.(*EnumType); ok && x.Name == y.Name && len(x.TypeArgs) == len(y.TypeArgs) {
			for i := range x.TypeArgs {
				if err := Unify(x.TypeArgs[i], y.TypeArgs[i]); err != nil {
					return err
				}
			}
			return nil
		}
	case *TupleType:
		if y, ok := b.(*TupleType); ok && len(x.Elems) == len(y.Elems) {
			for i := range x.Elems {
				if err := Unify(x.Elems[i], y.Elems[i]); err != nil {
					return err
				}
			}
			return nil
		}
	case *ArrayType:
		if y, ok := b.(*ArrayType); ok && x.Len == y.Len {
			return Unify(x.Elem, y.Elem)
		}
	case *RefType:
		if y, ok := b.(*RefType); ok && x.Mut == y.Mut {
			return Unify(x.Inner, y.Inner)
		}
	case *DynTraitType:
		if y, ok := b.(*DynTraitType); ok && x.TraitName == y.TraitName {
			return nil
		}
	case *FnType:
		if y, ok := b.(*FnType); ok && len(x.Params) == len(y.Params) {
			for i := range x.Params {
				if err := Unify(x.Params[i], y.Params[i]); err != nil {
					return err
				}
			}
			return Unify(x.Ret, y.Ret)
		}
	}
	return fmt.Errorf("type mismatch: expected `%s`, found `%s`", b.String(), a.String())
}

func unionContains(u *UnionType, t Type) bool {
	for _, m := range u.Members {
		if Equal(m, t) {
			return true
		}
	}
	return false
}

func occurs(tv *TypeVar, t Type) bool {
	t = Resolve(t)
	if t == tv {
		return true
	}
	switch x := t.(type) {
	case *StructType:
		for _, a := range x.TypeArgs {
			if occurs(tv, a) {
				return true
			}
		}
	case *EnumType:
		for _, a := range x.TypeArgs {
			if occurs(tv, a) {
				return true
			}
		}
	case *TupleType:
		for _, e := range x.Elems {
			if occurs(tv, e) {
				return true
			}
		}
	case *ArrayType:
		return occurs(tv, x.Elem)
	case *SliceType:
		return occurs(tv, x.Elem)
	case *RefType:
		return occurs(tv, x.Inner)
	case *FnType:
		for _, p := range x.Params {
			if occurs(tv, p) {
				return true
			}
		}
		return occurs(tv, x.Ret)
	}
	return false
}
