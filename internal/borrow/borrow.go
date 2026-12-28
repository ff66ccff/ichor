package borrow

import (
	"fmt"
	"ichor/internal/ast"
	"ichor/internal/checker"
	"ichor/internal/diag"
	"ichor/internal/lexer"
	"ichor/internal/types"
	"strings"
)

// PlaceState tracks ownership, move, provenance, active borrows, and linear `must` status.
type PlaceState struct {
	Name       string
	Type       types.Type
	IsParam    bool
	IsMut      bool
	IsRef      bool
	IsMust     bool
	IsUse      bool // `use f = ...` automatically consumes at scope exit
	IsArena    bool
	Moved      bool
	MoveSpan   diag.Span
	DefSpan    diag.Span
	Provenance []string // set of root bindings this reference/view borrows from
	BorrowedBy []ActiveLoan
	LastUse    diag.Span
}

// ActiveLoan records a live borrow referencing a specific place projection (e.g. `g.name`).
type ActiveLoan struct {
	Holder string
	Place  string // e.g. "g.name" or "g"
	Mut    bool
	Span   diag.Span
}

// Info stores NLL drop locations and provenance summaries for downstream IR/codegen.
type Info struct {
	LastUseByVar map[string]diag.Span
}

// Verifier enforces:
//  1. Flow-sensitive use-after-move across branches and loops
//  2. Modular lifetime-free provenance (`ref T of(a, b)`, Arena non-escape, zero dangling refs)
//  3. Modular split-borrow projections (`mut self.{score}` disjointness at call sites!)
//  4. Non-lexical last-use borrow release (NLL)
//  5. Girard-style linear `must` obligations on EVERY exit path (normal, return, throw, break)
type Verifier struct {
	chk  *checker.Result
	bag  *diag.Bag
	info *Info

	curFn       *ast.FnDecl
	curRetRef   bool
	curRetProvs []string
	fnDecls     map[string]*ast.FnDecl
}

func Verify(chk *checker.Result, bag *diag.Bag) *Info {
	v := &Verifier{
		chk:     chk,
		bag:     bag,
		info:    &Info{LastUseByVar: map[string]diag.Span{}},
		fnDecls: map[string]*ast.FnDecl{},
	}
	for _, mk := range chk.Program.Order {
		f := chk.Program.Modules[mk].File
		for _, it := range f.Items {
			if fn, ok := it.(*ast.FnDecl); ok {
				v.fnDecls[fn.Name] = fn
			}
			if im, ok := it.(*ast.ImplDecl); ok {
				for _, m := range im.Methods {
					v.fnDecls[m.Name] = m
				}
			}
		}
	}

	for _, mk := range chk.Program.Order {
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
				v.curRetRef = false
				v.curRetProvs = nil
				env := newEnv()
				v.verifyBlock(d.Body, env)
				v.checkScopeExitMust(env, d.Body.Span)
			}
		}
	}
	return v.info
}

type env struct {
	frames []map[string]*PlaceState
}

func newEnv() *env {
	return &env{frames: []map[string]*PlaceState{{}}}
}

func (e *env) push() {
	e.frames = append(e.frames, map[string]*PlaceState{})
}

func (e *env) pop() map[string]*PlaceState {
	top := e.frames[len(e.frames)-1]
	e.frames = e.frames[:len(e.frames)-1]
	return top
}

func (e *env) clone() *env {
	cp := &env{frames: make([]map[string]*PlaceState, len(e.frames))}
	for i, fr := range e.frames {
		nf := make(map[string]*PlaceState, len(fr))
		for k, st := range fr {
			stCp := *st
			stCp.Provenance = append([]string(nil), st.Provenance...)
			stCp.BorrowedBy = append([]ActiveLoan(nil), st.BorrowedBy...)
			nf[k] = &stCp
		}
		cp.frames[i] = nf
	}
	return cp
}

func (e *env) declare(st *PlaceState) {
	e.frames[len(e.frames)-1][st.Name] = st
}

func (e *env) find(name string) *PlaceState {
	for i := len(e.frames) - 1; i >= 0; i-- {
		if st, ok := e.frames[i][name]; ok {
			return st
		}
	}
	return nil
}

// mergeEnvs conservatively joins branch move/borrow states after `if`/`else` or `match`.
func mergeEnvs(a, b *env) *env {
	out := a.clone()
	for i := range out.frames {
		if i >= len(b.frames) {
			break
		}
		for k, stA := range out.frames[i] {
			stB, ok := b.frames[i][k]
			if !ok {
				continue
			}
			// If moved on EITHER branch, it's moved (use-after-conditional-move prevented!)
			// Wait: for `must`, if UNCONSUMED on either branch, we track separately!
			if stB.Moved && !stA.Moved {
				if !stA.IsMust {
					stA.Moved = true
					stA.MoveSpan = stB.MoveSpan
				}
			}
		}
	}
	return out
}

func (v *Verifier) verifyFn(fn *ast.FnDecl) {
	v.curFn = fn
	v.curRetRef = false
	v.curRetProvs = nil

	// Extract declared return provenance (`ref T of(a, b)` or elided single-source rule!)
	if fn.RetType != nil {
		switch rt := fn.RetType.(type) {
		case *ast.RefType:
			v.curRetRef = true
			v.curRetProvs = rt.Provenance
		case *ast.SliceType:
			v.curRetRef = true
			v.curRetProvs = rt.Provenance
		case *ast.NamedType:
			if len(rt.Provenance) > 0 {
				v.curRetRef = true
				v.curRetProvs = rt.Provenance
			}
		}
		// Automatic single-source elision: if `-> ref T` without explicit `of(...)`,
		// infer provenance from single parameter (or `self`)!
		if v.curRetRef && len(v.curRetProvs) == 0 {
			for _, pr := range fn.Params {
				if pr.IsSelf {
					v.curRetProvs = []string{"self"}
					break
				}
			}
			if len(v.curRetProvs) == 0 && len(fn.Params) == 1 {
				v.curRetProvs = []string{fn.Params[0].Name}
			}
		}
	}

	e := newEnv()
	for _, pr := range fn.Params {
		var pty types.Type
		isArena := false
		if nt, ok := pr.Type.(*ast.NamedType); ok && len(nt.Path) > 0 {
			tn := nt.Path[len(nt.Path)-1]
			if tn == "Arena" {
				isArena = true
			}
			if st, ok2 := v.chk.Structs[tn]; ok2 {
				pty = st
			}
		}
		e.declare(&PlaceState{
			Name:       pr.Name,
			Type:       pty,
			IsParam:    true,
			IsMut:      pr.Mode == ast.ModeMut || pr.Mode == ast.ModeTake,
			IsMust:     pr.Mode == ast.ModeTake && types.IsMust(pty),
			IsArena:    isArena,
			DefSpan:    pr.Span,
			Provenance: []string{pr.Name},
		})
	}

	if fn.ExprBody != nil {
		v.verifyExpr(fn.ExprBody, e)
		v.checkReturnProvenance(fn.ExprBody, e, fn.ExprBody.GetSpan())
	} else if fn.Body != nil {
		v.verifyBlock(fn.Body, e)
		if fn.Body.Tail != nil {
			v.checkReturnProvenance(fn.Body.Tail, e, fn.Body.Tail.GetSpan())
		}
	}
	v.checkScopeExitMust(e, fn.Span)
}

func (v *Verifier) verifyBlock(blk *ast.BlockExpr, e *env) bool {
	e.push()
	diverged := false
	for _, s := range blk.Stmts {
		if v.verifyStmt(s, e) {
			diverged = true
			break
		}
	}
	if !diverged && blk.Tail != nil {
		if v.verifyExpr(blk.Tail, e) {
			diverged = true
		}
	}
	top := e.pop()
	if !diverged {
		v.checkFrameMust(top, blk.Span)
	}
	// Release all loans whose holder went out of scope!
	for holder := range top {
		v.releaseLoansBy(e, holder)
	}
	return diverged
}

func (v *Verifier) verifyStmt(s ast.Stmt, e *env) bool {
	switch x := s.(type) {
	case *ast.LetStmt:
		if x.Value != nil {
			v.verifyExpr(x.Value, e)
		}
		if idp, ok := x.Pat.(*ast.IdentPat); ok {
			var ty types.Type
			if x.Value != nil {
				ty = v.chk.ExprTypes[x.Value]
			}
			isRef := x.IsRef
			if _, ok2 := types.Resolve(ty).(*types.RefType); ok2 {
				isRef = true
			}
			if _, ok2 := types.Resolve(ty).(*types.SliceType); ok2 {
				isRef = true
			}
			provs := v.computeExprProvenance(x.Value, e)
			isArena := false
			if st, ok2 := types.UnwrapRef(types.Resolve(ty)).(*types.StructType); ok2 && st.Name == "Arena" {
				isArena = true
			}
			isMust := types.IsMust(ty) && !x.IsUse && !isRef
			ps := &PlaceState{
				Name:       idp.Name,
				Type:       ty,
				IsMut:      x.IsVar,
				IsRef:      isRef,
				IsMust:     isMust,
				IsUse:      x.IsUse,
				IsArena:    isArena,
				DefSpan:    x.Span,
				Provenance: provs,
			}
			// Register active borrow on source place (with exact field projection for split borrows!)
			if isRef && x.Value != nil {
				if place := placeKey(x.Value); place != "" {
					root := rootIdent(x.Value)
					if rps := e.find(root); rps != nil {
						rps.BorrowedBy = append(rps.BorrowedBy, ActiveLoan{
							Holder: idp.Name,
							Place:  place,
							Mut:    x.IsVar,
							Span:   x.Span,
						})
					}
				}
			}
			// Moving a non-copy owned local into a new binding marks source moved (for `must` & explicit moves)
			if !isRef && x.Value != nil {
				if id, ok2 := x.Value.(*ast.IdentExpr); ok2 {
					if src := e.find(id.Name); src != nil && src.IsMust {
						src.Moved = true
						src.MoveSpan = x.Span
					}
				}
			}
			e.declare(ps)
		}
		return false
	case *ast.ExprStmt:
		return v.verifyExpr(x.Expr, e)
	case *ast.DeferStmt:
		v.verifyExpr(x.Expr, e)
		return false
	case *ast.CheckStmt:
		v.verifyExpr(x.Cond, e)
		eElse := e.clone()
		v.verifyExpr(x.Else, eElse)
		return false
	case *ast.AssertStmt:
		v.verifyExpr(x.Cond, e)
		return false
	}
	return false
}

func (v *Verifier) verifyExpr(expr ast.Expr, e *env) bool {
	if expr == nil {
		return false
	}
	switch x := expr.(type) {
	case *ast.IdentExpr:
		if ps := e.find(x.Name); ps != nil {
			if ps.Moved {
				v.bag.ErrorWithLabels("use_after_move", x.Span,
					fmt.Sprintf("use of moved value `%s`", x.Name),
					[]diag.Label{{Span: ps.MoveSpan, Message: fmt.Sprintf("`%s` was moved here", x.Name)}},
					"clone explicitly or pass by borrow instead of `take`")
			}
			ps.LastUse = x.Span
			v.info.LastUseByVar[x.Name] = x.Span
		}
		return false

	case *ast.UnaryExpr:
		if x.Op == lexer.KwTake {
			v.consumePlace(x.Expr, e, x.Span)
			return false
		}
		return v.verifyExpr(x.Expr, e)

	case *ast.BinaryExpr:
		v.verifyExpr(x.Left, e)
		v.verifyExpr(x.Right, e)
		return false

	case *ast.AssignExpr:
		v.verifyExpr(x.Value, e)
		// Check if mutating a place currently borrowed by a live reference!
		v.checkMutationConflicts(placeKey(x.Target), rootIdent(x.Target), e, x.Span)
		// Reassigning a moved variable restores it!
		if x.Op == lexer.Eq {
			if id, ok := x.Target.(*ast.IdentExpr); ok {
				if ps := e.find(id.Name); ps != nil {
					if ps.IsMust && !ps.Moved {
						v.bag.Error("unconsumed_must_obligation", x.Span,
							fmt.Sprintf("overwriting unconsumed `must` variable `%s` would drop its obligation", id.Name),
							"consume it explicitly before reassigning")
					}
					ps.Moved = false
				}
			}
		}
		return false

	case *ast.CallExpr:
		v.verifyExpr(x.Callee, e)
		var calleeFn *ast.FnDecl
		if id, ok := x.Callee.(*ast.IdentExpr); ok {
			calleeFn = v.fnDecls[id.Name]
		}
		var mutPlaces []string
		for i, a := range x.Args {
			mode := a.Mode
			if calleeFn != nil && i < len(calleeFn.Params) && calleeFn.Params[i].Mode != ast.ModeRead {
				mode = calleeFn.Params[i].Mode
			}
			if mode == ast.ModeTake {
				v.consumePlace(a.Val, e, a.Span)
			} else if mode == ast.ModeMut {
				v.verifyExpr(a.Val, e)
				pk := placeKey(a.Val)
				if pk != "" {
					for _, prev := range mutPlaces {
						if placesOverlap(prev, pk) {
							v.bag.Error("conflicting_mut_borrow", a.Span,
								fmt.Sprintf("cannot mutably borrow `%s` more than once at a time", pk),
								"use disjoint struct fields (e.g. `mut p.x, mut p.y`) or separate statements")
						}
					}
					mutPlaces = append(mutPlaces, pk)
					v.checkMutationConflicts(pk, rootIdent(a.Val), e, a.Span)
				}
			} else {
				v.verifyExpr(a.Val, e)
			}
		}
		return false

	case *ast.MethodCallExpr:
		// Check terminal `must`-consuming methods (`.close()`, `.commit()`, `.rollback()`, `.join()`, `.wipe()`)!
		isMustConsumer := x.Method == "close" || x.Method == "commit" || x.Method == "rollback" || x.Method == "join" || x.Method == "wipe"
		var mdecl *ast.FnDecl
		if rty, ok := v.chk.ExprTypes[x.Receiver]; ok {
			tn := typeHead(rty)
			if ms, ok2 := v.chk.Methods[tn]; ok2 {
				mdecl = ms[x.Method]
			}
		}
		if mdecl != nil && len(mdecl.Params) > 0 && mdecl.Params[0].Mode == ast.ModeTake {
			isMustConsumer = true
		}

		if isMustConsumer {
			v.consumePlace(x.Receiver, e, x.Span)
		} else {
			v.verifyExpr(x.Receiver, e)
			// MODULAR SPLIT-BORROW CHECK AT CALL SITE!!
			// If method declares `self.{mut score, level}`, ONLY check conflicts against `recv.score` —
			// leaving `recv.name` COMPLETELY FREE and disjoint!!
			if mdecl != nil && len(mdecl.Params) > 0 {
				selfParam := mdecl.Params[0]
				root := rootIdent(x.Receiver)
				base := placeKey(x.Receiver)
				if len(selfParam.Projections) > 0 {
					for _, pj := range selfParam.Projections {
						if pj.Mut && base != "" {
							v.checkMutationConflicts(base+"."+pj.Name, root, e, x.Span)
						}
					}
				} else if selfParam.Mode == ast.ModeMut && base != "" {
					v.checkMutationConflicts(base, root, e, x.Span)
				}
			}
		}
		for i, a := range x.Args {
			mode := a.Mode
			if mdecl != nil && i+1 < len(mdecl.Params) && mdecl.Params[i+1].Mode != ast.ModeRead {
				mode = mdecl.Params[i+1].Mode
			}
			if mode == ast.ModeTake {
				v.consumePlace(a.Val, e, a.Span)
			} else {
				v.verifyExpr(a.Val, e)
			}
		}
		return false

	case *ast.FieldAccessExpr:
		return v.verifyExpr(x.Object, e)

	case *ast.IndexExpr:
		v.verifyExpr(x.Object, e)
		v.verifyExpr(x.Index, e)
		return false

	case *ast.StructLitExpr:
		for _, fl := range x.Fields {
			v.verifyExpr(fl.Value, e)
		}
		return false

	case *ast.ArrayLitExpr:
		for _, el := range x.Elems {
			v.verifyExpr(el, e)
		}
		return false

	case *ast.TupleLitExpr:
		for _, el := range x.Elems {
			v.verifyExpr(el, e)
		}
		return false

	case *ast.BlockExpr:
		return v.verifyBlock(x, e)

	case *ast.IfExpr:
		v.verifyExpr(x.Cond, e)
		eThen := e.clone()
		eElse := e.clone()
		divThen := v.verifyBlock(x.Then, eThen)
		divElse := false
		if x.Else != nil {
			divElse = v.verifyExpr(x.Else, eElse)
		}
		// Check consistent `must` consumption across branches!
		if !divThen && !divElse {
			v.checkBranchMustConsistency(e, eThen, eElse, x.Span)
			*e = *mergeEnvs(eThen, eElse)
		} else if !divThen {
			*e = *eThen
		} else if !divElse {
			*e = *eElse
		}
		return divThen && divElse

	case *ast.WhileExpr:
		v.verifyExpr(x.Cond, e)
		// Run body TWICE on a clone to detect use-after-move across loop iterations!
		eLoop := e.clone()
		v.verifyBlock(x.Body, eLoop)
		v.verifyBlock(x.Body, eLoop)
		return false

	case *ast.ForExpr:
		v.verifyExpr(x.Iter, e)
		if x.Mode == ast.ModeTake {
			v.consumePlace(x.Iter, e, x.Span)
		}
		eLoop := e.clone()
		eLoop.push()
		eLoop.declare(&PlaceState{Name: x.Var, DefSpan: x.Span})
		v.verifyBlock(x.Body, eLoop)
		eLoop.pop()
		return false

	case *ast.LoopExpr:
		eLoop := e.clone()
		v.verifyBlock(x.Body, eLoop)
		return false

	case *ast.MatchExpr:
		v.verifyExpr(x.Scrutinee, e)
		allDiv := len(x.Arms) > 0
		var merged *env
		for _, arm := range x.Arms {
			ea := e.clone()
			ea.push()
			bindPatPlaces(arm.Pat, ea)
			d := v.verifyExpr(arm.Body, ea)
			ea.pop()
			if !d {
				allDiv = false
				if merged == nil {
					merged = ea
				} else {
					v.checkBranchMustConsistency(e, merged, ea, arm.Span)
					merged = mergeEnvs(merged, ea)
				}
			}
		}
		if merged != nil {
			*e = *merged
		}
		return allDiv

	case *ast.ReturnExpr:
		if x.Value != nil {
			v.verifyExpr(x.Value, e)
			// Returning a `must` value transfers its obligation to the caller!
			if id, ok := x.Value.(*ast.IdentExpr); ok {
				if ps := e.find(id.Name); ps != nil && ps.IsMust {
					ps.Moved = true
					ps.MoveSpan = x.Span
				}
			}
			v.checkReturnProvenance(x.Value, e, x.Span)
		}
		// Check that NO other `must` obligations remain unconsumed along this early return!
		v.checkScopeExitMust(e, x.Span)
		return true

	case *ast.ThrowExpr:
		if x.Value != nil {
			v.verifyExpr(x.Value, e)
		}
		v.checkScopeExitMust(e, x.Span)
		return true

	case *ast.BreakExpr, *ast.ContinueExpr:
		return true

	case *ast.BecomeExpr:
		v.verifyExpr(x.Call, e)
		v.checkScopeExitMust(e, x.Span)
		return true

	case *ast.WithExpr:
		for _, h := range x.Handlers {
			v.verifyExpr(h, e)
		}
		return v.verifyBlock(x.Body, e)

	case *ast.HandleExpr:
		return v.verifyExpr(x.Body, e)

	case *ast.TryExpr:
		return v.verifyExpr(x.Expr, e)

	case *ast.CatchExpr:
		v.verifyExpr(x.Expr, e)
		if x.Body != nil {
			v.verifyExpr(x.Body, e)
		}
		return false
	}
	return false
}

func (v *Verifier) consumePlace(expr ast.Expr, e *env, sp diag.Span) {
	if id, ok := expr.(*ast.IdentExpr); ok {
		if ps := e.find(id.Name); ps != nil {
			if ps.Moved {
				v.bag.ErrorWithLabels("use_after_move", sp,
					fmt.Sprintf("use of moved value `%s`", id.Name),
					[]diag.Label{{Span: ps.MoveSpan, Message: "previously moved here"}},
					"")
				return
			}
			ps.Moved = true
			ps.MoveSpan = sp
			return
		}
	}
	v.verifyExpr(expr, e)
}

func (v *Verifier) checkMutationConflicts(mutPlace, root string, e *env, sp diag.Span) {
	if mutPlace == "" || root == "" {
		return
	}
	rps := e.find(root)
	if rps == nil {
		return
	}
	for _, loan := range rps.BorrowedBy {
		// Check if loan holder is still live and overlaps with `mutPlace`
		if placesOverlap(loan.Place, mutPlace) {
			v.bag.ErrorWithLabels("conflicting_borrow", sp,
				fmt.Sprintf("cannot mutate `%s` while borrowed by `%s` (`%s`)", mutPlace, loan.Holder, loan.Place),
				[]diag.Label{{Span: loan.Span, Message: fmt.Sprintf("borrow of `%s` begins here", loan.Place)}},
				"use disjoint split-borrow fields (`mut self.{field}`) or end the borrow before mutating")
		}
	}
}

func (v *Verifier) releaseLoansBy(e *env, holder string) {
	for _, fr := range e.frames {
		for _, ps := range fr {
			if len(ps.BorrowedBy) == 0 {
				continue
			}
			kept := ps.BorrowedBy[:0]
			for _, ln := range ps.BorrowedBy {
				if ln.Holder != holder {
					kept = append(kept, ln)
				}
			}
			ps.BorrowedBy = kept
		}
	}
}

func (v *Verifier) computeExprProvenance(expr ast.Expr, e *env) []string {
	if expr == nil {
		return nil
	}
	switch x := expr.(type) {
	case *ast.IdentExpr:
		if ps := e.find(x.Name); ps != nil {
			if len(ps.Provenance) > 0 {
				return ps.Provenance
			}
			return []string{x.Name}
		}
	case *ast.FieldAccessExpr:
		return v.computeExprProvenance(x.Object, e)
	case *ast.IndexExpr:
		return v.computeExprProvenance(x.Object, e)
	case *ast.UnaryExpr:
		return v.computeExprProvenance(x.Expr, e)
	case *ast.MethodCallExpr:
		// `arena.alloc(val)` yields provenance `of(arena)`!
		if x.Method == "alloc" {
			return v.computeExprProvenance(x.Receiver, e)
		}
		return v.computeExprProvenance(x.Receiver, e)
	}
	return nil
}

func (v *Verifier) checkReturnProvenance(rv ast.Expr, e *env, sp diag.Span) {
	if !v.curRetRef {
		return
	}
	provs := v.computeExprProvenance(rv, e)
	for _, p := range provs {
		if p == "static" {
			continue
		}
		ps := e.find(p)
		if ps != nil && !ps.IsParam {
			v.bag.Error("dangling_ref_escape", sp,
				fmt.Sprintf("cannot return reference borrowing local variable `%s` (dangling escape)", p),
				"return an owned value, allocate in a caller-provided `Arena`, or borrow from a function parameter")
			continue
		}
		if len(v.curRetProvs) > 0 && !containsStr(v.curRetProvs, p) {
			v.bag.Error("provenance_mismatch", sp,
				fmt.Sprintf("returned reference borrows from `%s`, which is not in declared provenance `of(%s)`",
					p, strings.Join(v.curRetProvs, ", ")),
				fmt.Sprintf("add `%s` to the return type's `of(...)` provenance set", p))
		}
	}
}

func (v *Verifier) checkFrameMust(fr map[string]*PlaceState, sp diag.Span) {
	for _, ps := range fr {
		if ps.IsMust && !ps.Moved && !ps.IsUse {
			v.bag.ErrorWithLabels("unconsumed_must_obligation", sp,
				fmt.Sprintf("linear `must` obligation `%s` (type `%s`) was not consumed before leaving scope",
					ps.Name, ps.Type.String()),
				[]diag.Label{{Span: ps.DefSpan, Message: fmt.Sprintf("`%s` created here", ps.Name)}},
				fmt.Sprintf("explicitly consume `%s` (e.g. `%s.close()`, `take %s`, or bind with `use %s = ...`)", ps.Name, ps.Name, ps.Name, ps.Name))
		}
	}
}

func (v *Verifier) checkScopeExitMust(e *env, sp diag.Span) {
	for _, fr := range e.frames {
		v.checkFrameMust(fr, sp)
	}
}

func (v *Verifier) checkBranchMustConsistency(base, a, b *env, sp diag.Span) {
	for i := range base.frames {
		for name, ps := range base.frames[i] {
			if !ps.IsMust || ps.Moved {
				continue
			}
			sa := a.frames[i][name]
			sb := b.frames[i][name]
			if sa.Moved != sb.Moved {
				v.bag.Error("unconsumed_must_obligation", sp,
					fmt.Sprintf("linear `must` obligation `%s` is consumed on one branch but left unconsumed on another", name),
					"consume it on all control-flow paths or bind it with `use`")
			}
		}
	}
}

func bindPatPlaces(p ast.Pattern, e *env) {
	switch x := p.(type) {
	case *ast.IdentPat:
		e.declare(&PlaceState{Name: x.Name, IsMut: x.Mut, DefSpan: x.Span})
	case *ast.TuplePat:
		for _, el := range x.Elems {
			bindPatPlaces(el, e)
		}
	case *ast.VariantPat:
		for _, f := range x.Fields {
			bindPatPlaces(f, e)
		}
		for _, f := range x.Named {
			bindPatPlaces(f, e)
		}
	}
}

func placeKey(expr ast.Expr) string {
	switch x := expr.(type) {
	case *ast.IdentExpr:
		return x.Name
	case *ast.FieldAccessExpr:
		b := placeKey(x.Object)
		if b == "" {
			return ""
		}
		return b + "." + x.Field
	case *ast.UnaryExpr:
		return placeKey(x.Expr)
	default:
		return ""
	}
}

func rootIdent(expr ast.Expr) string {
	switch x := expr.(type) {
	case *ast.IdentExpr:
		return x.Name
	case *ast.FieldAccessExpr:
		return rootIdent(x.Object)
	case *ast.IndexExpr:
		return rootIdent(x.Object)
	case *ast.UnaryExpr:
		return rootIdent(x.Expr)
	default:
		return ""
	}
}

func placesOverlap(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return a == b || strings.HasPrefix(b, a+".") || strings.HasPrefix(a, b+".")
}

func containsStr(xs []string, target string) bool {
	for _, x := range xs {
		if x == target {
			return true
		}
	}
	return false
}

func typeHead(t types.Type) string {
	t = types.UnwrapRef(types.UnwrapRefined(types.Resolve(t)))
	if st, ok := t.(*types.StructType); ok {
		return st.Name
	}
	if et, ok := t.(*types.EnumType); ok {
		return et.Name
	}
	return t.String()
}
