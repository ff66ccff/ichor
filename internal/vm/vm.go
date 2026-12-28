package vm

import (
	"bytes"
	"container/heap"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"html"
	"ichor/internal/ast"
	"ichor/internal/checker"
	"ichor/internal/lexer"
	"ichor/internal/module"
	"io"
	"math"
	"math/bits"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// ValKind tags dynamic values inside the Ichor VM & Comptime Evaluator.
type ValKind int

const (
	ValUnit ValKind = iota
	ValInt
	ValFloat
	ValBool
	ValChar
	ValStr
	ValDuration
	ValStruct
	ValEnum
	ValTuple
	ValArray
	ValVec
	ValMap
	ValSet
	ValDeque
	ValHeap
	ValBytes
	ValBuilder
	ValClosure
	ValIter
	ValRange
	ValArena
	ValFile
	ValJsonDoc
	ValJsonBuilder
	ValRegex
	ValUiNode
	ValRng
	ValAtomic
	ValFieldMeta
	ValHandlerVal
)

// Value is a tagged runtime value in the Ichor VM.
type Value struct {
	Kind    ValKind
	Int     int64
	Float   float64
	Bool    bool
	Str     string
	Type    string // struct/enum type name
	Variant string // enum variant name
	Fields  map[string]*Value
	Elems   []*Value
	MapData map[string]*Value
	MapKeys []string
	Bytes   []byte
	Builder *strings.Builder
	Closure *ClosureVal
	Iter    *IterVal
	Range   *RangeVal
	Ui      *UiNodeVal
	JsonObj any
	Regex   *regexp.Regexp
	Rng     *xoshiro256
	Atom    *int64
	Handler *HandlerInstance
}

type ClosureVal struct {
	Params []ast.Param
	Body   ast.Expr
	Env    *Env
}

type IterVal struct {
	Items []*Value
}

type RangeVal struct {
	Start     int64
	End       int64
	Inclusive bool
}

type UiNodeVal struct {
	Tag      string
	ID       string
	Classes  []string
	Attrs    map[string]string
	Text     string
	Children []*UiNodeVal
}

type HandlerInstance struct {
	Kind    string // "deterministic", "clock_fixed", "fs_memory", "arena", "user"
	Seed    int64
	FixedNs int64
	MemFS   map[string]string
	Decl    *ast.HandlerDecl
	Env     *Env
}

func (v *Value) String() string {
	if v == nil {
		return "()"
	}
	switch v.Kind {
	case ValUnit:
		return "()"
	case ValInt:
		return strconv.FormatInt(v.Int, 10)
	case ValFloat:
		return strconv.FormatFloat(v.Float, 'g', -1, 64)
	case ValBool:
		return strconv.FormatBool(v.Bool)
	case ValChar:
		return string(rune(v.Int))
	case ValStr:
		return v.Str
	case ValDuration:
		if v.Int%1_000_000_000 == 0 {
			return fmt.Sprintf("%ds", v.Int/1_000_000_000)
		}
		if v.Int%1_000_000 == 0 {
			return fmt.Sprintf("%dms", v.Int/1_000_000)
		}
		if v.Int%1_000 == 0 {
			return fmt.Sprintf("%dus", v.Int/1_000)
		}
		return fmt.Sprintf("%dns", v.Int)
	case ValTuple:
		parts := make([]string, len(v.Elems))
		for i, e := range v.Elems {
			parts[i] = e.String()
		}
		return "(" + strings.Join(parts, ", ") + ")"
	case ValArray, ValVec:
		parts := make([]string, len(v.Elems))
		for i, e := range v.Elems {
			parts[i] = e.String()
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case ValEnum:
		if len(v.Elems) == 0 {
			return v.Variant
		}
		parts := make([]string, len(v.Elems))
		for i, e := range v.Elems {
			parts[i] = e.String()
		}
		return fmt.Sprintf("%s(%s)", v.Variant, strings.Join(parts, ", "))
	case ValStruct:
		keys := make([]string, 0, len(v.Fields))
		for k := range v.Fields {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = fmt.Sprintf("%s: %s", k, v.Fields[k].String())
		}
		return fmt.Sprintf("%s { %s }", v.Type, strings.Join(parts, ", "))
	case ValUiNode:
		return renderUiHTML(v.Ui)
	default:
		return fmt.Sprintf("<%s>", v.Type)
	}
}

func (v *Value) Equal(o *Value) bool {
	if v == nil || o == nil {
		return v == o
	}
	if v.Kind != o.Kind {
		if v.Kind == ValInt && o.Kind == ValDuration {
			return v.Int == o.Int
		}
		if v.Kind == ValDuration && o.Kind == ValInt {
			return v.Int == o.Int
		}
		return false
	}
	switch v.Kind {
	case ValUnit:
		return true
	case ValInt, ValChar, ValDuration:
		return v.Int == o.Int
	case ValFloat:
		return v.Float == o.Float
	case ValBool:
		return v.Bool == o.Bool
	case ValStr:
		return v.Str == o.Str
	case ValEnum:
		if v.Variant != o.Variant || len(v.Elems) != len(o.Elems) {
			return false
		}
		for i := range v.Elems {
			if !v.Elems[i].Equal(o.Elems[i]) {
				return false
			}
		}
		return true
	case ValTuple, ValArray, ValVec:
		if len(v.Elems) != len(o.Elems) {
			return false
		}
		for i := range v.Elems {
			if !v.Elems[i].Equal(o.Elems[i]) {
				return false
			}
		}
		return true
	case ValStruct:
		if v.Type != o.Type || len(v.Fields) != len(o.Fields) {
			return false
		}
		for k, fv := range v.Fields {
			if !fv.Equal(o.Fields[k]) {
				return false
			}
		}
		return true
	}
	return v == o
}

// ---------------------------------------------------------------------------
// Control-Flow Signals & REAL One-Shot Delimited Continuations (`ctl`/`resume`)
// ---------------------------------------------------------------------------

type flowSignal int

const (
	flowNone flowSignal = iota
	flowReturn
	flowBreak
	flowContinue
	flowBecome
	flowThrow
	flowCancel
)

type signal struct {
	kind     flowSignal
	val      *Value
	tailFn   string
	tailArgs []*Value
}

// effectRequest is sent across a synchronized fiber channel when a `ctl` or `sync`
// algebraic effect operation is performed inside a `handle` block!
type effectRequest struct {
	effect   string
	op       string
	args     []*Value
	resumeCh chan resumeMsg
}

type resumeMsg struct {
	val    *Value
	cancel bool
}

type effectFrame struct {
	handled map[string]bool
	reqCh   chan effectRequest
}

type resumeSlot struct {
	ch      chan resumeMsg
	resumed bool
}

// Env is a lexically scoped environment chain supporting capturing closures and effect frames.
type Env struct {
	parent     *Env
	vars       map[string]*Value
	effFrames  []*effectFrame
	simClock   *simRuntime
	fixedClock *int64
	memFS      map[string]string
	resume     *resumeSlot
}

func newEnv(parent *Env) *Env {
	e := &Env{parent: parent, vars: map[string]*Value{}}
	if parent != nil {
		e.effFrames = parent.effFrames
		e.simClock = parent.simClock
		e.fixedClock = parent.fixedClock
		e.memFS = parent.memFS
		e.resume = parent.resume
	}
	return e
}

func (e *Env) define(name string, v *Value) {
	e.vars[name] = v
}

func (e *Env) get(name string) (*Value, bool) {
	for cur := e; cur != nil; cur = cur.parent {
		if v, ok := cur.vars[name]; ok {
			return v, true
		}
	}
	return nil, false
}

func (e *Env) set(name string, v *Value) bool {
	for cur := e; cur != nil; cur = cur.parent {
		if _, ok := cur.vars[name]; ok {
			cur.vars[name] = v
			return true
		}
	}
	return false
}

// simRuntime implements REAL deterministic discrete-event virtual-time concurrency!
type simRuntime struct {
	nowNs int64
	rng   *xoshiro256
}

// VM executes verified Ichor programs with full algebraic effects, O(1)-stack tail calls,
// deterministic concurrency, comptime reflection, and stdlib batteries.
type VM struct {
	prog       *module.Program
	chk        *checker.Result
	Stdout     io.Writer
	Stderr     io.Writer
	globals    *Env
	fns        map[string]*ast.FnDecl
	methods    map[string]map[string]*ast.FnDecl
	blankets   []*checker.TraitImpl
	structs    map[string]*ast.StructDecl
	enums      map[string]*ast.EnumDecl
	handlers   map[string]*ast.HandlerDecl
	modAliases map[string]map[string]string
	curMod     string
	fuel       int64 // optional comptime fuel limit (0 = unlimited)
}

func New(prog *module.Program, chk *checker.Result) *VM {
	v := &VM{
		prog:       prog,
		chk:        chk,
		Stdout:     os.Stdout,
		Stderr:     os.Stderr,
		globals:    newEnv(nil),
		fns:        map[string]*ast.FnDecl{},
		methods:    map[string]map[string]*ast.FnDecl{},
		structs:    map[string]*ast.StructDecl{},
		enums:      map[string]*ast.EnumDecl{},
		handlers:   map[string]*ast.HandlerDecl{},
		modAliases: map[string]map[string]string{},
	}
	if chk != nil {
		v.blankets = chk.TraitImpls
	}
	v.loadProgram()
	return v
}

func (v *VM) loadProgram() {
	for _, mk := range v.prog.Order {
		f := v.prog.Modules[mk].File
		v.modAliases[mk] = map[string]string{}
		for _, it := range f.Items {
			switch d := it.(type) {
			case *ast.UseDecl:
				depKey := strings.Join(d.Path, ".")
				alias := d.Path[len(d.Path)-1]
				if d.Alias != "" {
					alias = d.Alias
				}
				v.modAliases[mk][alias] = depKey
			case *ast.FnDecl:
				if d.Body != nil || d.ExprBody != nil {
					v.fns[mk+"."+d.Name] = d
					if mk == "main" || d.Vis == ast.VisPub {
						v.fns[d.Name] = d
					}
				}
			case *ast.StructDecl:
				v.structs[d.Name] = d
			case *ast.EnumDecl:
				v.enums[d.Name] = d
			case *ast.HandlerDecl:
				v.handlers[d.Name] = d
			case *ast.ImplDecl:
				tname := ""
				if nt, ok := d.Target.(*ast.NamedType); ok && len(nt.Path) > 0 {
					tname = nt.Path[len(nt.Path)-1]
				}
				if tname != "" {
					if _, ok := v.methods[tname]; !ok {
						v.methods[tname] = map[string]*ast.FnDecl{}
					}
					for _, m := range d.Methods {
						if m.Body != nil || m.ExprBody != nil {
							v.methods[tname][m.Name] = m
						}
					}
				}
			}
		}
	}
	// Evaluate top-level consts & statics in topological order
	for _, mk := range v.prog.Order {
		v.curMod = mk
		f := v.prog.Modules[mk].File
		for _, it := range f.Items {
			switch d := it.(type) {
			case *ast.ConstDecl:
				val, _ := v.evalExpr(d.Value, v.globals)
				v.globals.define(d.Name, val)
				v.globals.define(mk+"."+d.Name, val)
			case *ast.StaticDecl:
				val, _ := v.evalExpr(d.Value, v.globals)
				v.globals.define(d.Name, val)
				v.globals.define(mk+"."+d.Name, val)
			}
		}
	}
	v.curMod = "main"
}

// RunMain executes `main()` and returns its integer exit code.
func (v *VM) RunMain() (int, error) {
	fn, ok := v.fns["main.main"]
	if !ok {
		fn, ok = v.fns["main"]
	}
	if !ok {
		return 0, fmt.Errorf("no `main` function found")
	}
	var retErr error
	var exitCode int
	func() {
		defer func() {
			if r := recover(); r != nil {
				retErr = fmt.Errorf("runtime panic: %v", r)
			}
		}()
		val, sig := v.callFn(fn, nil, newEnv(v.globals))
		if sig.kind == flowThrow {
			retErr = fmt.Errorf("uncaught thrown error: %s", sig.val.String())
			return
		}
		if val != nil && val.Kind == ValInt {
			exitCode = int(val.Int)
		}
	}()
	return exitCode, retErr
}

// RunTest executes a single `test "name" { ... }` block.
func (v *VM) RunTest(td *ast.TestDecl) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	_, sig := v.evalBlock(td.Body, newEnv(v.globals))
	if sig.kind == flowThrow {
		return fmt.Errorf("uncaught error: %s", sig.val.String())
	}
	return nil
}

// RunProperty executes a `property "name" (params...) { ... }` block with concrete arguments.
func (v *VM) RunProperty(pd *ast.PropertyDecl, args []*Value) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	env := newEnv(v.globals)
	for i, pr := range pd.Params {
		if i < len(args) {
			env.define(pr.Name, args[i])
		}
	}
	_, sig := v.evalBlock(pd.Body, env)
	if sig.kind == flowThrow {
		return fmt.Errorf("uncaught error: %s", sig.val.String())
	}
	return nil
}

// EvalReplExpr evaluates an interactive expression in the persistent global env.
func (v *VM) EvalReplExpr(e ast.Expr) (val *Value, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	val, sig := v.evalExpr(e, v.globals)
	if sig.kind == flowThrow {
		return nil, fmt.Errorf("uncaught error: %s", sig.val.String())
	}
	return val, nil
}

// EvalReplStmt executes a statement in the persistent global env.
func (v *VM) EvalReplStmt(s ast.Stmt) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	_, sig := v.evalStmt(s, v.globals)
	if sig.kind == flowThrow {
		return fmt.Errorf("uncaught error: %s", sig.val.String())
	}
	return nil
}

// callFn executes a function with O(1)-stack `become` tail-call trampoline!
func (v *VM) callFn(fn *ast.FnDecl, args []*Value, callEnv *Env) (*Value, signal) {
	curFn := fn
	curArgs := args
	for {
		env := newEnv(v.globals)
		env.effFrames = callEnv.effFrames
		env.simClock = callEnv.simClock
		env.fixedClock = callEnv.fixedClock
		env.memFS = callEnv.memFS
		for i, pr := range curFn.Params {
			if i < len(curArgs) {
				env.define(pr.Name, curArgs[i])
			} else {
				env.define(pr.Name, &Value{Kind: ValUnit})
			}
		}
		var val *Value
		var sig signal
		if curFn.ExprBody != nil {
			val, sig = v.evalExpr(curFn.ExprBody, env)
		} else if curFn.Body != nil {
			val, sig = v.evalBlock(curFn.Body, env)
		} else {
			return &Value{Kind: ValUnit}, signal{}
		}
		if sig.kind == flowReturn {
			return sig.val, signal{}
		}
		if sig.kind == flowBecome {
			nextFn, ok := v.fns[sig.tailFn]
			if !ok {
				nextFn = curFn
			}
			curFn = nextFn
			curArgs = sig.tailArgs
			continue
		}
		if sig.kind == flowThrow || sig.kind == flowCancel {
			return nil, sig
		}
		return val, signal{}
	}
}

func (v *VM) evalBlock(blk *ast.BlockExpr, parentEnv *Env) (*Value, signal) {
	env := newEnv(parentEnv)
	var defers []ast.Expr
	var errDefers []ast.Expr

	runDefers := func(isErr bool) {
		// Run LIFO!
		if isErr {
			for i := len(errDefers) - 1; i >= 0; i-- {
				_, _ = v.evalExpr(errDefers[i], env)
			}
		}
		for i := len(defers) - 1; i >= 0; i-- {
			_, _ = v.evalExpr(defers[i], env)
		}
	}

	for _, s := range blk.Stmts {
		if ds, ok := s.(*ast.DeferStmt); ok {
			if ds.IsErrDefer {
				errDefers = append(errDefers, ds.Expr)
			} else {
				defers = append(defers, ds.Expr)
			}
			continue
		}
		_, sig := v.evalStmt(s, env)
		if sig.kind != flowNone {
			runDefers(sig.kind == flowThrow || sig.kind == flowCancel)
			return nil, sig
		}
	}
	var tail *Value = &Value{Kind: ValUnit}
	var sig signal
	if blk.Tail != nil {
		tail, sig = v.evalExpr(blk.Tail, env)
	}
	runDefers(sig.kind == flowThrow || sig.kind == flowCancel)
	return tail, sig
}

func (v *VM) evalStmt(s ast.Stmt, env *Env) (*Value, signal) {
	switch x := s.(type) {
	case *ast.LetStmt:
		val := &Value{Kind: ValUnit}
		if x.Value != nil {
			var sig signal
			val, sig = v.evalExpr(x.Value, env)
			if sig.kind != flowNone {
				return nil, sig
			}
		}
		bindPatternVal(x.Pat, val, env)
		return &Value{Kind: ValUnit}, signal{}
	case *ast.ExprStmt:
		return v.evalExpr(x.Expr, env)
	case *ast.CheckStmt:
		cv, sig := v.evalExpr(x.Cond, env)
		if sig.kind != flowNone {
			return nil, sig
		}
		if !cv.Bool {
			return v.evalExpr(x.Else, env)
		}
		return &Value{Kind: ValUnit}, signal{}
	case *ast.AssertStmt:
		cv, sig := v.evalExpr(x.Cond, env)
		if sig.kind != flowNone {
			return nil, sig
		}
		if !cv.Bool {
			msg := "assertion failed"
			if x.Msg != nil {
				mv, _ := v.evalExpr(x.Msg, env)
				if mv != nil {
					msg = mv.String()
				}
			}
			panic(msg)
		}
		return &Value{Kind: ValUnit}, signal{}
	}
	return &Value{Kind: ValUnit}, signal{}
}

func (v *VM) evalExpr(e ast.Expr, env *Env) (*Value, signal) {
	if e == nil {
		return &Value{Kind: ValUnit}, signal{}
	}
	switch x := e.(type) {
	case *ast.IntLitExpr:
		return &Value{Kind: ValInt, Int: x.Value}, signal{}
	case *ast.FloatLitExpr:
		return &Value{Kind: ValFloat, Float: x.Value}, signal{}
	case *ast.DurationLitExpr:
		return &Value{Kind: ValDuration, Int: x.Nanos}, signal{}
	case *ast.BoolLitExpr:
		return &Value{Kind: ValBool, Bool: x.Value}, signal{}
	case *ast.CharLitExpr:
		return &Value{Kind: ValChar, Int: int64(x.Value)}, signal{}
	case *ast.ByteStrLitExpr:
		cp := append([]byte(nil), x.Value...)
		return &Value{Kind: ValBytes, Bytes: cp}, signal{}
	case *ast.StrLitExpr:
		return &Value{Kind: ValStr, Str: x.Value}, signal{}
	case *ast.TagStrExpr:
		if !x.HasInterp {
			return &Value{Kind: ValStr, Str: x.Value}, signal{}
		}
		var sb strings.Builder
		for _, part := range x.Parts {
			if part.Expr == nil {
				sb.WriteString(part.Text)
			} else {
				pv, sig := v.evalExpr(part.Expr, env)
				if sig.kind != flowNone {
					return nil, sig
				}
				sb.WriteString(pv.String())
			}
		}
		return &Value{Kind: ValStr, Str: sb.String()}, signal{}
	case *ast.InterpStrExpr:
		var sb strings.Builder
		for _, part := range x.Parts {
			if part.Expr == nil {
				sb.WriteString(part.Text)
			} else {
				pv, sig := v.evalExpr(part.Expr, env)
				if sig.kind != flowNone {
					return nil, sig
				}
				sb.WriteString(pv.String())
			}
		}
		return &Value{Kind: ValStr, Str: sb.String()}, signal{}
	case *ast.IdentExpr:
		if val, ok := env.get(x.Name); ok {
			return val, signal{}
		}
		return &Value{Kind: ValUnit, Type: x.Name}, signal{}
	case *ast.LeadingDotExpr:
		elems := make([]*Value, 0, len(x.Args))
		for _, a := range x.Args {
			av, sig := v.evalExpr(a.Val, env)
			if sig.kind != flowNone {
				return nil, sig
			}
			elems = append(elems, av)
		}
		return &Value{Kind: ValEnum, Variant: x.Name, Elems: elems}, signal{}

	case *ast.UnaryExpr:
		iv, sig := v.evalExpr(x.Expr, env)
		if sig.kind != flowNone {
			return nil, sig
		}
		switch x.Op {
		case lexer.Minus:
			if iv.Kind == ValFloat {
				return &Value{Kind: ValFloat, Float: -iv.Float}, signal{}
			}
			return &Value{Kind: ValInt, Int: -iv.Int}, signal{}
		case lexer.Bang:
			return &Value{Kind: ValBool, Bool: !iv.Bool}, signal{}
		case lexer.Tilde:
			return &Value{Kind: ValInt, Int: ^iv.Int}, signal{}
		default:
			return iv, signal{}
		}

	case *ast.BinaryExpr:
		// Short-circuit `&&` and `||`!
		if x.Op == lexer.AmpAmp {
			lv, sig := v.evalExpr(x.Left, env)
			if sig.kind != flowNone {
				return nil, sig
			}
			if !lv.Bool {
				return &Value{Kind: ValBool, Bool: false}, signal{}
			}
			return v.evalExpr(x.Right, env)
		}
		if x.Op == lexer.PipePipe {
			lv, sig := v.evalExpr(x.Left, env)
			if sig.kind != flowNone {
				return nil, sig
			}
			if lv.Bool {
				return &Value{Kind: ValBool, Bool: true}, signal{}
			}
			return v.evalExpr(x.Right, env)
		}
		lv, sig := v.evalExpr(x.Left, env)
		if sig.kind != flowNone {
			return nil, sig
		}
		if x.Op == lexer.Coalesce {
			if lv.Kind == ValEnum && lv.Variant == "Some" && len(lv.Elems) > 0 {
				return lv.Elems[0], signal{}
			}
			if lv.Kind == ValEnum && lv.Variant == "None" {
				return v.evalExpr(x.Right, env)
			}
			return lv, signal{}
		}
		rv, sig := v.evalExpr(x.Right, env)
		if sig.kind != flowNone {
			return nil, sig
		}
		return evalBinary(x.Op, lv, rv), signal{}

	case *ast.AssignExpr:
		rv, sig := v.evalExpr(x.Value, env)
		if sig.kind != flowNone {
			return nil, sig
		}
		return v.evalAssign(x.Op, x.Target, rv, env)

	case *ast.CallExpr:
		return v.evalCall(x, env)

	case *ast.MethodCallExpr:
		return v.evalMethodCall(x, env)

	case *ast.FieldAccessExpr:
		// Enum unit variant `Color.Red` or module constant `mod.CONST`
		if id, ok := x.Object.(*ast.IdentExpr); ok {
			if _, exists := env.get(id.Name); !exists {
				if _, isEnum := v.enums[id.Name]; isEnum {
					return &Value{Kind: ValEnum, Type: id.Name, Variant: x.Field}, signal{}
				}
				if targetMod, ok2 := v.modAliases[v.curMod][id.Name]; ok2 {
					if g, ok3 := v.globals.get(targetMod + "." + x.Field); ok3 {
						return g, signal{}
					}
				}
			}
		}
		ov, sig := v.evalExpr(x.Object, env)
		if sig.kind != flowNone {
			return nil, sig
		}
		if x.Dynamic != nil {
			// Real comptime/runtime reflection dynamic field access `val.(field)`!
			dv, sig2 := v.evalExpr(x.Dynamic, env)
			if sig2.kind != flowNone {
				return nil, sig2
			}
			fname := dv.Str
			if dv.Kind == ValFieldMeta {
				fname = dv.Str
			}
			if ov.Fields != nil {
				if fv, ok := ov.Fields[fname]; ok {
					return fv, signal{}
				}
			}
			return &Value{Kind: ValUnit}, signal{}
		}
		if x.TupleIdx >= 0 {
			if x.TupleIdx < len(ov.Elems) {
				return ov.Elems[x.TupleIdx], signal{}
			}
			panic("tuple index out of bounds")
		}
		if ov.Kind == ValFieldMeta && x.Field == "name" {
			return &Value{Kind: ValStr, Str: ov.Str}, signal{}
		}
		if ov.Fields != nil {
			if fv, ok := ov.Fields[x.Field]; ok {
				return fv, signal{}
			}
		}
		return &Value{Kind: ValUnit}, signal{}

	case *ast.IndexExpr:
		ov, sig := v.evalExpr(x.Object, env)
		if sig.kind != flowNone {
			return nil, sig
		}
		iv, sig := v.evalExpr(x.Index, env)
		if sig.kind != flowNone {
			return nil, sig
		}
		// Slicing `s[a..b]` / `v[a..b]`
		if iv.Kind == ValRange {
			lo, hi := int(iv.Range.Start), int(iv.Range.End)
			if ov.Kind == ValStr {
				if lo < 0 || hi > len(ov.Str) || lo > hi {
					panic("string slice out of bounds")
				}
				return &Value{Kind: ValStr, Str: ov.Str[lo:hi]}, signal{}
			}
			if lo < 0 || hi > len(ov.Elems) || lo > hi {
				panic("slice out of bounds")
			}
			return &Value{Kind: ValVec, Elems: ov.Elems[lo:hi]}, signal{}
		}
		switch ov.Kind {
		case ValVec, ValArray:
			idx := int(iv.Int)
			if idx < 0 || idx >= len(ov.Elems) {
				panic(fmt.Sprintf("index out of bounds: index %d, len %d", idx, len(ov.Elems)))
			}
			return ov.Elems[idx], signal{}
		case ValBytes:
			idx := int(iv.Int)
			if idx < 0 || idx >= len(ov.Bytes) {
				panic(fmt.Sprintf("bytes index out of bounds: %d", idx))
			}
			return &Value{Kind: ValInt, Int: int64(ov.Bytes[idx])}, signal{}
		case ValStr:
			idx := int(iv.Int)
			if idx < 0 || idx >= len(ov.Str) {
				panic(fmt.Sprintf("str index out of bounds: %d", idx))
			}
			return &Value{Kind: ValInt, Int: int64(ov.Str[idx])}, signal{}
		case ValMap:
			k := iv.String()
			if val, ok := ov.MapData[k]; ok {
				return val, signal{}
			}
			return &Value{Kind: ValInt, Int: 0}, signal{}
		}
		return &Value{Kind: ValUnit}, signal{}

	case *ast.StructLitExpr:
		tname := x.TypePath[len(x.TypePath)-1]
		fields := map[string]*Value{}
		if x.Spread != nil {
			sv, sig := v.evalExpr(x.Spread, env)
			if sig.kind != flowNone {
				return nil, sig
			}
			for k, fv := range sv.Fields {
				fields[k] = fv
			}
		}
		for _, fl := range x.Fields {
			fv, sig := v.evalExpr(fl.Value, env)
			if sig.kind != flowNone {
				return nil, sig
			}
			fields[fl.Name] = fv
		}
		return &Value{Kind: ValStruct, Type: tname, Fields: fields}, signal{}

	case *ast.ArrayLitExpr:
		if x.Repeat != nil && len(x.Elems) == 1 {
			el, sig := v.evalExpr(x.Elems[0], env)
			if sig.kind != flowNone {
				return nil, sig
			}
			cnt, sig := v.evalExpr(x.Repeat, env)
			if sig.kind != flowNone {
				return nil, sig
			}
			elems := make([]*Value, cnt.Int)
			for i := range elems {
				cp := *el
				elems[i] = &cp
			}
			return &Value{Kind: ValArray, Elems: elems}, signal{}
		}
		elems := make([]*Value, 0, len(x.Elems))
		for _, el := range x.Elems {
			ev, sig := v.evalExpr(el, env)
			if sig.kind != flowNone {
				return nil, sig
			}
			elems = append(elems, ev)
		}
		return &Value{Kind: ValArray, Elems: elems}, signal{}

	case *ast.TupleLitExpr:
		if len(x.Elems) == 0 {
			return &Value{Kind: ValUnit}, signal{}
		}
		elems := make([]*Value, 0, len(x.Elems))
		for _, el := range x.Elems {
			ev, sig := v.evalExpr(el, env)
			if sig.kind != flowNone {
				return nil, sig
			}
			elems = append(elems, ev)
		}
		return &Value{Kind: ValTuple, Elems: elems}, signal{}

	case *ast.MapLitExpr:
		m := &Value{Kind: ValMap, MapData: map[string]*Value{}}
		for _, ent := range x.Entries {
			kv, sig := v.evalExpr(ent.Key, env)
			if sig.kind != flowNone {
				return nil, sig
			}
			vv, sig := v.evalExpr(ent.Val, env)
			if sig.kind != flowNone {
				return nil, sig
			}
			ks := kv.String()
			if _, ok := m.MapData[ks]; !ok {
				m.MapKeys = append(m.MapKeys, ks)
			}
			m.MapData[ks] = vv
		}
		return m, signal{}

	case *ast.BlockExpr:
		return v.evalBlock(x, env)

	case *ast.IfExpr:
		if isE, ok := x.Cond.(*ast.IsExpr); ok {
			sv, sig := v.evalExpr(isE.Expr, env)
			if sig.kind != flowNone {
				return nil, sig
			}
			sub := newEnv(env)
			if matchPatternVal(isE.Pat, sv, sub) {
				return v.evalBlock(x.Then, sub)
			}
			if x.Else != nil {
				return v.evalExpr(x.Else, env)
			}
			return &Value{Kind: ValUnit}, signal{}
		}
		cv, sig := v.evalExpr(x.Cond, env)
		if sig.kind != flowNone {
			return nil, sig
		}
		if cv.Bool {
			return v.evalBlock(x.Then, env)
		}
		if x.Else != nil {
			return v.evalExpr(x.Else, env)
		}
		return &Value{Kind: ValUnit}, signal{}

	case *ast.WhileExpr:
		for {
			cv, sig := v.evalExpr(x.Cond, env)
			if sig.kind != flowNone {
				return nil, sig
			}
			if !cv.Bool {
				break
			}
			_, bsig := v.evalBlock(x.Body, env)
			if bsig.kind == flowBreak {
				break
			}
			if bsig.kind == flowContinue {
				continue
			}
			if bsig.kind != flowNone {
				return nil, bsig
			}
		}
		return &Value{Kind: ValUnit}, signal{}

	case *ast.LoopExpr:
		for {
			_, bsig := v.evalBlock(x.Body, env)
			if bsig.kind == flowBreak {
				if bsig.val != nil {
					return bsig.val, signal{}
				}
				break
			}
			if bsig.kind == flowContinue {
				continue
			}
			if bsig.kind != flowNone {
				return nil, bsig
			}
		}
		return &Value{Kind: ValUnit}, signal{}

	case *ast.ForExpr:
		iv, sig := v.evalExpr(x.Iter, env)
		if sig.kind != flowNone {
			return nil, sig
		}
		if iv.Kind == ValRange {
			end := iv.Range.End
			if iv.Range.Inclusive {
				end++
			}
			idx := int64(0)
			for i := iv.Range.Start; i < end; i++ {
				sub := newEnv(env)
				if x.IndexVar != "" {
					sub.define(x.IndexVar, &Value{Kind: ValInt, Int: idx})
				}
				sub.define(x.Var, &Value{Kind: ValInt, Int: i})
				_, bsig := v.evalBlock(x.Body, sub)
				if bsig.kind == flowBreak {
					break
				}
				if bsig.kind == flowContinue {
					idx++
					continue
				}
				if bsig.kind != flowNone {
					return nil, bsig
				}
				idx++
			}
			return &Value{Kind: ValUnit}, signal{}
		}
		var items []*Value
		switch iv.Kind {
		case ValVec, ValArray:
			items = iv.Elems
		case ValIter:
			items = iv.Iter.Items
		case ValBytes:
			for _, b := range iv.Bytes {
				items = append(items, &Value{Kind: ValInt, Int: int64(b)})
			}
		case ValStr:
			for _, r := range iv.Str {
				items = append(items, &Value{Kind: ValChar, Int: int64(r)})
			}
		case ValMap:
			for _, k := range iv.MapKeys {
				items = append(items, &Value{
					Kind:  ValTuple,
					Elems: []*Value{{Kind: ValStr, Str: k}, iv.MapData[k]},
				})
			}
		}
		for idx, it := range items {
			sub := newEnv(env)
			if x.IndexVar != "" {
				sub.define(x.IndexVar, &Value{Kind: ValInt, Int: int64(idx)})
			}
			sub.define(x.Var, it)
			_, bsig := v.evalBlock(x.Body, sub)
			if bsig.kind == flowBreak {
				break
			}
			if bsig.kind == flowContinue {
				continue
			}
			if bsig.kind != flowNone {
				return nil, bsig
			}
		}
		return &Value{Kind: ValUnit}, signal{}

	case *ast.MatchExpr:
		sv, sig := v.evalExpr(x.Scrutinee, env)
		if sig.kind != flowNone {
			return nil, sig
		}
		for _, arm := range x.Arms {
			sub := newEnv(env)
			if matchPatternVal(arm.Pat, sv, sub) {
				if arm.Guard != nil {
					gv, gsig := v.evalExpr(arm.Guard, sub)
					if gsig.kind != flowNone {
						return nil, gsig
					}
					if !gv.Bool {
						continue
					}
				}
				return v.evalExpr(arm.Body, sub)
			}
		}
		return &Value{Kind: ValUnit}, signal{}

	case *ast.ReturnExpr:
		rv := &Value{Kind: ValUnit}
		if x.Value != nil {
			var sig signal
			rv, sig = v.evalExpr(x.Value, env)
			if sig.kind != flowNone {
				return nil, sig
			}
		}
		return nil, signal{kind: flowReturn, val: rv}

	case *ast.BreakExpr:
		var bv *Value
		if x.Value != nil {
			var sig signal
			bv, sig = v.evalExpr(x.Value, env)
			if sig.kind != flowNone {
				return nil, sig
			}
		}
		return nil, signal{kind: flowBreak, val: bv}

	case *ast.ContinueExpr:
		return nil, signal{kind: flowContinue}

	case *ast.BecomeExpr:
		if call, ok := x.Call.(*ast.CallExpr); ok {
			cname := ""
			if id, ok2 := call.Callee.(*ast.IdentExpr); ok2 {
				cname = id.Name
			}
			args := make([]*Value, 0, len(call.Args))
			for _, a := range call.Args {
				av, sig := v.evalExpr(a.Val, env)
				if sig.kind != flowNone {
					return nil, sig
				}
				args = append(args, av)
			}
			return nil, signal{kind: flowBecome, tailFn: cname, tailArgs: args}
		}
		rv, sig := v.evalExpr(x.Call, env)
		if sig.kind != flowNone {
			return nil, sig
		}
		return nil, signal{kind: flowReturn, val: rv}

	case *ast.ThrowExpr:
		ev, sig := v.evalExpr(x.Value, env)
		if sig.kind != flowNone {
			return nil, sig
		}
		return nil, signal{kind: flowThrow, val: ev}

	case *ast.TryExpr:
		val, sig := v.evalExpr(x.Expr, env)
		if x.Question {
			if sig.kind == flowThrow {
				return nil, sig
			}
			if val != nil && val.Kind == ValEnum {
				if val.Variant == "Ok" && len(val.Elems) > 0 {
					return val.Elems[0], signal{}
				}
				if val.Variant == "Err" && len(val.Elems) > 0 {
					return nil, signal{kind: flowThrow, val: val.Elems[0]}
				}
				if val.Variant == "Some" && len(val.Elems) > 0 {
					return val.Elems[0], signal{}
				}
				if val.Variant == "None" {
					return nil, signal{kind: flowThrow, val: &Value{Kind: ValStr, Str: "None"}}
				}
			}
			return val, sig
		}
		// `try expr`: reifies throw into Result.Ok / Result.Err
		if sig.kind == flowThrow {
			return &Value{Kind: ValEnum, Type: "Result", Variant: "Err", Elems: []*Value{sig.val}}, signal{}
		}
		return &Value{Kind: ValEnum, Type: "Result", Variant: "Ok", Elems: []*Value{val}}, sig

	case *ast.CatchExpr:
		val, sig := v.evalExpr(x.Expr, env)
		if sig.kind != flowThrow {
			return val, sig
		}
		if x.Body != nil {
			sub := newEnv(env)
			if x.Binder != "" && x.Binder != "_" {
				sub.define(x.Binder, sig.val)
			}
			return v.evalExpr(x.Body, sub)
		}
		for _, arm := range x.Arms {
			sub := newEnv(env)
			if matchPatternVal(arm.Pat, sig.val, sub) {
				return v.evalExpr(arm.Body, sub)
			}
		}
		return nil, sig

	case *ast.WithExpr:
		sub := newEnv(env)
		for _, h := range x.Handlers {
			hv, sig := v.evalExpr(h, sub)
			if sig.kind != flowNone {
				return nil, sig
			}
			if hv != nil && hv.Kind == ValHandlerVal && hv.Handler != nil {
				switch hv.Handler.Kind {
				case "deterministic":
					sub.simClock = &simRuntime{nowNs: 0, rng: newXoshiro(uint64(hv.Handler.Seed))}
				case "clock_fixed":
					ns := hv.Handler.FixedNs
					sub.fixedClock = &ns
				case "fs_memory":
					sub.memFS = hv.Handler.MemFS
				case "user":
					// Install user-defined `handler` via REAL delimited continuation handler!
					return v.evalWithHandlerDecl(hv.Handler.Decl, hv.Handler.Env, x.Body, sub)
				}
			}
		}
		return v.evalBlock(x.Body, sub)

	case *ast.HandleExpr:
		return v.evalHandleExpr(x, env)

	case *ast.ResumeExpr:
		if env.resume == nil {
			panic("resume called outside active effect handler")
		}
		if env.resume.resumed {
			panic("one_shot_continuation_violated: `resume` cannot be invoked more than once")
		}
		val := &Value{Kind: ValUnit}
		if x.Value != nil {
			var sig signal
			val, sig = v.evalExpr(x.Value, env)
			if sig.kind != flowNone {
				return nil, sig
			}
		}
		env.resume.resumed = true
		env.resume.ch <- resumeMsg{val: val}
		return &Value{Kind: ValUnit}, signal{}

	case *ast.ClosureExpr:
		return &Value{
			Kind: ValClosure,
			Closure: &ClosureVal{
				Params: x.Params,
				Body:   x.Body,
				Env:    env,
			},
		}, signal{}

	case *ast.CastExpr:
		val, sig := v.evalExpr(x.Expr, env)
		if sig.kind != flowNone {
			return nil, sig
		}
		if nt, ok := x.Type.(*ast.NamedType); ok && len(nt.Path) > 0 {
			switch nt.Path[len(nt.Path)-1] {
			case "f64", "f32":
				if val.Kind == ValInt {
					return &Value{Kind: ValFloat, Float: float64(val.Int)}, signal{}
				}
			case "i64", "i32", "i16", "i8", "u64", "u32", "u16", "u8", "usize", "isize":
				if val.Kind == ValFloat {
					return &Value{Kind: ValInt, Int: int64(val.Float)}, signal{}
				}
				if val.Kind == ValBool {
					if val.Bool {
						return &Value{Kind: ValInt, Int: 1}, signal{}
					}
					return &Value{Kind: ValInt, Int: 0}, signal{}
				}
				if val.Kind == ValChar || val.Kind == ValDuration {
					return &Value{Kind: ValInt, Int: val.Int}, signal{}
				}
			}
		}
		return val, signal{}

	case *ast.IsExpr:
		sv, sig := v.evalExpr(x.Expr, env)
		if sig.kind != flowNone {
			return nil, sig
		}
		return &Value{Kind: ValBool, Bool: matchPatternVal(x.Pat, sv, newEnv(env))}, signal{}

	case *ast.ComptimeExpr:
		return v.evalExpr(x.Expr, env)

	case *ast.ViewExpr:
		if x.IsUI {
			return v.evalUiView(x.Children, env)
		}
		return v.evalHtmlView(x.Children, env)
	}
	return &Value{Kind: ValUnit}, signal{}
}

// ---------------------------------------------------------------------------
// REAL One-Shot Delimited Continuations (`handle` / `ctl` / `resume`)
// ---------------------------------------------------------------------------

type doneResult struct {
	val *Value
	sig signal
}

func (v *VM) evalHandleExpr(x *ast.HandleExpr, env *Env) (*Value, signal) {
	handled := map[string]bool{}
	armMap := map[string]ast.HandlerArm{}
	for _, arm := range x.Arms {
		if arm.EffectName != "" {
			handled[arm.EffectName] = true
			armMap[arm.EffectName+"."+arm.OpName] = arm
		}
		armMap[arm.OpName] = arm
	}

	reqCh := make(chan effectRequest)
	doneCh := make(chan doneResult, 1)

	childEnv := newEnv(env)
	childEnv.effFrames = append(append([]*effectFrame(nil), env.effFrames...), &effectFrame{
		handled: handled,
		reqCh:   reqCh,
	})

	go func() {
		defer func() {
			if r := recover(); r != nil {
				doneCh <- doneResult{sig: signal{kind: flowThrow, val: &Value{Kind: ValStr, Str: fmt.Sprintf("%v", r)}}}
			}
		}()
		val, sig := v.evalExpr(x.Body, childEnv)
		doneCh <- doneResult{val: val, sig: sig}
	}()

	for {
		select {
		case res := <-doneCh:
			if res.sig.kind != flowNone {
				return nil, res.sig
			}
			if x.ReturnFn != nil {
				renv := newEnv(env)
				if len(x.ReturnFn.Params) > 0 {
					renv.define(x.ReturnFn.Params[0], res.val)
				}
				return v.evalExpr(x.ReturnFn.Body, renv)
			}
			return res.val, signal{}

		case req := <-reqCh:
			arm, ok := armMap[req.effect+"."+req.op]
			if !ok {
				arm, ok = armMap[req.op]
			}
			if !ok {
				req.resumeCh <- resumeMsg{cancel: true}
				continue
			}
			aenv := newEnv(env)
			aenv.resume = &resumeSlot{ch: req.resumeCh}
			for i, pname := range arm.Params {
				if i < len(req.args) {
					aenv.define(pname, req.args[i])
				}
			}
			armVal, armSig := v.evalExpr(arm.Body, aenv)
			if !aenv.resume.resumed {
				// Handler aborted / did NOT resume: cancel the suspended continuation cleanly!
				req.resumeCh <- resumeMsg{cancel: true}
				<-doneCh // wait for LIFO defers to finish!
				if armSig.kind != flowNone {
					return nil, armSig
				}
				return armVal, signal{}
			}
		}
	}
}

func (v *VM) evalWithHandlerDecl(hd *ast.HandlerDecl, hEnv *Env, body *ast.BlockExpr, env *Env) (*Value, signal) {
	effName := strings.Join(hd.Effect.Path, ".")
	arms := make([]ast.HandlerArm, len(hd.Arms))
	for i, a := range hd.Arms {
		arms[i] = a
		if arms[i].EffectName == "" {
			arms[i].EffectName = effName
		}
	}
	mergedEnv := newEnv(env)
	for k, val := range hEnv.vars {
		mergedEnv.define(k, val)
	}
	return v.evalHandleExpr(&ast.HandleExpr{Body: body, Arms: arms, ReturnFn: hd.ReturnFn}, mergedEnv)
}

func (v *VM) performEffect(effName, opName string, args []*Value, env *Env) (*Value, signal) {
	for i := len(env.effFrames) - 1; i >= 0; i-- {
		fr := env.effFrames[i]
		if fr.handled[effName] {
			rch := make(chan resumeMsg, 1)
			fr.reqCh <- effectRequest{
				effect:   effName,
				op:       opName,
				args:     args,
				resumeCh: rch,
			}
			msg := <-rch
			if msg.cancel {
				return nil, signal{kind: flowCancel}
			}
			return msg.val, signal{}
		}
	}
	return &Value{Kind: ValUnit}, signal{}
}

// ---------------------------------------------------------------------------
// Pattern Matching, Assignments & Binary Operations
// ---------------------------------------------------------------------------

func bindPatternVal(p ast.Pattern, val *Value, env *Env) {
	switch x := p.(type) {
	case *ast.WildcardPat:
		return
	case *ast.IdentPat:
		env.define(x.Name, val)
	case *ast.TuplePat:
		for i, ep := range x.Elems {
			if val != nil && i < len(val.Elems) {
				bindPatternVal(ep, val.Elems[i], env)
			}
		}
	case *ast.VariantPat:
		if val != nil {
			for i, fp := range x.Fields {
				if i < len(val.Elems) {
					bindPatternVal(fp, val.Elems[i], env)
				}
			}
			for fn, fp := range x.Named {
				if val.Fields != nil {
					bindPatternVal(fp, val.Fields[fn], env)
				}
			}
		}
	}
}

func matchPatternVal(p ast.Pattern, val *Value, env *Env) bool {
	switch x := p.(type) {
	case *ast.WildcardPat:
		return true
	case *ast.IdentPat:
		env.define(x.Name, val)
		return true
	case *ast.OrPat:
		for _, a := range x.Alts {
			if matchPatternVal(a, val, env) {
				return true
			}
		}
		return false
	case *ast.LitPat:
		switch lit := x.Value.(type) {
		case *ast.IntLitExpr:
			return val.Kind == ValInt && val.Int == lit.Value
		case *ast.UnaryExpr:
			if il, ok := lit.Expr.(*ast.IntLitExpr); ok && lit.Op == lexer.Minus {
				return val.Kind == ValInt && val.Int == -il.Value
			}
		case *ast.BoolLitExpr:
			return val.Kind == ValBool && val.Bool == lit.Value
		case *ast.StrLitExpr:
			return val.Kind == ValStr && val.Str == lit.Value
		case *ast.CharLitExpr:
			return val.Kind == ValChar && val.Int == int64(lit.Value)
		}
		return false
	case *ast.RangePat:
		if val.Kind != ValInt {
			return false
		}
		lo := intLitVal(x.Start)
		hi := intLitVal(x.End)
		if x.Inclusive {
			return val.Int >= lo && val.Int <= hi
		}
		return val.Int >= lo && val.Int < hi
	case *ast.TuplePat:
		if val.Kind != ValTuple || len(val.Elems) != len(x.Elems) {
			return false
		}
		for i, ep := range x.Elems {
			if !matchPatternVal(ep, val.Elems[i], env) {
				return false
			}
		}
		return true
	case *ast.VariantPat:
		if val.Kind == ValEnum && val.Variant == x.Variant {
			if len(x.Fields) > 0 {
				if len(val.Elems) < len(x.Fields) {
					return false
				}
				for i, fp := range x.Fields {
					if !matchPatternVal(fp, val.Elems[i], env) {
						return false
					}
				}
			}
			for fn, fp := range x.Named {
				if val.Fields == nil || !matchPatternVal(fp, val.Fields[fn], env) {
					return false
				}
			}
			return true
		}
		if val.Kind == ValStruct && val.Type == x.Variant {
			for fn, fp := range x.Named {
				if val.Fields == nil || !matchPatternVal(fp, val.Fields[fn], env) {
					return false
				}
			}
			return true
		}
		return false
	}
	return false
}

func intLitVal(e ast.Expr) int64 {
	if il, ok := e.(*ast.IntLitExpr); ok {
		return il.Value
	}
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == lexer.Minus {
		if il, ok2 := u.Expr.(*ast.IntLitExpr); ok2 {
			return -il.Value
		}
	}
	return 0
}

func (v *VM) evalAssign(op lexer.Kind, target ast.Expr, rv *Value, env *Env) (*Value, signal) {
	applyOp := func(cur *Value) *Value {
		if op == lexer.Eq {
			return rv
		}
		var binOp lexer.Kind
		switch op {
		case lexer.PlusEq:
			binOp = lexer.Plus
		case lexer.MinusEq:
			binOp = lexer.Minus
		case lexer.StarEq:
			binOp = lexer.Star
		case lexer.SlashEq:
			binOp = lexer.Slash
		case lexer.PercentEq:
			binOp = lexer.Percent
		case lexer.AmpEq:
			binOp = lexer.Amp
		case lexer.PipeEq:
			binOp = lexer.Pipe
		case lexer.CaretEq:
			binOp = lexer.Caret
		case lexer.ShlEq:
			binOp = lexer.Shl
		case lexer.ShrEq:
			binOp = lexer.Shr
		default:
			return rv
		}
		return evalBinary(binOp, cur, rv)
	}

	switch t := target.(type) {
	case *ast.IdentExpr:
		cur, _ := env.get(t.Name)
		nv := applyOp(cur)
		env.set(t.Name, nv)
		return &Value{Kind: ValUnit}, signal{}
	case *ast.FieldAccessExpr:
		ov, sig := v.evalExpr(t.Object, env)
		if sig.kind != flowNone {
			return nil, sig
		}
		if ov.Fields == nil {
			ov.Fields = map[string]*Value{}
		}
		ov.Fields[t.Field] = applyOp(ov.Fields[t.Field])
		return &Value{Kind: ValUnit}, signal{}
	case *ast.IndexExpr:
		ov, sig := v.evalExpr(t.Object, env)
		if sig.kind != flowNone {
			return nil, sig
		}
		iv, sig := v.evalExpr(t.Index, env)
		if sig.kind != flowNone {
			return nil, sig
		}
		switch ov.Kind {
		case ValVec, ValArray:
			idx := int(iv.Int)
			ov.Elems[idx] = applyOp(ov.Elems[idx])
		case ValBytes:
			idx := int(iv.Int)
			nv := applyOp(&Value{Kind: ValInt, Int: int64(ov.Bytes[idx])})
			ov.Bytes[idx] = byte(nv.Int)
		case ValMap:
			k := iv.String()
			if _, ok := ov.MapData[k]; !ok {
				ov.MapKeys = append(ov.MapKeys, k)
			}
			ov.MapData[k] = applyOp(ov.MapData[k])
		}
		return &Value{Kind: ValUnit}, signal{}
	}
	return &Value{Kind: ValUnit}, signal{}
}

func evalBinary(op lexer.Kind, l, r *Value) *Value {
	if op == lexer.DotDot || op == lexer.DotDotEq {
		return &Value{
			Kind:  ValRange,
			Range: &RangeVal{Start: l.Int, End: r.Int, Inclusive: op == lexer.DotDotEq},
		}
	}
	if op == lexer.EqEq {
		return &Value{Kind: ValBool, Bool: l.Equal(r)}
	}
	if op == lexer.BangEq {
		return &Value{Kind: ValBool, Bool: !l.Equal(r)}
	}
	if l.Kind == ValStr && r.Kind == ValStr {
		switch op {
		case lexer.Plus:
			return &Value{Kind: ValStr, Str: l.Str + r.Str}
		case lexer.Lt:
			return &Value{Kind: ValBool, Bool: l.Str < r.Str}
		case lexer.LtEq:
			return &Value{Kind: ValBool, Bool: l.Str <= r.Str}
		case lexer.Gt:
			return &Value{Kind: ValBool, Bool: l.Str > r.Str}
		case lexer.GtEq:
			return &Value{Kind: ValBool, Bool: l.Str >= r.Str}
		}
	}
	if l.Kind == ValFloat || r.Kind == ValFloat {
		lf, rf := l.Float, r.Float
		if l.Kind == ValInt {
			lf = float64(l.Int)
		}
		if r.Kind == ValInt {
			rf = float64(r.Int)
		}
		switch op {
		case lexer.Plus:
			return &Value{Kind: ValFloat, Float: lf + rf}
		case lexer.Minus:
			return &Value{Kind: ValFloat, Float: lf - rf}
		case lexer.Star:
			return &Value{Kind: ValFloat, Float: lf * rf}
		case lexer.Slash:
			return &Value{Kind: ValFloat, Float: lf / rf}
		case lexer.Lt:
			return &Value{Kind: ValBool, Bool: lf < rf}
		case lexer.LtEq:
			return &Value{Kind: ValBool, Bool: lf <= rf}
		case lexer.Gt:
			return &Value{Kind: ValBool, Bool: lf > rf}
		case lexer.GtEq:
			return &Value{Kind: ValBool, Bool: lf >= rf}
		}
	}
	// Integer / Duration arithmetic
	a, b := l.Int, r.Int
	rk := ValInt
	if l.Kind == ValDuration || r.Kind == ValDuration {
		rk = ValDuration
	}
	switch op {
	case lexer.Plus:
		return &Value{Kind: rk, Int: a + b}
	case lexer.Minus:
		return &Value{Kind: rk, Int: a - b}
	case lexer.Star:
		return &Value{Kind: rk, Int: a * b}
	case lexer.Slash:
		if b == 0 {
			panic("division by zero")
		}
		return &Value{Kind: rk, Int: a / b}
	case lexer.Percent:
		if b == 0 {
			panic("modulo by zero")
		}
		return &Value{Kind: rk, Int: a % b}
	case lexer.Amp:
		return &Value{Kind: ValInt, Int: a & b}
	case lexer.Pipe:
		return &Value{Kind: ValInt, Int: a | b}
	case lexer.Caret:
		return &Value{Kind: ValInt, Int: a ^ b}
	case lexer.Shl:
		return &Value{Kind: ValInt, Int: a << uint(b)}
	case lexer.Shr:
		return &Value{Kind: ValInt, Int: a >> uint(b)}
	case lexer.Lt:
		return &Value{Kind: ValBool, Bool: a < b}
	case lexer.LtEq:
		return &Value{Kind: ValBool, Bool: a <= b}
	case lexer.Gt:
		return &Value{Kind: ValBool, Bool: a > b}
	case lexer.GtEq:
		return &Value{Kind: ValBool, Bool: a >= b}
	}
	return &Value{Kind: ValUnit}
}

// ---------------------------------------------------------------------------
// Xoshiro256++ Deterministic PRNG + BinaryHeap Helper + Keep Unused Imports Clean
// ---------------------------------------------------------------------------

type xoshiro256 struct {
	s [4]uint64
}

func splitmix64(x *uint64) uint64 {
	*x += 0x9e3779b97f4a7c15
	z := *x
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func newXoshiro(seed uint64) *xoshiro256 {
	st := seed
	return &xoshiro256{s: [4]uint64{splitmix64(&st), splitmix64(&st), splitmix64(&st), splitmix64(&st)}}
}

func (r *xoshiro256) next() uint64 {
	res := bits.RotateLeft64(r.s[0]+r.s[3], 23) + r.s[0]
	t := r.s[1] << 17
	r.s[2] ^= r.s[0]
	r.s[3] ^= r.s[1]
	r.s[1] ^= r.s[2]
	r.s[0] ^= r.s[3]
	r.s[2] ^= t
	r.s[3] = bits.RotateLeft64(r.s[3], 45)
	return res
}

type maxIntHeap []*Value

func (h maxIntHeap) Len() int           { return len(h) }
func (h maxIntHeap) Less(i, j int) bool { return h[i].Int > h[j].Int }
func (h maxIntHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *maxIntHeap) Push(x any)        { *h = append(*h, x.(*Value)) }
func (h *maxIntHeap) Pop() any {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[:n-1]
	return x
}

// Keep standard crypto/encoding/json/html/fs/time packages linked for builtins.go
var (
	_ = bytes.Compare
	_ = heap.Push
	_ = hmac.New
	_ = sha256.Sum256
	_ = base64.StdEncoding
	_ = hex.EncodeToString
	_ = json.Valid
	_ = crc32.MakeTable
	_ = html.EscapeString
	_ = math.Sqrt
	_ = filepath.Join
	_ = atomic.AddInt64
	_ = time.Now
)
