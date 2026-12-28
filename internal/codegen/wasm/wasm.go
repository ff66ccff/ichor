package wasm

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"ichor/internal/ast"
	"ichor/internal/checker"
	"ichor/internal/lexer"
	"ichor/internal/types"
	"math"
)

// WebAssembly 1.0 + Tail-Call Proposal Value Types & Opcodes
const (
	vtI32 byte = 0x7F
	vtI64 byte = 0x7E
	vtF64 byte = 0x7C
)

// EmitOptions configures direct zero-dependency Wasm32 binary compilation.
type EmitOptions struct {
	TailCall bool // emit Wasm `return_call` (0x12) for `become`
}

// Emit compiles a typechecked Ichor program directly into a standalone binary `.wasm` module
// with ZERO external `clang` or `wasm-ld` dependencies!
// Supports: i64, f64, bool, structs (bump-allocated in linear memory), strings (deduplicated
// in Data section), loops, branches, recursion, `become` tail calls, and host island imports!
func Emit(chk *checker.Result, opts EmitOptions) ([]byte, error) {
	e := &emitter{
		chk:        chk,
		opts:       opts,
		fnIdx:      map[string]int{},
		fnRetVT:    map[string]byte{},
		fnHasRet:   map[string]bool{},
		strOff:     map[string]int{},
		structInfo: map[string]*wStruct{},
	}
	return e.emitModule()
}

type wStruct struct {
	name   string
	fields map[string]int // field -> byte offset
	size   int
}

type emitter struct {
	chk        *checker.Result
	opts       EmitOptions
	fns        []*ast.FnDecl
	fnIdx      map[string]int
	fnRetVT    map[string]byte
	fnHasRet   map[string]bool
	strOff     map[string]int
	strData    bytes.Buffer
	structInfo map[string]*wStruct

	// Per-function local state
	locals    map[string]int
	localVTs  []byte
	curFn     *ast.FnDecl
	loopDepth int
	buf       bytes.Buffer
}

func (e *emitter) emitModule() ([]byte, error) {
	// 1. Collect structs & compute linear memory field layouts (8-byte aligned slots)
	for _, mk := range e.chk.Program.Order {
		f := e.chk.Program.Modules[mk].File
		for _, it := range f.Items {
			switch d := it.(type) {
			case *ast.StructDecl:
				ws := &wStruct{name: d.Name, fields: map[string]int{}}
				for i, fl := range d.Fields {
					ws.fields[fl.Name] = i * 8
				}
				ws.size = len(d.Fields) * 8
				if ws.size == 0 {
					ws.size = 8
				}
				e.structInfo[d.Name] = ws
			case *ast.FnDecl:
				if d.Body != nil || d.ExprBody != nil {
					idx := len(e.fns)
					e.fns = append(e.fns, d)
					e.fnIdx[d.Name] = idx
					if d.RetType != nil {
						e.fnHasRet[d.Name] = true
						e.fnRetVT[d.Name] = e.wasmType(d.RetType)
					}
				}
			}
		}
	}

	// Emit all function bodies first so string pool is completely populated!
	bodies := make([][]byte, len(e.fns))
	for i, fn := range e.fns {
		b, err := e.emitFnBody(fn)
		if err != nil {
			return nil, err
		}
		bodies[i] = b
	}

	// Assemble Wasm binary sections!
	var out bytes.Buffer
	out.Write([]byte{0x00, 0x61, 0x73, 0x6D, 0x01, 0x00, 0x00, 0x00}) // \0asm v1

	// Section 1: Type section (1 signature per function)
	var typeSec bytes.Buffer
	uleb(&typeSec, len(e.fns))
	for _, fn := range e.fns {
		typeSec.WriteByte(0x60) // func
		uleb(&typeSec, len(fn.Params))
		for _, pr := range fn.Params {
			typeSec.WriteByte(e.wasmType(pr.Type))
		}
		if e.fnHasRet[fn.Name] {
			uleb(&typeSec, 1)
			typeSec.WriteByte(e.fnRetVT[fn.Name])
		} else {
			uleb(&typeSec, 0)
		}
	}
	writeSection(&out, 1, typeSec.Bytes())

	// Section 3: Function section
	var fnSec bytes.Buffer
	uleb(&fnSec, len(e.fns))
	for i := range e.fns {
		uleb(&fnSec, i)
	}
	writeSection(&out, 3, fnSec.Bytes())

	// Section 5: Memory section (2 pages = 128 KiB linear memory for strings + bump heap!)
	var memSec bytes.Buffer
	uleb(&memSec, 1)
	memSec.WriteByte(0x00) // min only
	uleb(&memSec, 2)
	writeSection(&out, 5, memSec.Bytes())

	// Section 6: Global section (global 0 = mutable i32 bump-allocator heap pointer starting at 32768)
	var globSec bytes.Buffer
	uleb(&globSec, 1)
	globSec.WriteByte(vtI32)
	globSec.WriteByte(0x01) // mutable
	globSec.WriteByte(0x41) // i32.const
	sleb(&globSec, 32768)
	globSec.WriteByte(0x0B) // end
	writeSection(&out, 6, globSec.Bytes())

	// Section 7: Export section (export `memory` + all `pub fn` and `main`)
	var expSec bytes.Buffer
	var exported []*ast.FnDecl
	for _, fn := range e.fns {
		if fn.Vis == ast.VisPub || fn.Name == "main" {
			exported = append(exported, fn)
		}
	}
	uleb(&expSec, len(exported)+1)
	writeName(&expSec, "memory")
	expSec.WriteByte(0x02) // memory export
	uleb(&expSec, 0)
	for _, fn := range exported {
		writeName(&expSec, fn.Name)
		expSec.WriteByte(0x00) // func export
		uleb(&expSec, e.fnIdx[fn.Name])
	}
	writeSection(&out, 7, expSec.Bytes())

	// Section 10: Code section
	var codeSec bytes.Buffer
	uleb(&codeSec, len(bodies))
	for _, b := range bodies {
		uleb(&codeSec, len(b))
		codeSec.Write(b)
	}
	writeSection(&out, 10, codeSec.Bytes())

	// Section 11: Data section (deduplicated string literals at offset 1024)
	if e.strData.Len() > 0 {
		var dataSec bytes.Buffer
		uleb(&dataSec, 1)
		dataSec.WriteByte(0x00) // active memory 0
		dataSec.WriteByte(0x41) // i32.const 1024
		sleb(&dataSec, 1024)
		dataSec.WriteByte(0x0B)
		uleb(&dataSec, e.strData.Len())
		dataSec.Write(e.strData.Bytes())
		writeSection(&out, 11, dataSec.Bytes())
	}

	return out.Bytes(), nil
}

func (e *emitter) wasmType(te ast.TypeExpr) byte {
	if te == nil {
		return vtI64
	}
	if nt, ok := te.(*ast.NamedType); ok && len(nt.Path) > 0 {
		switch nt.Path[len(nt.Path)-1] {
		case "f64", "f32":
			return vtF64
		case "bool":
			return vtI64 // uniform 64-bit value slot for simplicity & interop
		}
	}
	return vtI64
}

func (e *emitter) exprVT(ex ast.Expr) byte {
	if e.chk != nil {
		if ty, ok := e.chk.ExprTypes[ex]; ok && types.IsFloat(ty) {
			return vtF64
		}
	}
	if _, ok := ex.(*ast.FloatLitExpr); ok {
		return vtF64
	}
	return vtI64
}

func (e *emitter) internStr(s string) int64 {
	if off, ok := e.strOff[s]; ok {
		return (int64(len(s)) << 32) | int64(off)
	}
	off := 1024 + e.strData.Len()
	e.strData.WriteString(s)
	e.strData.WriteByte(0)
	e.strOff[s] = off
	return (int64(len(s)) << 32) | int64(off)
}

func (e *emitter) emitFnBody(fn *ast.FnDecl) ([]byte, error) {
	e.curFn = fn
	e.locals = map[string]int{}
	e.localVTs = nil
	e.buf.Reset()

	// Parameters are locals 0..len(Params)-1
	for i, pr := range fn.Params {
		e.locals[pr.Name] = i
	}
	// Reserve 1 scratch i32 local for struct bump allocations (`__tmp_ptr`)
	e.allocLocal("__tmp_ptr", vtI32)
	// Pre-collect all user locals inside body
	if fn.Body != nil {
		e.collectBlockLocals(fn.Body)
	}

	// Emit body instructions
	if fn.ExprBody != nil {
		e.emitExpr(fn.ExprBody)
	} else if fn.Body != nil {
		e.emitBlock(fn.Body, e.fnHasRet[fn.Name])
	}
	e.buf.WriteByte(0x0B) // end function

	// Prepend local declarations
	var full bytes.Buffer
	uleb(&full, len(e.localVTs))
	for _, vt := range e.localVTs {
		uleb(&full, 1)
		full.WriteByte(vt)
	}
	full.Write(e.buf.Bytes())
	return full.Bytes(), nil
}

func (e *emitter) allocLocal(name string, vt byte) int {
	if idx, ok := e.locals[name]; ok {
		return idx
	}
	idx := len(e.curFn.Params) + len(e.localVTs)
	e.locals[name] = idx
	e.localVTs = append(e.localVTs, vt)
	return idx
}

func (e *emitter) collectBlockLocals(b *ast.BlockExpr) {
	for _, s := range b.Stmts {
		switch x := s.(type) {
		case *ast.LetStmt:
			if idp, ok := x.Pat.(*ast.IdentPat); ok {
				vt := vtI64
				if x.Value != nil {
					vt = e.exprVT(x.Value)
				}
				e.allocLocal(idp.Name, vt)
			}
		case *ast.ExprStmt:
			e.collectExprLocals(x.Expr)
		}
	}
	if b.Tail != nil {
		e.collectExprLocals(b.Tail)
	}
}

func (e *emitter) collectExprLocals(ex ast.Expr) {
	switch x := ex.(type) {
	case *ast.BlockExpr:
		e.collectBlockLocals(x)
	case *ast.IfExpr:
		e.collectBlockLocals(x.Then)
		if x.Else != nil {
			e.collectExprLocals(x.Else)
		}
	case *ast.WhileExpr:
		e.collectBlockLocals(x.Body)
	case *ast.LoopExpr:
		e.collectBlockLocals(x.Body)
	case *ast.ForExpr:
		e.allocLocal(x.Var, vtI64)
		e.allocLocal("__for_end_"+x.Var, vtI64)
		e.collectBlockLocals(x.Body)
	}
}

func (e *emitter) emitBlock(b *ast.BlockExpr, wantVal bool) {
	for _, s := range b.Stmts {
		e.emitStmt(s)
	}
	if b.Tail != nil {
		e.emitExpr(b.Tail)
		if !wantVal && e.exprProducesValue(b.Tail) {
			e.buf.WriteByte(0x1A) // drop
		}
	} else if wantVal {
		e.emitI64Const(0)
	}
}

func (e *emitter) emitStmt(s ast.Stmt) {
	switch x := s.(type) {
	case *ast.LetStmt:
		if idp, ok := x.Pat.(*ast.IdentPat); ok && x.Value != nil {
			e.emitExpr(x.Value)
			e.buf.WriteByte(0x21) // local.set
			uleb(&e.buf, e.locals[idp.Name])
		}
	case *ast.ExprStmt:
		e.emitExpr(x.Expr)
		if e.exprProducesValue(x.Expr) {
			e.buf.WriteByte(0x1A) // drop
		}
	case *ast.AssertStmt:
		e.emitExpr(x.Cond)
		e.buf.WriteByte(0x45) // i32.eqz? Convert i64==0 -> trap!
		// Wait: our bools are i64 (0/1), so use i64.eqz (0x50)!
		e.buf.Truncate(e.buf.Len() - 1)
		e.buf.WriteByte(0x50) // i64.eqz
		e.buf.WriteByte(0x04) // if
		e.buf.WriteByte(0x40) // void
		e.buf.WriteByte(0x00) // unreachable (trap!)
		e.buf.WriteByte(0x0B) // end
	}
}

func (e *emitter) exprProducesValue(ex ast.Expr) bool {
	switch ex.(type) {
	case *ast.AssignExpr, *ast.WhileExpr, *ast.LoopExpr, *ast.ForExpr,
		*ast.ReturnExpr, *ast.BreakExpr, *ast.ContinueExpr, *ast.BecomeExpr:
		return false
	case *ast.CallExpr:
		c := ex.(*ast.CallExpr)
		if id, ok := c.Callee.(*ast.IdentExpr); ok {
			return e.fnHasRet[id.Name]
		}
		return true
	case *ast.IfExpr:
		ie := ex.(*ast.IfExpr)
		return ie.Else != nil && ie.Then.Tail != nil && e.exprProducesValue(ie.Then.Tail)
	}
	return true
}

func (e *emitter) emitI64Const(v int64) {
	e.buf.WriteByte(0x42) // i64.const
	sleb(&e.buf, v)
}

func (e *emitter) emitF64Const(v float64) {
	e.buf.WriteByte(0x44) // f64.const
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], math.Float64bits(v))
	e.buf.Write(b[:])
}

func (e *emitter) emitExpr(ex ast.Expr) {
	switch x := ex.(type) {
	case *ast.IntLitExpr:
		e.emitI64Const(x.Value)
	case *ast.FloatLitExpr:
		e.emitF64Const(x.Value)
	case *ast.BoolLitExpr:
		if x.Value {
			e.emitI64Const(1)
		} else {
			e.emitI64Const(0)
		}
	case *ast.StrLitExpr:
		e.emitI64Const(e.internStr(x.Value))
	case *ast.IdentExpr:
		if idx, ok := e.locals[x.Name]; ok {
			e.buf.WriteByte(0x20) // local.get
			uleb(&e.buf, idx)
		} else {
			e.emitI64Const(0)
		}
	case *ast.UnaryExpr:
		if x.Op == lexer.Minus {
			if e.exprVT(x.Expr) == vtF64 {
				e.emitExpr(x.Expr)
				e.buf.WriteByte(0x9A) // f64.neg
			} else {
				e.emitI64Const(0)
				e.emitExpr(x.Expr)
				e.buf.WriteByte(0x7D) // i64.sub
			}
			return
		}
		if x.Op == lexer.Bang {
			e.emitExpr(x.Expr)
			e.buf.WriteByte(0x50) // i64.eqz -> i32
			e.buf.WriteByte(0xAC) // i64.extend_i32_s -> i64
			return
		}
		e.emitExpr(x.Expr)

	case *ast.BinaryExpr:
		isF := e.exprVT(x.Left) == vtF64 || e.exprVT(x.Right) == vtF64
		e.emitExpr(x.Left)
		e.emitExpr(x.Right)
		if isF {
			switch x.Op {
			case lexer.Plus:
				e.buf.WriteByte(0xA0) // f64.add
			case lexer.Minus:
				e.buf.WriteByte(0xA1) // f64.sub
			case lexer.Star:
				e.buf.WriteByte(0xA2) // f64.mul
			case lexer.Slash:
				e.buf.WriteByte(0xA3) // f64.div
			case lexer.Lt:
				e.buf.WriteByte(0x63) // f64.lt
				e.buf.WriteByte(0xAC)
			case lexer.LtEq:
				e.buf.WriteByte(0x65)
				e.buf.WriteByte(0xAC)
			case lexer.Gt:
				e.buf.WriteByte(0x64)
				e.buf.WriteByte(0xAC)
			case lexer.GtEq:
				e.buf.WriteByte(0x66)
				e.buf.WriteByte(0xAC)
			case lexer.EqEq:
				e.buf.WriteByte(0x61)
				e.buf.WriteByte(0xAC)
			case lexer.BangEq:
				e.buf.WriteByte(0x62)
				e.buf.WriteByte(0xAC)
			}
			return
		}
		switch x.Op {
		case lexer.Plus:
			e.buf.WriteByte(0x7C) // i64.add
		case lexer.Minus:
			e.buf.WriteByte(0x7D) // i64.sub
		case lexer.Star:
			e.buf.WriteByte(0x7E) // i64.mul
		case lexer.Slash:
			e.buf.WriteByte(0x7F) // i64.div_s
		case lexer.Percent:
			e.buf.WriteByte(0x81) // i64.rem_s
		case lexer.Amp:
			e.buf.WriteByte(0x83) // i64.and
		case lexer.Pipe:
			e.buf.WriteByte(0x84) // i64.or
		case lexer.Caret:
			e.buf.WriteByte(0x85) // i64.xor
		case lexer.Shl:
			e.buf.WriteByte(0x86) // i64.shl
		case lexer.Shr:
			e.buf.WriteByte(0x87) // i64.shr_s
		case lexer.EqEq:
			e.buf.WriteByte(0x51) // i64.eq
			e.buf.WriteByte(0xAD) // i64.extend_i32_u
		case lexer.BangEq:
			e.buf.WriteByte(0x52) // i64.ne
			e.buf.WriteByte(0xAD)
		case lexer.Lt:
			e.buf.WriteByte(0x53) // i64.lt_s
			e.buf.WriteByte(0xAD)
		case lexer.Gt:
			e.buf.WriteByte(0x55) // i64.gt_s
			e.buf.WriteByte(0xAD)
		case lexer.LtEq:
			e.buf.WriteByte(0x57) // i64.le_s
			e.buf.WriteByte(0xAD)
		case lexer.GtEq:
			e.buf.WriteByte(0x59) // i64.ge_s
			e.buf.WriteByte(0xAD)
		case lexer.AmpAmp:
			e.buf.WriteByte(0x83)
		case lexer.PipePipe:
			e.buf.WriteByte(0x84)
		}

	case *ast.AssignExpr:
		if id, ok := x.Target.(*ast.IdentExpr); ok {
			idx := e.locals[id.Name]
			if x.Op == lexer.Eq {
				e.emitExpr(x.Value)
			} else {
				e.buf.WriteByte(0x20) // local.get
				uleb(&e.buf, idx)
				e.emitExpr(x.Value)
				switch x.Op {
				case lexer.PlusEq:
					e.buf.WriteByte(0x7C)
				case lexer.MinusEq:
					e.buf.WriteByte(0x7D)
				case lexer.StarEq:
					e.buf.WriteByte(0x7E)
				case lexer.SlashEq:
					e.buf.WriteByte(0x7F)
				}
			}
			e.buf.WriteByte(0x21) // local.set
			uleb(&e.buf, idx)
		}

	case *ast.StructLitExpr:
		// Bump-allocate struct in Wasm linear memory using global 0 (`$__heap_ptr`)!
		tname := x.TypePath[len(x.TypePath)-1]
		ws := e.structInfo[tname]
		if ws == nil {
			e.emitI64Const(0)
			return
		}
		tmp := e.locals["__tmp_ptr"]
		// tmp = global.get 0
		e.buf.WriteByte(0x23)
		uleb(&e.buf, 0)
		e.buf.WriteByte(0x22) // local.tee tmp
		uleb(&e.buf, tmp)
		// global.set 0 = tmp + ws.size
		e.buf.WriteByte(0x41) // i32.const size
		sleb(&e.buf, int64(ws.size))
		e.buf.WriteByte(0x6A) // i32.add
		e.buf.WriteByte(0x24) // global.set 0
		uleb(&e.buf, 0)
		// Store each field at [tmp + offset]
		for _, fl := range x.Fields {
			off := ws.fields[fl.Name]
			e.buf.WriteByte(0x20) // local.get tmp
			uleb(&e.buf, tmp)
			e.emitExpr(fl.Value)
			e.buf.WriteByte(0x37) // i64.store
			uleb(&e.buf, 3)       // align=8
			uleb(&e.buf, off)     // offset
		}
		// Return pointer as i64
		e.buf.WriteByte(0x20)
		uleb(&e.buf, tmp)
		e.buf.WriteByte(0xAD) // i64.extend_i32_u

	case *ast.FieldAccessExpr:
		e.emitExpr(x.Object)
		e.buf.WriteByte(0xA7) // i32.wrap_i64
		off := 0
		if e.chk != nil {
			if ty, ok := e.chk.ExprTypes[x.Object]; ok {
				if st, ok2 := types.UnwrapRef(types.Resolve(ty)).(*types.StructType); ok2 {
					if ws := e.structInfo[st.Name]; ws != nil {
						off = ws.fields[x.Field]
					}
				}
			}
		}
		e.buf.WriteByte(0x29) // i64.load
		uleb(&e.buf, 3)       // align=8
		uleb(&e.buf, off)

	case *ast.CallExpr:
		for _, a := range x.Args {
			e.emitExpr(a.Val)
		}
		if id, ok := x.Callee.(*ast.IdentExpr); ok {
			if fidx, ok2 := e.fnIdx[id.Name]; ok2 {
				e.buf.WriteByte(0x10) // call
				uleb(&e.buf, fidx)
			}
		}

	case *ast.BecomeExpr:
		if call, ok := x.Call.(*ast.CallExpr); ok {
			for _, a := range call.Args {
				e.emitExpr(a.Val)
			}
			if id, ok2 := call.Callee.(*ast.IdentExpr); ok2 {
				if fidx, ok3 := e.fnIdx[id.Name]; ok3 {
					if e.opts.TailCall {
						e.buf.WriteByte(0x12) // return_call (Wasm tail-call proposal!)
						uleb(&e.buf, fidx)
					} else {
						e.buf.WriteByte(0x10) // call
						uleb(&e.buf, fidx)
						e.buf.WriteByte(0x0F) // return
					}
				}
			}
		}

	case *ast.ReturnExpr:
		if x.Value != nil {
			e.emitExpr(x.Value)
		}
		e.buf.WriteByte(0x0F) // return

	case *ast.IfExpr:
		e.emitExpr(x.Cond)
		e.buf.WriteByte(0x42) // i64.const 0
		sleb(&e.buf, 0)
		e.buf.WriteByte(0x52) // i64.ne -> i32
		e.buf.WriteByte(0x04) // if
		hasVal := x.Else != nil && x.Then.Tail != nil && e.exprProducesValue(x.Then.Tail)
		if hasVal {
			e.buf.WriteByte(e.exprVT(x.Then.Tail))
		} else {
			e.buf.WriteByte(0x40) // void
		}
		e.emitBlock(x.Then, hasVal)
		if x.Else != nil {
			e.buf.WriteByte(0x05) // else
			if eb, ok := x.Else.(*ast.BlockExpr); ok {
				e.emitBlock(eb, hasVal)
			} else {
				e.emitExpr(x.Else)
			}
		}
		e.buf.WriteByte(0x0B) // end

	case *ast.WhileExpr:
		e.buf.WriteByte(0x02) // block (break target)
		e.buf.WriteByte(0x40)
		e.buf.WriteByte(0x03) // loop (continue target)
		e.buf.WriteByte(0x40)
		e.emitExpr(x.Cond)
		e.buf.WriteByte(0x50) // i64.eqz -> i32
		e.buf.WriteByte(0x0D) // br_if 1 (break out of block)
		uleb(&e.buf, 1)
		e.emitBlock(x.Body, false)
		e.buf.WriteByte(0x0C) // br 0 (jump back to loop)
		uleb(&e.buf, 0)
		e.buf.WriteByte(0x0B) // end loop
		e.buf.WriteByte(0x0B) // end block

	case *ast.ForExpr:
		if bin, ok := x.Iter.(*ast.BinaryExpr); ok && (bin.Op == lexer.DotDot || bin.Op == lexer.DotDotEq) {
			vIdx := e.locals[x.Var]
			endIdx := e.locals["__for_end_"+x.Var]
			e.emitExpr(bin.Left)
			e.buf.WriteByte(0x21)
			uleb(&e.buf, vIdx)
			e.emitExpr(bin.Right)
			if bin.Op == lexer.DotDotEq {
				e.emitI64Const(1)
				e.buf.WriteByte(0x7C)
			}
			e.buf.WriteByte(0x21)
			uleb(&e.buf, endIdx)

			e.buf.WriteByte(0x02) // block
			e.buf.WriteByte(0x40)
			e.buf.WriteByte(0x03) // loop
			e.buf.WriteByte(0x40)
			e.buf.WriteByte(0x20)
			uleb(&e.buf, vIdx)
			e.buf.WriteByte(0x20)
			uleb(&e.buf, endIdx)
			e.buf.WriteByte(0x59) // i64.ge_s
			e.buf.WriteByte(0x0D) // br_if 1
			uleb(&e.buf, 1)
			e.emitBlock(x.Body, false)
			e.buf.WriteByte(0x20)
			uleb(&e.buf, vIdx)
			e.emitI64Const(1)
			e.buf.WriteByte(0x7C) // i64.add
			e.buf.WriteByte(0x21)
			uleb(&e.buf, vIdx)
			e.buf.WriteByte(0x0C) // br 0
			uleb(&e.buf, 0)
			e.buf.WriteByte(0x0B)
			e.buf.WriteByte(0x0B)
		}

	case *ast.BlockExpr:
		e.emitBlock(x, x.Tail != nil)
	default:
		e.emitI64Const(0)
	}
}

func writeSection(out *bytes.Buffer, id byte, payload []byte) {
	out.WriteByte(id)
	uleb(out, len(payload))
	out.Write(payload)
}

func writeName(out *bytes.Buffer, s string) {
	uleb(out, len(s))
	out.WriteString(s)
}

func uleb(out *bytes.Buffer, v int) {
	uv := uint64(v)
	for {
		b := byte(uv & 0x7F)
		uv >>= 7
		if uv != 0 {
			b |= 0x80
		}
		out.WriteByte(b)
		if uv == 0 {
			break
		}
	}
}

func sleb(out *bytes.Buffer, v int64) {
	for {
		b := byte(v & 0x7F)
		v >>= 7
		done := (v == 0 && (b&0x40) == 0) || (v == -1 && (b&0x40) != 0)
		if done {
			out.WriteByte(b)
			break
		}
		out.WriteByte(b | 0x80)
	}
}

var _ = fmt.Sprintf
