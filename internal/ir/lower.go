package ir

import (
	"fmt"
	"ichor/internal/ast"
	"ichor/internal/checker"
	"ichor/internal/lexer"
	"ichor/internal/octagon"
	"ichor/internal/types"
)

// Lower converts a typechecked, Octagon-verified Ichor program into optimized SSA IIR
// with proof certificates attached to every proved index, division, and arithmetic op.
func Lower(chk *checker.Result, proofs *octagon.ProofTable) *Module {
	l := &lowerer{
		chk:    chk,
		proofs: proofs,
		mod:    &Module{},
	}
	for _, mk := range chk.Program.Order {
		f := chk.Program.Modules[mk].File
		for _, it := range f.Items {
			switch d := it.(type) {
			case *ast.FnDecl:
				if d.Body != nil || d.ExprBody != nil {
					fn := l.lowerFn(d, d.Name)
					l.mod.Funcs = append(l.mod.Funcs, fn)
					l.mod.TotalBounds += fn.BoundsElided
					l.mod.TotalDiv += fn.DivElided
					l.mod.TotalOverflow += fn.OverflowElided
					l.mod.TotalTailCalls += fn.TailCalls
				}
			case *ast.ImplDecl:
				tname := ""
				if nt, ok := d.Target.(*ast.NamedType); ok && len(nt.Path) > 0 {
					tname = nt.Path[len(nt.Path)-1]
				}
				for _, m := range d.Methods {
					if m.Body != nil || m.ExprBody != nil {
						fn := l.lowerFn(m, tname+"__"+m.Name)
						l.mod.Funcs = append(l.mod.Funcs, fn)
						l.mod.TotalBounds += fn.BoundsElided
						l.mod.TotalDiv += fn.DivElided
						l.mod.TotalOverflow += fn.OverflowElided
						l.mod.TotalTailCalls += fn.TailCalls
					}
				}
			}
		}
	}
	Optimize(l.mod)
	return l.mod
}

type lowerer struct {
	chk    *checker.Result
	proofs *octagon.ProofTable
	mod    *Module

	fn      *Func
	curBlk  *Block
	nextVal ValueID
	nextBlk int
	locals  map[string]ValueID
}

func (l *lowerer) newBlock(prefix string) *Block {
	l.nextBlk++
	b := &Block{
		Label: fmt.Sprintf("%s_%d", prefix, l.nextBlk),
		Term:  Terminator{Kind: TermRet, Val: -1, Cond: -1},
	}
	l.fn.Blocks = append(l.fn.Blocks, b)
	return b
}

func (l *lowerer) emit(ins *Instr) ValueID {
	l.nextVal++
	ins.ID = l.nextVal
	l.curBlk.Instrs = append(l.curBlk.Instrs, ins)
	return ins.ID
}

func (l *lowerer) lowerFn(d *ast.FnDecl, name string) *Func {
	l.fn = &Func{
		Name:       name,
		RetType:    types.Unit,
		IsExported: d.Vis == ast.VisPub || name == "main",
	}
	l.nextVal = 0
	l.nextBlk = 0
	l.locals = map[string]ValueID{}
	entry := &Block{Label: "entry", Term: Terminator{Kind: TermRet, Val: -1, Cond: -1}}
	l.fn.Blocks = append(l.fn.Blocks, entry)
	l.curBlk = entry

	for _, pr := range d.Params {
		l.fn.Params = append(l.fn.Params, Param{Name: pr.Name, Type: types.I64})
		slot := l.emit(&Instr{Op: OpAlloca, SymName: pr.Name, Type: types.I64})
		l.locals[pr.Name] = slot
	}

	if d.ExprBody != nil {
		v := l.lowerExpr(d.ExprBody)
		l.curBlk.Term = Terminator{Kind: TermRet, Val: v, Cond: -1}
	} else if d.Body != nil {
		v := l.lowerBlock(d.Body)
		if l.curBlk.Term.Kind == TermRet && l.curBlk.Term.Val == -1 {
			l.curBlk.Term = Terminator{Kind: TermRet, Val: v, Cond: -1}
		}
	}
	return l.fn
}

func (l *lowerer) lowerBlock(b *ast.BlockExpr) ValueID {
	for _, s := range b.Stmts {
		l.lowerStmt(s)
	}
	if b.Tail != nil {
		return l.lowerExpr(b.Tail)
	}
	return -1
}

func (l *lowerer) lowerStmt(s ast.Stmt) {
	switch x := s.(type) {
	case *ast.LetStmt:
		v := ValueID(-1)
		if x.Value != nil {
			v = l.lowerExpr(x.Value)
		}
		if idp, ok := x.Pat.(*ast.IdentPat); ok {
			slot := l.emit(&Instr{Op: OpAlloca, SymName: idp.Name, Type: l.chk.ExprTypes[x.Value]})
			l.locals[idp.Name] = slot
			if v >= 0 {
				l.emit(&Instr{Op: OpStore, Args: []ValueID{slot, v}})
			}
		}
	case *ast.ExprStmt:
		l.lowerExpr(x.Expr)
	case *ast.AssertStmt:
		c := l.lowerExpr(x.Cond)
		l.emit(&Instr{Op: OpCall, SymName: "__ichor_assert", Args: []ValueID{c}})
	case *ast.CheckStmt:
		c := l.lowerExpr(x.Cond)
		okBlk := l.newBlock("check_ok")
		failBlk := l.newBlock("check_fail")
		l.curBlk.Term = Terminator{Kind: TermBranch, Cond: c, Target: okBlk.Label, ElseTgt: failBlk.Label, Val: -1}
		l.curBlk = failBlk
		l.lowerExpr(x.Else)
		l.curBlk = okBlk
	}
}

func (l *lowerer) lowerExpr(e ast.Expr) ValueID {
	if e == nil {
		return -1
	}
	ty := l.chk.ExprTypes[e]
	switch x := e.(type) {
	case *ast.IntLitExpr:
		return l.emit(&Instr{Op: OpConstInt, IntVal: x.Value, Type: ty})
	case *ast.FloatLitExpr:
		return l.emit(&Instr{Op: OpConstFloat, FloatVal: x.Value, Type: ty})
	case *ast.DurationLitExpr:
		return l.emit(&Instr{Op: OpConstInt, IntVal: x.Nanos, Type: types.Duration})
	case *ast.BoolLitExpr:
		return l.emit(&Instr{Op: OpConstBool, BoolVal: x.Value, Type: types.Bool})
	case *ast.StrLitExpr:
		return l.emit(&Instr{Op: OpConstStr, StrVal: x.Value, Type: types.Str})
	case *ast.IdentExpr:
		if slot, ok := l.locals[x.Name]; ok {
			return l.emit(&Instr{Op: OpLoad, Args: []ValueID{slot}, SymName: x.Name, Type: ty})
		}
		return l.emit(&Instr{Op: OpConstInt, IntVal: 0, SymName: x.Name, Type: ty})
	case *ast.UnaryExpr:
		v := l.lowerExpr(x.Expr)
		op := OpNeg
		if x.Op == lexer.Bang {
			op = OpNot
		}
		return l.emit(&Instr{Op: op, Args: []ValueID{v}, Type: ty})
	case *ast.BinaryExpr:
		lv := l.lowerExpr(x.Left)
		rv := l.lowerExpr(x.Right)
		op := mapBinOp(x.Op)
		var pf ProofFlags
		if l.proofs != nil {
			if _, ok := l.proofs.DivNonZero[x]; ok {
				pf.DivNonZeroProved = true
				l.fn.DivElided++
			}
			if _, ok := l.proofs.NoOverflow[x]; ok {
				pf.NoOverflowProved = true
				l.fn.OverflowElided++
			}
		}
		return l.emit(&Instr{Op: op, Args: []ValueID{lv, rv}, Type: ty, Proofs: pf})
	case *ast.AssignExpr:
		rv := l.lowerExpr(x.Value)
		if id, ok := x.Target.(*ast.IdentExpr); ok {
			if slot, ok2 := l.locals[id.Name]; ok2 {
				val := rv
				if x.Op != lexer.Eq {
					cur := l.emit(&Instr{Op: OpLoad, Args: []ValueID{slot}, Type: ty})
					val = l.emit(&Instr{Op: mapCompoundOp(x.Op), Args: []ValueID{cur, rv}, Type: ty})
				}
				l.emit(&Instr{Op: OpStore, Args: []ValueID{slot, val}})
				return val
			}
		}
		return rv
	case *ast.IndexExpr:
		ov := l.lowerExpr(x.Object)
		iv := l.lowerExpr(x.Index)
		var pf ProofFlags
		if l.proofs != nil {
			if _, ok := l.proofs.Bounds[x]; ok {
				pf.BoundsProved = true
				l.fn.BoundsElided++
			}
		}
		return l.emit(&Instr{Op: OpIndexGet, Args: []ValueID{ov, iv}, Type: ty, Proofs: pf})
	case *ast.CallExpr:
		cname := ""
		if id, ok := x.Callee.(*ast.IdentExpr); ok {
			cname = id.Name
		}
		args := make([]ValueID, 0, len(x.Args))
		for _, a := range x.Args {
			args = append(args, l.lowerExpr(a.Val))
		}
		return l.emit(&Instr{Op: OpCall, SymName: cname, Args: args, Type: ty})
	case *ast.MethodCallExpr:
		rv := l.lowerExpr(x.Receiver)
		args := []ValueID{rv}
		for _, a := range x.Args {
			args = append(args, l.lowerExpr(a.Val))
		}
		return l.emit(&Instr{Op: OpMethodCall, SymName: x.Method, Args: args, Type: ty})
	case *ast.FieldAccessExpr:
		ov := l.lowerExpr(x.Object)
		return l.emit(&Instr{Op: OpFieldGet, SymName: x.Field, Args: []ValueID{ov}, Type: ty})
	case *ast.ReturnExpr:
		v := ValueID(-1)
		if x.Value != nil {
			v = l.lowerExpr(x.Value)
		}
		l.curBlk.Term = Terminator{Kind: TermRet, Val: v, Cond: -1}
		dead := l.newBlock("after_ret")
		l.curBlk = dead
		return v
	case *ast.BecomeExpr:
		l.fn.TailCalls++
		if call, ok := x.Call.(*ast.CallExpr); ok {
			cname := ""
			if id, ok2 := call.Callee.(*ast.IdentExpr); ok2 {
				cname = id.Name
			}
			args := make([]ValueID, 0, len(call.Args))
			for _, a := range call.Args {
				args = append(args, l.lowerExpr(a.Val))
			}
			l.curBlk.Term = Terminator{Kind: TermTailCall, Callee: cname, CallArgs: args, Val: -1, Cond: -1}
			dead := l.newBlock("after_become")
			l.curBlk = dead
		}
		return -1
	case *ast.IfExpr:
		cond := l.lowerExpr(x.Cond)
		thenBlk := l.newBlock("if_then")
		elseBlk := l.newBlock("if_else")
		joinBlk := l.newBlock("if_join")
		l.curBlk.Term = Terminator{Kind: TermBranch, Cond: cond, Target: thenBlk.Label, ElseTgt: elseBlk.Label, Val: -1}
		l.curBlk = thenBlk
		tv := l.lowerBlock(x.Then)
		if l.curBlk.Term.Kind == TermRet && l.curBlk.Term.Val == -1 {
			l.curBlk.Term = Terminator{Kind: TermJump, Target: joinBlk.Label, Val: -1, Cond: -1}
		}
		l.curBlk = elseBlk
		if x.Else != nil {
			l.lowerExpr(x.Else)
		}
		if l.curBlk.Term.Kind == TermRet && l.curBlk.Term.Val == -1 {
			l.curBlk.Term = Terminator{Kind: TermJump, Target: joinBlk.Label, Val: -1, Cond: -1}
		}
		l.curBlk = joinBlk
		return tv
	case *ast.WhileExpr:
		condBlk := l.newBlock("while_cond")
		bodyBlk := l.newBlock("while_body")
		exitBlk := l.newBlock("while_exit")
		l.curBlk.Term = Terminator{Kind: TermJump, Target: condBlk.Label, Val: -1, Cond: -1}
		l.curBlk = condBlk
		c := l.lowerExpr(x.Cond)
		l.curBlk.Term = Terminator{Kind: TermBranch, Cond: c, Target: bodyBlk.Label, ElseTgt: exitBlk.Label, Val: -1}
		l.curBlk = bodyBlk
		l.lowerBlock(x.Body)
		if l.curBlk.Term.Kind == TermRet && l.curBlk.Term.Val == -1 {
			l.curBlk.Term = Terminator{Kind: TermJump, Target: condBlk.Label, Val: -1, Cond: -1}
		}
		l.curBlk = exitBlk
		return -1
	case *ast.BlockExpr:
		return l.lowerBlock(x)
	}
	return l.emit(&Instr{Op: OpConstInt, IntVal: 0, Type: ty})
}

func mapBinOp(k lexer.Kind) OpKind {
	switch k {
	case lexer.Plus:
		return OpAdd
	case lexer.Minus:
		return OpSub
	case lexer.Star:
		return OpMul
	case lexer.Slash:
		return OpDiv
	case lexer.Percent:
		return OpMod
	case lexer.Amp:
		return OpBitAnd
	case lexer.Pipe:
		return OpBitOr
	case lexer.Caret:
		return OpBitXor
	case lexer.Shl:
		return OpShl
	case lexer.Shr:
		return OpShr
	case lexer.EqEq:
		return OpEq
	case lexer.BangEq:
		return OpNe
	case lexer.Lt:
		return OpLt
	case lexer.LtEq:
		return OpLe
	case lexer.Gt:
		return OpGt
	case lexer.GtEq:
		return OpGe
	default:
		return OpAdd
	}
}

func mapCompoundOp(k lexer.Kind) OpKind {
	switch k {
	case lexer.PlusEq:
		return OpAdd
	case lexer.MinusEq:
		return OpSub
	case lexer.StarEq:
		return OpMul
	case lexer.SlashEq:
		return OpDiv
	case lexer.PercentEq:
		return OpMod
	default:
		return OpAdd
	}
}
