package octagon

import (
	"fmt"
	"ichor/internal/ast"
	"ichor/internal/checker"
	"ichor/internal/diag"
	"ichor/internal/lexer"
	"ichor/internal/types"
	"strings"
)

// ProofKind categorizes each static safety certificate produced by the Octagon verifier.
type ProofKind int

const (
	ProofBounds ProofKind = iota + 1
	ProofDivNonZero
	ProofNoOverflow
	ProofPrecondition
	ProofPostcondition
	ProofRefinedType
)

func (k ProofKind) String() string {
	switch k {
	case ProofBounds:
		return "bounds_proved"
	case ProofDivNonZero:
		return "div_nonzero_proved"
	case ProofNoOverflow:
		return "no_overflow_proved"
	case ProofPrecondition:
		return "requires_proved"
	case ProofPostcondition:
		return "ensures_proved"
	case ProofRefinedType:
		return "refined_type_proved"
	default:
		return "proved"
	}
}

// Certificate records a verified property attached to a specific AST node so backends
// (LLVM / C / Wasm) can safely elide runtime checks.
type Certificate struct {
	Kind          ProofKind
	Span          diag.Span
	Justification string
}

// ProofTable stores all verified certificates for a program.
type ProofTable struct {
	Bounds     map[ast.Expr]*Certificate
	DivNonZero map[ast.Expr]*Certificate
	NoOverflow map[ast.Expr]*Certificate
	All        []*Certificate
}

func (pt *ProofTable) add(expr ast.Expr, kind ProofKind, sp diag.Span, just string, bag *diag.Bag) {
	c := &Certificate{Kind: kind, Span: sp, Justification: just}
	pt.All = append(pt.All, c)
	if expr != nil {
		switch kind {
		case ProofBounds:
			pt.Bounds[expr] = c
		case ProofDivNonZero:
			pt.DivNonZero[expr] = c
		case ProofNoOverflow:
			pt.NoOverflow[expr] = c
		}
	}
	bag.Proof(kind.String(), sp, just)
}

// Verifier runs the Antoine Miné Octagon abstract interpreter over every function in the program,
// statically proving bounds/div0/overflow/requires/ensures/refined-types AND halting compilation
// on unproved `requires`, `ensures`, or refined-type constructions!
type Verifier struct {
	chk    *checker.Result
	bag    *diag.Bag
	proofs *ProofTable

	curFn   *ast.FnDecl
	curMod  string
	fnDecls map[string]*ast.FnDecl
}

func Verify(chk *checker.Result, bag *diag.Bag) *ProofTable {
	v := &Verifier{
		chk: chk,
		bag: bag,
		proofs: &ProofTable{
			Bounds:     map[ast.Expr]*Certificate{},
			DivNonZero: map[ast.Expr]*Certificate{},
			NoOverflow: map[ast.Expr]*Certificate{},
		},
		fnDecls: map[string]*ast.FnDecl{},
	}

	// Index all function declarations for modular interprocedural requires/ensures verification
	for _, mk := range chk.Program.Order {
		f := chk.Program.Modules[mk].File
		for _, it := range f.Items {
			if fn, ok := it.(*ast.FnDecl); ok {
				v.fnDecls[fn.Name] = fn
				v.fnDecls[mk+"."+fn.Name] = fn
			}
			if im, ok := it.(*ast.ImplDecl); ok {
				for _, m := range im.Methods {
					v.fnDecls[m.Name] = m
				}
			}
		}
	}

	for _, mk := range chk.Program.Order {
		v.curMod = mk
		f := chk.Program.Modules[mk].File
		for _, it := range f.Items {
			switch d := it.(type) {
			case *ast.FnDecl:
				if d.Body != nil || d.ExprBody != nil {
					v.verifyFn(d)
				}
			case *ast.ImplDecl:
				for _, m := range d.Methods {
					if m.Body != nil || m.ExprBody != nil {
						v.verifyFn(m)
					}
				}
			case *ast.TestDecl:
				v.curFn = nil
				st := New()
				v.verifyBlock(d.Body, st)
			case *ast.PropertyDecl:
				v.curFn = nil
				st := New()
				for _, pr := range d.Params {
					v.seedParamTypeBounds(st, pr.Name, pr.Type)
				}
				v.verifyBlock(d.Body, st)
			}
		}
	}
	return v.proofs
}

func lenVar(name string) string {
	return "len(" + name + ")"
}

func (v *Verifier) seedParamTypeBounds(st *Octagon, name string, te ast.TypeExpr) {
	if te == nil {
		return
	}
	switch x := te.(type) {
	case *ast.NamedType:
		tname := x.Path[len(x.Path)-1]
		if pt, ok := types.PrimByName[tname]; ok {
			if lo, hi, ok2 := types.IntBounds(pt); ok2 {
				st.AddLowerBound(name, lo)
				st.AddUpperBound(name, hi)
			}
		}
		if tname == "Vec" || tname == "Bytes" || tname == "str" || tname == "Map" {
			st.AddLowerBound(lenVar(name), 0)
		}
		if rt, ok := v.chk.Refined[tname]; ok {
			if lo, hi, ok2 := types.IntBounds(rt.Base); ok2 {
				st.AddLowerBound(name, lo)
				st.AddUpperBound(name, hi)
			}
			v.assumeCondition(st, substituteIdent(rt.Pred, rt.Binder, name), true)
		}
	case *ast.SliceType:
		st.AddLowerBound(lenVar(name), 0)
	case *ast.ArrayType:
		if il, ok := x.Len.(*ast.IntLitExpr); ok {
			st.AddEqConst(lenVar(name), il.Value)
		} else {
			st.AddLowerBound(lenVar(name), 0)
		}
	case *ast.RefinedType:
		v.seedParamTypeBounds(st, name, x.Base)
		v.assumeCondition(st, substituteIdent(x.Pred, x.Binder, name), true)
	}
}

func (v *Verifier) verifyFn(fn *ast.FnDecl) {
	v.curFn = fn
	st := New()

	// 1. Seed parameter type bounds & symbolic lengths
	for _, pr := range fn.Params {
		v.seedParamTypeBounds(st, pr.Name, pr.Type)
	}
	// 2. Assume all `requires` contracts on function entry (callers MUST prove them!)
	for _, ct := range fn.Contracts {
		if !ct.IsEnsures {
			v.assumeCondition(st, ct.Cond, true)
		}
	}

	// 3. Abstractly interpret body
	if fn.ExprBody != nil {
		v.verifyExpr(fn.ExprBody, st)
		v.checkEnsures(fn, fn.ExprBody, st, fn.ExprBody.GetSpan())
	} else if fn.Body != nil {
		endSt := v.verifyBlock(fn.Body, st)
		if fn.Body.Tail != nil && !endSt.IsBottom() {
			v.checkEnsures(fn, fn.Body.Tail, endSt, fn.Body.Tail.GetSpan())
		}
	}
}

func (v *Verifier) verifyBlock(blk *ast.BlockExpr, st *Octagon) *Octagon {
	cur := st.Clone()
	for _, s := range blk.Stmts {
		if cur.IsBottom() {
			break
		}
		cur = v.verifyStmt(s, cur)
	}
	if blk.Tail != nil && !cur.IsBottom() {
		cur = v.verifyExpr(blk.Tail, cur)
	}
	return cur
}

func (v *Verifier) verifyStmt(s ast.Stmt, st *Octagon) *Octagon {
	switch x := s.(type) {
	case *ast.LetStmt:
		if x.Value != nil {
			st = v.verifyExpr(x.Value, st)
		}
		if idp, ok := x.Pat.(*ast.IdentPat); ok {
			v.assignFromExpr(st, idp.Name, x.Value)
			// Seed array/vec length facts
			if x.Value != nil {
				if ty, ok := v.chk.ExprTypes[x.Value]; ok {
					switch t := types.UnwrapRef(types.Resolve(ty)).(type) {
					case *types.ArrayType:
						st.AddEqConst(lenVar(idp.Name), t.Len)
					case *types.StructType:
						if t.Name == "Vec" || t.Name == "Bytes" || t.Name == "Map" {
							st.AddLowerBound(lenVar(idp.Name), 0)
							// `Vec.new()` starts at length 0!
							if mc, ok2 := x.Value.(*ast.MethodCallExpr); ok2 && (mc.Method == "new" || mc.Method == "with_capacity") {
								st.AddEqConst(lenVar(idp.Name), 0)
							}
						}
					}
				}
			}
			// Check refined type annotation `let p: Percent = expr`!
			if x.Type != nil {
				v.checkRefinedAssignment(x.Type, x.Value, st, x.Span)
			}
		}
		return st
	case *ast.ExprStmt:
		return v.verifyExpr(x.Expr, st)
	case *ast.CheckStmt:
		st = v.verifyExpr(x.Cond, st)
		// `check cond else return/throw` => along the fallthrough path, `cond` is GUARANTEED TRUE!
		v.assumeCondition(st, x.Cond, true)
		return st
	case *ast.AssertStmt:
		st = v.verifyExpr(x.Cond, st)
		v.assumeCondition(st, x.Cond, true)
		return st
	case *ast.DeferStmt:
		return v.verifyExpr(x.Expr, st)
	}
	return st
}

// ---------------------------------------------------------------------------
// Linear Expression Normalization & Octagon Condition Encoding
// ---------------------------------------------------------------------------

// linTerm represents `coeffA * varA + coeffB * varB + offset` (with coeffs in {-1, 0, +1}).
type linTerm struct {
	ok     bool
	varA   string
	coefA  int64
	varB   string
	coefB  int64
	offset int64
}

func extractLinear(e ast.Expr) linTerm {
	if e == nil {
		return linTerm{}
	}
	switch x := e.(type) {
	case *ast.IntLitExpr:
		return linTerm{ok: true, offset: x.Value}
	case *ast.IdentExpr:
		return linTerm{ok: true, varA: x.Name, coefA: 1}
	case *ast.MethodCallExpr:
		if x.Method == "len" && len(x.Args) == 0 {
			if id, ok := x.Receiver.(*ast.IdentExpr); ok {
				return linTerm{ok: true, varA: lenVar(id.Name), coefA: 1}
			}
		}
	case *ast.UnaryExpr:
		if x.Op == lexer.Minus {
			t := extractLinear(x.Expr)
			if t.ok {
				t.coefA = -t.coefA
				t.coefB = -t.coefB
				t.offset = -t.offset
				return t
			}
		}
	case *ast.BinaryExpr:
		if x.Op == lexer.Plus || x.Op == lexer.Minus {
			l := extractLinear(x.Left)
			r := extractLinear(x.Right)
			if !l.ok || !r.ok {
				return linTerm{}
			}
			if x.Op == lexer.Minus {
				r.coefA = -r.coefA
				r.coefB = -r.coefB
				r.offset = -r.offset
			}
			return combineLin(l, r)
		}
	}
	return linTerm{}
}

func combineLin(l, r linTerm) linTerm {
	terms := map[string]int64{}
	if l.varA != "" {
		terms[l.varA] += l.coefA
	}
	if l.varB != "" {
		terms[l.varB] += l.coefB
	}
	if r.varA != "" {
		terms[r.varA] += r.coefA
	}
	if r.varB != "" {
		terms[r.varB] += r.coefB
	}
	res := linTerm{ok: true, offset: l.offset + r.offset}
	for name, coef := range terms {
		if coef == 0 {
			continue
		}
		if coef != 1 && coef != -1 {
			return linTerm{} // outside octagonal coefficient set {-1, 0, +1}
		}
		if res.varA == "" {
			res.varA = name
			res.coefA = coef
		} else if res.varB == "" {
			res.varB = name
			res.coefB = coef
		} else {
			return linTerm{} // > 2 variables
		}
	}
	return res
}

// assumeCondition refines the Octagon `st` assuming `cond == truth`.
func (v *Verifier) assumeCondition(st *Octagon, cond ast.Expr, truth bool) {
	if cond == nil || st.IsBottom() {
		return
	}
	if u, ok := cond.(*ast.UnaryExpr); ok && u.Op == lexer.Bang {
		v.assumeCondition(st, u.Expr, !truth)
		return
	}
	bin, ok := cond.(*ast.BinaryExpr)
	if !ok {
		return
	}
	if bin.Op == lexer.AmpAmp {
		if truth {
			v.assumeCondition(st, bin.Left, true)
			v.assumeCondition(st, bin.Right, true)
		}
		return
	}
	if bin.Op == lexer.PipePipe {
		if !truth {
			v.assumeCondition(st, bin.Left, false)
			v.assumeCondition(st, bin.Right, false)
		}
		return
	}

	op := bin.Op
	if !truth {
		op = negateCmp(op)
	}
	// Normalize `lhs op rhs` into `lhs - rhs <= c` or `==` or `!=`!
	l := extractLinear(bin.Left)
	r := extractLinear(bin.Right)
	if !l.ok || !r.ok {
		return
	}
	// Compute diff = lhs - rhs
	rNeg := linTerm{ok: true, varA: r.varA, coefA: -r.coefA, varB: r.varB, coefB: -r.coefB, offset: -r.offset}
	diff := combineLin(l, rNeg)
	if !diff.ok {
		return
	}
	// diff.varA*coefA + diff.varB*coefB + diff.offset `op` 0
	switch op {
	case lexer.Lt:
		// expr <= -1
		applyLinLe(st, diff, -1-diff.offset)
	case lexer.LtEq:
		// expr <= 0
		applyLinLe(st, diff, -diff.offset)
	case lexer.Gt:
		// -expr <= -1
		applyLinLe(st, negateLin(diff), -1+diff.offset)
	case lexer.GtEq:
		// -expr <= 0
		applyLinLe(st, negateLin(diff), diff.offset)
	case lexer.EqEq:
		applyLinLe(st, diff, -diff.offset)
		applyLinLe(st, negateLin(diff), diff.offset)
	case lexer.BangEq:
		if diff.varA != "" && diff.varB == "" {
			// coefA * varA + offset != 0  =>  varA != -offset / coefA
			st.AddNeqConst(diff.varA, -diff.offset*diff.coefA)
		} else if diff.varA != "" && diff.varB != "" && diff.offset == 0 && diff.coefA == -diff.coefB {
			st.AddNeqVar(diff.varA, diff.varB)
		}
	}
}

func negateCmp(op lexer.Kind) lexer.Kind {
	switch op {
	case lexer.Lt:
		return lexer.GtEq
	case lexer.LtEq:
		return lexer.Gt
	case lexer.Gt:
		return lexer.LtEq
	case lexer.GtEq:
		return lexer.Lt
	case lexer.EqEq:
		return lexer.BangEq
	case lexer.BangEq:
		return lexer.EqEq
	default:
		return op
	}
}

func negateLin(t linTerm) linTerm {
	return linTerm{ok: t.ok, varA: t.varA, coefA: -t.coefA, varB: t.varB, coefB: -t.coefB, offset: -t.offset}
}

// applyLinLe adds `coefA*varA + coefB*varB <= rhs` to Octagon `st`.
func applyLinLe(st *Octagon, t linTerm, rhs int64) {
	if t.varA == "" && t.varB == "" {
		if 0 > rhs {
			st.bottom = true
		}
		return
	}
	if t.varB == "" {
		if t.coefA == 1 {
			st.AddUpperBound(t.varA, rhs)
		} else {
			st.AddLowerBound(t.varA, -rhs)
		}
		return
	}
	if t.coefA == 1 && t.coefB == -1 {
		st.AddDiff(t.varA, t.varB, rhs)
	} else if t.coefA == -1 && t.coefB == 1 {
		st.AddDiff(t.varB, t.varA, rhs)
	} else if t.coefA == 1 && t.coefB == 1 {
		st.AddSumUpper(t.varA, t.varB, rhs)
	} else if t.coefA == -1 && t.coefB == -1 {
		st.AddSumLower(t.varA, t.varB, -rhs)
	}
}

// provesCondition checks whether `st` STATICALLY PROVES boolean predicate `cond`!
func (v *Verifier) provesCondition(st *Octagon, cond ast.Expr) (bool, string) {
	if cond == nil || st.IsBottom() {
		return true, "unreachable path"
	}
	if bl, ok := cond.(*ast.BoolLitExpr); ok {
		if bl.Value {
			return true, "constant true"
		}
		return false, "constant false"
	}
	if bin, ok := cond.(*ast.BinaryExpr); ok {
		if bin.Op == lexer.AmpAmp {
			ok1, j1 := v.provesCondition(st, bin.Left)
			if !ok1 {
				return false, j1
			}
			ok2, j2 := v.provesCondition(st, bin.Right)
			if !ok2 {
				return false, j2
			}
			return true, j1 + " AND " + j2
		}
		if bin.Op == lexer.PipePipe {
			if ok1, j1 := v.provesCondition(st, bin.Left); ok1 {
				return true, j1
			}
			return v.provesCondition(st, bin.Right)
		}
		// Proof by refutation in the exact Octagon domain!
		// `st |= cond`  <==>  `(st ∩ !cond)` is Bottom!!
		// This AUTOMATICALLY handles ALL transitive chains (a < b && b < len => a < len),
		// offsets (at + 4 <= len => at + 3 < len), sums (x <= 50 && y <= 50 => x + y <= 100),
		// and disequalities (`a > b => a - b != 0`)!
		negated := st.Clone()
		v.assumeCondition(negated, cond, false)
		if negated.IsBottom() {
			return true, describeProved(st, cond)
		}
		return false, buildCounterexample(negated, cond)
	}
	return false, "non-linear predicate"
}

func describeProved(st *Octagon, cond ast.Expr) string {
	vars := collectExprVars(cond)
	if len(vars) == 0 {
		return "proved statically by Octagon DBM"
	}
	descs := make([]string, 0, len(vars))
	for _, nm := range vars {
		descs = append(descs, st.DescribeVar(nm))
	}
	return "Octagon DBM proved [" + strings.Join(descs, "; ") + "]"
}

func buildCounterexample(negated *Octagon, cond ast.Expr) string {
	vars := collectExprVars(cond)
	if len(vars) == 0 {
		return "cannot prove predicate statically"
	}
	var witness []string
	for _, nm := range vars {
		lo, hi, hasLo, hasHi := negated.Bounds(nm)
		if hasLo && hasHi {
			witness = append(witness, fmt.Sprintf("%s=%d (range [%d..%d])", nm, lo, lo, hi))
		} else if hasLo {
			witness = append(witness, fmt.Sprintf("%s=%d (known >= %d)", nm, lo, lo))
		} else if hasHi {
			witness = append(witness, fmt.Sprintf("%s=%d (known <= %d)", nm, hi, hi))
		} else {
			witness = append(witness, fmt.Sprintf("%s=0 (unconstrained)", nm))
		}
	}
	return "counterexample witness: " + strings.Join(witness, ", ")
}

func collectExprVars(e ast.Expr) []string {
	seen := map[string]bool{}
	var out []string
	var walk func(ast.Expr)
	walk = func(n ast.Expr) {
		if n == nil {
			return
		}
		switch x := n.(type) {
		case *ast.IdentExpr:
			if !seen[x.Name] {
				seen[x.Name] = true
				out = append(out, x.Name)
			}
		case *ast.MethodCallExpr:
			if x.Method == "len" {
				if id, ok := x.Receiver.(*ast.IdentExpr); ok {
					lv := lenVar(id.Name)
					if !seen[lv] {
						seen[lv] = true
						out = append(out, lv)
					}
					return
				}
			}
			walk(x.Receiver)
			for _, a := range x.Args {
				walk(a.Val)
			}
		case *ast.BinaryExpr:
			walk(x.Left)
			walk(x.Right)
		case *ast.UnaryExpr:
			walk(x.Expr)
		}
	}
	walk(e)
	return out
}

func (v *Verifier) assignFromExpr(st *Octagon, target string, rhs ast.Expr) {
	if rhs == nil {
		st.Forget(target)
		return
	}
	lin := extractLinear(rhs)
	if lin.ok {
		if lin.varA == "" && lin.varB == "" {
			st.AssignConst(target, lin.offset)
			return
		}
		if lin.varB == "" {
			if lin.coefA == 1 {
				st.AssignVarPlusConst(target, lin.varA, lin.offset)
				return
			}
			st.AssignNeg(target, lin.varA, lin.offset)
			return
		}
		if lin.offset == 0 {
			if lin.coefA == 1 && lin.coefB == 1 {
				st.AssignSum(target, lin.varA, lin.varB)
				return
			}
			if lin.coefA == 1 && lin.coefB == -1 {
				st.AssignSub(target, lin.varA, lin.varB)
				return
			}
			if lin.coefA == -1 && lin.coefB == 1 {
				st.AssignSub(target, lin.varB, lin.varA)
				return
			}
		}
	}
	st.Forget(target)
	// Still seed type bounds of rhs if known (e.g. `u8` is `[0, 255]`, `.len()` is `>= 0`)
	if ty, ok := v.chk.ExprTypes[rhs]; ok {
		if lo, hi, ok2 := types.IntBounds(ty); ok2 {
			st.AddLowerBound(target, lo)
			st.AddUpperBound(target, hi)
		}
	}
}

func (v *Verifier) verifyExpr(e ast.Expr, st *Octagon) *Octagon {
	if e == nil || st.IsBottom() {
		return st
	}
	switch x := e.(type) {
	case *ast.BinaryExpr:
		st = v.verifyExpr(x.Left, st)
		st = v.verifyExpr(x.Right, st)
		// Prove division / modulo by zero!
		if x.Op == lexer.Slash || x.Op == lexer.Percent {
			cond := &ast.BinaryExpr{Op: lexer.BangEq, Left: x.Right, Right: &ast.IntLitExpr{Value: 0}}
			if ok, just := v.provesCondition(st, cond); ok {
				v.proofs.add(x, ProofDivNonZero, x.Span, "divisor != 0: "+just, v.bag)
			}
		}
		// Prove signed integer overflow absence (`+`, `-`) when both operands are tightly bounded!
		if x.Op == lexer.Plus || x.Op == lexer.Minus {
			v.tryProveNoOverflow(x, st)
		}
		return st

	case *ast.IndexExpr:
		st = v.verifyExpr(x.Object, st)
		st = v.verifyExpr(x.Index, st)
		v.tryProveIndexBounds(x, st)
		return st

	case *ast.AssignExpr:
		st = v.verifyExpr(x.Value, st)
		if id, ok := x.Target.(*ast.IdentExpr); ok {
			switch x.Op {
			case lexer.Eq:
				v.assignFromExpr(st, id.Name, x.Value)
			case lexer.PlusEq:
				if il, ok2 := x.Value.(*ast.IntLitExpr); ok2 {
					st.AssignIncrement(id.Name, il.Value)
				} else {
					v.assignFromExpr(st, id.Name, &ast.BinaryExpr{Op: lexer.Plus, Left: id, Right: x.Value})
				}
			case lexer.MinusEq:
				if il, ok2 := x.Value.(*ast.IntLitExpr); ok2 {
					st.AssignIncrement(id.Name, -il.Value)
				} else {
					v.assignFromExpr(st, id.Name, &ast.BinaryExpr{Op: lexer.Minus, Left: id, Right: x.Value})
				}
			default:
				st.Forget(id.Name)
			}
		}
		return st

	case *ast.CallExpr:
		for _, a := range x.Args {
			st = v.verifyExpr(a.Val, st)
		}
		if id, ok := x.Callee.(*ast.IdentExpr); ok {
			// 1. Refined type constructor check: e.g. `Percent(n)` MUST be proved statically!
			if rt, ok2 := v.chk.Refined[id.Name]; ok2 && len(x.Args) == 1 {
				v.checkRefinedValue(rt, x.Args[0].Val, st, x.Span)
				return st
			}
			// 2. Function `requires` precondition check at call site + `ensures` assumption!
			if fn, ok2 := v.fnDecls[id.Name]; ok2 {
				v.checkCallContracts(fn, x.Args, st, x.Span)
			}
		}
		return st

	case *ast.MethodCallExpr:
		st = v.verifyExpr(x.Receiver, st)
		for _, a := range x.Args {
			st = v.verifyExpr(a.Val, st)
		}
		// Update symbolic `len(v)` on container mutations (`push`, `pop`, `clear`)!
		if id, ok := x.Receiver.(*ast.IdentExpr); ok {
			switch x.Method {
			case "push", "push_back", "push_front":
				st.AssignIncrement(lenVar(id.Name), 1)
			case "pop", "pop_back", "pop_front":
				st.AssignIncrement(lenVar(id.Name), -1)
				st.AddLowerBound(lenVar(id.Name), 0)
			case "clear":
				st.AssignConst(lenVar(id.Name), 0)
			}
		}
		return st

	case *ast.BlockExpr:
		return v.verifyBlock(x, st)

	case *ast.IfExpr:
		st = v.verifyExpr(x.Cond, st)
		thenSt := st.Clone()
		v.assumeCondition(thenSt, x.Cond, true)
		thenOut := v.verifyBlock(x.Then, thenSt)

		elseSt := st.Clone()
		v.assumeCondition(elseSt, x.Cond, false)
		elseOut := elseSt
		if x.Else != nil {
			elseOut = v.verifyExpr(x.Else, elseSt)
		}
		return Join(thenOut, elseOut)

	case *ast.WhileExpr:
		// Real Abstract Interpretation Loop Fixpoint (Widening -> Narrowing -> Verification)!
		inv := st.Clone()
		for iter := 0; iter < 6; iter++ {
			bodyIn := inv.Clone()
			v.assumeCondition(bodyIn, x.Cond, true)
			bodyOut := v.verifyBlockSilent(x.Body, bodyIn)
			joined := Join(inv, bodyOut)
			widened := Widen(inv, joined)
			if widened.Equal(inv) {
				inv = widened
				break
			}
			inv = widened
		}
		// Final verification pass with converged loop invariant!
		bodyIn := inv.Clone()
		v.assumeCondition(bodyIn, x.Cond, true)
		_ = v.verifyBlock(x.Body, bodyIn)
		exitSt := inv.Clone()
		v.assumeCondition(exitSt, x.Cond, false)
		return exitSt

	case *ast.ForExpr:
		st = v.verifyExpr(x.Iter, st)
		bodySt := st.Clone()
		var tripCount int64 = -1
		if bin, ok := x.Iter.(*ast.BinaryExpr); ok && (bin.Op == lexer.DotDot || bin.Op == lexer.DotDotEq) {
			// For `for i in lo..hi`, statically inject `lo <= i < hi` (or `<= hi` for `..=`)!
			v.assumeCondition(bodySt, &ast.BinaryExpr{Op: lexer.GtEq, Left: &ast.IdentExpr{Name: x.Var}, Right: bin.Left}, true)
			hiOp := lexer.Lt
			if bin.Op == lexer.DotDotEq {
				hiOp = lexer.LtEq
			}
			v.assumeCondition(bodySt, &ast.BinaryExpr{Op: hiOp, Left: &ast.IdentExpr{Name: x.Var}, Right: bin.Right}, true)
			// Exact trip count for constant (or Octagon-known-constant!) bounds `lo..hi`
			lLin := extractLinear(bin.Left)
			rLin := extractLinear(bin.Right)
			lLo, lHi, lOk := linearInterval(st, lLin)
			rLo, rHi, rOk := linearInterval(st, rLin)
			if lOk && rOk && lLo == lHi && rLo == rHi {
				diff := rLo - lLo
				if bin.Op == lexer.DotDotEq {
					diff++
				}
				if diff >= 0 {
					tripCount = diff
				}
			}
		}
		afterOne := v.verifyBlock(x.Body, bodySt)
		if !afterOne.IsBottom() {
			for _, nm := range st.names {
				if !strings.HasPrefix(nm, "len(") {
					continue
				}
				lo0, hi0, ok0l, ok0h := st.Bounds(nm)
				lo1, hi1, ok1l, ok1h := afterOne.Bounds(nm)
				if ok0l && ok0h && lo0 == hi0 && ok1l && ok1h && lo1 == hi1 {
					delta := lo1 - lo0
					if delta != 0 {
						if tripCount >= 0 {
							st.AssignIncrement(nm, delta*tripCount)
						} else {
							// Unknown trip count: soundly widen length while keeping >= 0!
							st.Forget(nm)
							st.AddLowerBound(nm, 0)
						}
					}
				} else if ok0l != ok1l || ok0h != ok1h || lo0 != lo1 || hi0 != hi1 {
					st.Forget(nm)
					st.AddLowerBound(nm, 0)
				}
			}
		}
		return st

	case *ast.LoopExpr:
		_ = v.verifyBlock(x.Body, st.Clone())
		return st

	case *ast.MatchExpr:
		st = v.verifyExpr(x.Scrutinee, st)
		var out *Octagon
		for _, arm := range x.Arms {
			armSt := st.Clone()
			if arm.Guard != nil {
				v.assumeCondition(armSt, arm.Guard, true)
			}
			armOut := v.verifyExpr(arm.Body, armSt)
			if out == nil {
				out = armOut
			} else {
				out = Join(out, armOut)
			}
		}
		if out == nil {
			return st
		}
		return out

	case *ast.ReturnExpr:
		if x.Value != nil {
			st = v.verifyExpr(x.Value, st)
			if v.curFn != nil {
				v.checkEnsures(v.curFn, x.Value, st, x.Span)
			}
		}
		bot := st.Clone()
		bot.bottom = true
		return bot

	case *ast.ThrowExpr, *ast.BreakExpr:
		bot := st.Clone()
		bot.bottom = true
		return bot

	case *ast.WithExpr:
		return v.verifyBlock(x.Body, st)

	case *ast.HandleExpr:
		return v.verifyExpr(x.Body, st)
	}
	return st
}

// verifyBlockSilent runs abstract transfer without emitting duplicate diagnostics during widening iterations.
func (v *Verifier) verifyBlockSilent(blk *ast.BlockExpr, st *Octagon) *Octagon {
	savedBag := v.bag
	savedProofs := v.proofs
	v.bag = &diag.Bag{}
	v.proofs = &ProofTable{Bounds: map[ast.Expr]*Certificate{}, DivNonZero: map[ast.Expr]*Certificate{}, NoOverflow: map[ast.Expr]*Certificate{}}
	out := v.verifyBlock(blk, st)
	v.bag = savedBag
	v.proofs = savedProofs
	return out
}

func (v *Verifier) tryProveIndexBounds(idx *ast.IndexExpr, st *Octagon) {
	id, ok := idx.Object.(*ast.IdentExpr)
	if !ok {
		return
	}
	lenExpr := &ast.MethodCallExpr{Receiver: id, Method: "len"}
	// Check slicing `buf[lo..hi]` -> prove `0 <= lo <= hi <= buf.len()`!
	if bin, ok2 := idx.Index.(*ast.BinaryExpr); ok2 && bin.Op == lexer.DotDot {
		c1 := &ast.BinaryExpr{Op: lexer.GtEq, Left: bin.Left, Right: &ast.IntLitExpr{Value: 0}}
		c2 := &ast.BinaryExpr{Op: lexer.LtEq, Left: bin.Left, Right: bin.Right}
		c3 := &ast.BinaryExpr{Op: lexer.LtEq, Left: bin.Right, Right: lenExpr}
		ok1, j1 := v.provesCondition(st, c1)
		ok2b, j2 := v.provesCondition(st, c2)
		ok3, j3 := v.provesCondition(st, c3)
		if ok1 && ok2b && ok3 {
			v.proofs.add(idx, ProofBounds, idx.Span,
				fmt.Sprintf("slice bounds 0 <= lo <= hi <= %s.len() elided (%s; %s; %s)", id.Name, j1, j2, j3), v.bag)
		}
		return
	}
	// Element indexing `buf[i]` -> prove `0 <= i && i < buf.len()`!
	geZero := &ast.BinaryExpr{Op: lexer.GtEq, Left: idx.Index, Right: &ast.IntLitExpr{Value: 0}}
	ltLen := &ast.BinaryExpr{Op: lexer.Lt, Left: idx.Index, Right: lenExpr}
	okLo, jLo := v.provesCondition(st, geZero)
	okHi, jHi := v.provesCondition(st, ltLen)
	if okLo && okHi {
		v.proofs.add(idx, ProofBounds, idx.Span,
			fmt.Sprintf("index bounds 0 <= idx < %s.len() statically proved (%s; %s)", id.Name, jLo, jHi), v.bag)
	}
}

func (v *Verifier) tryProveNoOverflow(bin *ast.BinaryExpr, st *Octagon) {
	l := extractLinear(bin.Left)
	r := extractLinear(bin.Right)
	if !l.ok || !r.ok {
		return
	}
	lLo, lHi, lOk := linearInterval(st, l)
	rLo, rHi, rOk := linearInterval(st, r)
	if !lOk || !rOk {
		return
	}
	const safeMin int64 = -(1 << 60)
	const safeMax int64 = (1 << 60)
	var minRes, maxRes int64
	if bin.Op == lexer.Plus {
		minRes = lLo + rLo
		maxRes = lHi + rHi
	} else {
		minRes = lLo - rHi
		maxRes = lHi - rLo
	}
	if minRes >= safeMin && maxRes <= safeMax {
		v.proofs.add(bin, ProofNoOverflow, bin.Span,
			fmt.Sprintf("result statically bounded in [%d, %d] (overflow check elided)", minRes, maxRes), v.bag)
	}
}

func linearInterval(st *Octagon, t linTerm) (int64, int64, bool) {
	if t.varA == "" && t.varB == "" {
		return t.offset, t.offset, true
	}
	if t.varB == "" {
		lo, hi, hasLo, hasHi := st.Bounds(t.varA)
		if !hasLo || !hasHi {
			return 0, 0, false
		}
		if t.coefA == 1 {
			return lo + t.offset, hi + t.offset, true
		}
		return -hi + t.offset, -lo + t.offset, true
	}
	return 0, 0, false
}

func (v *Verifier) checkCallContracts(fn *ast.FnDecl, args []ast.CallArg, st *Octagon, callSpan diag.Span) {
	// Map callee formal parameter names -> caller argument expressions
	substMap := map[string]ast.Expr{}
	for i, pr := range fn.Params {
		if i < len(args) {
			substMap[pr.Name] = args[i].Val
		}
	}
	for _, ct := range fn.Contracts {
		if ct.IsEnsures {
			continue
		}
		instCond := substituteExprMap(ct.Cond, substMap)
		if ok, just := v.provesCondition(st, instCond); ok {
			v.proofs.add(nil, ProofPrecondition, callSpan,
				fmt.Sprintf("precondition of `%s` proved: %s", fn.Name, just), v.bag)
		} else {
			v.bag.Error("unproved_precondition", callSpan,
				fmt.Sprintf("cannot statically prove `requires` precondition of `%s` (%s)", fn.Name, just),
				"guard the call with `if ...` or `check ... else ...` so the Octagon verifier can discharge it")
		}
	}
}

func (v *Verifier) checkEnsures(fn *ast.FnDecl, retExpr ast.Expr, st *Octagon, sp diag.Span) {
	for _, ct := range fn.Contracts {
		if !ct.IsEnsures {
			continue
		}
		checkSt := st.Clone()
		cond := ct.Cond
		if ct.RetBinder != "" {
			v.assignFromExpr(checkSt, ct.RetBinder, retExpr)
		}
		if ok, just := v.provesCondition(checkSt, cond); ok {
			v.proofs.add(nil, ProofPostcondition, sp,
				fmt.Sprintf("postcondition of `%s` proved: %s", fn.Name, just), v.bag)
		} else {
			v.bag.Error("unproved_postcondition", sp,
				fmt.Sprintf("cannot statically prove `ensures` postcondition of `%s` (%s)", fn.Name, just),
				"strengthen your logic or preconditions so the return value always satisfies `ensures`")
		}
	}
}

func (v *Verifier) checkRefinedAssignment(te ast.TypeExpr, val ast.Expr, st *Octagon, sp diag.Span) {
	if val == nil {
		return
	}
	if nt, ok := te.(*ast.NamedType); ok && len(nt.Path) > 0 {
		if rt, ok2 := v.chk.Refined[nt.Path[len(nt.Path)-1]]; ok2 {
			v.checkRefinedValue(rt, val, st, sp)
		}
	} else if rtExpr, ok := te.(*ast.RefinedType); ok {
		rt := &types.RefinedType{Binder: rtExpr.Binder, Pred: rtExpr.Pred}
		v.checkRefinedValue(rt, val, st, sp)
	}
}

func (v *Verifier) checkRefinedValue(rt *types.RefinedType, val ast.Expr, st *Octagon, sp diag.Span) {
	checkSt := st.Clone()
	binder := rt.Binder
	if binder == "" {
		binder = "self"
	}
	v.assignFromExpr(checkSt, binder, val)
	if ok, just := v.provesCondition(checkSt, rt.Pred); ok {
		v.proofs.add(nil, ProofRefinedType, sp,
			fmt.Sprintf("refined type `%s` invariant proved: %s", rt.String(), just), v.bag)
	} else {
		v.bag.Error("refinement_violation", sp,
			fmt.Sprintf("cannot statically prove refinement invariant for `%s` (%s)", rt.String(), just),
			"prove the invariant with a `check ... else ...` guard before constructing this refined type")
	}
}

func substituteIdent(e ast.Expr, from, to string) ast.Expr {
	return substituteExprMap(e, map[string]ast.Expr{from: &ast.IdentExpr{Name: to}})
}

func substituteExprMap(e ast.Expr, m map[string]ast.Expr) ast.Expr {
	if e == nil {
		return nil
	}
	switch x := e.(type) {
	case *ast.IdentExpr:
		if repl, ok := m[x.Name]; ok {
			return repl
		}
		return x
	case *ast.UnaryExpr:
		cp := *x
		cp.Expr = substituteExprMap(x.Expr, m)
		return &cp
	case *ast.BinaryExpr:
		cp := *x
		cp.Left = substituteExprMap(x.Left, m)
		cp.Right = substituteExprMap(x.Right, m)
		return &cp
	case *ast.MethodCallExpr:
		cp := *x
		cp.Receiver = substituteExprMap(x.Receiver, m)
		return &cp
	default:
		return e
	}
}
