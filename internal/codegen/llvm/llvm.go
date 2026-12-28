package llvm

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"ichor/internal/ast"
	"ichor/internal/checker"
	"ichor/internal/lexer"
	"ichor/internal/octagon"
	"ichor/internal/types"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Stats summarizes Octagon DBM optimizations emitted directly into LLVM IR.
type Stats struct {
	BoundsElided   int
	DivElided      int
	OverflowElided int
	MustTailCalls  int
}

// Emit generates modern opaque-pointer LLVM IR (compatible with LLVM 17/18/19/20)
// with Octagon DBM bounds/div0/overflow check elision, inline Vec.push fast path,
// deterministic RAII scope drops, globals, short-circuit &&/||, break/continue,
// and `musttail call fastcc` tail calls!
func Emit(chk *checker.Result, proofs *octagon.ProofTable) (string, Stats) {
	e := &emitter{
		chk:        chk,
		proofs:     proofs,
		fnIsFastCC: map[string]bool{},
		fnRetTy:    map[string]string{},
		fnParamTy:  map[string][]string{},
		constInt:   map[string]int64{},
		constStr:   map[string]string{},
		globalTy:   map[string]string{},
		globalKind: map[string]string{},
		structOffs: map[string]map[string]int{},
		structSize: map[string]int{},
		strConsts:  map[string]string{},
	}
	ir := e.emitModule()
	return ir, e.stats
}

type loopTarget struct {
	condLbl string
	endLbl  string
}

type scopeOwned struct {
	name string
	addr string
	kind string
}

type emitter struct {
	chk        *checker.Result
	proofs     *octagon.ProofTable
	stats      Stats
	fnIsFastCC map[string]bool
	fnRetTy    map[string]string
	fnParamTy  map[string][]string
	constInt   map[string]int64
	constStr   map[string]string
	globalTy   map[string]string
	globalKind map[string]string
	globalDecl strings.Builder
	structOffs map[string]map[string]int
	structSize map[string]int
	strConsts  map[string]string
	strDecls   strings.Builder

	// Per-function state
	curFn       *ast.FnDecl
	curFastCC   bool
	curRetTy    string
	regN        int
	lblN        int
	allocas     strings.Builder
	body        strings.Builder
	locals      map[string]string
	localTy     map[string]string
	localKind   map[string]string
	loopStack   []loopTarget
	ownedScopes [][]scopeOwned
	terminated  bool
}

func (e *emitter) nextReg() string {
	e.regN++
	return fmt.Sprintf("%%r%d", e.regN)
}

func (e *emitter) nextLabel(prefix string) string {
	e.lblN++
	return fmt.Sprintf("%s_%d", prefix, e.lblN)
}

func (e *emitter) internStr(s string) (sym string, length int) {
	if ex, ok := e.strConsts[s]; ok {
		return ex, len(s)
	}
	sym = fmt.Sprintf("@.str.%d", len(e.strConsts))
	e.strConsts[s] = sym
	var esc strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 32 && c < 127 && c != '"' && c != '\\' {
			esc.WriteByte(c)
		} else {
			fmt.Fprintf(&esc, "\\%02X", c)
		}
	}
	esc.WriteString("\\00")
	fmt.Fprintf(&e.strDecls, "%s = private unnamed_addr constant [%d x i8] c\"%s\", align 1\n", sym, len(s)+1, esc.String())
	return sym, len(s)
}

func (e *emitter) llvmType(te ast.TypeExpr) string {
	if te == nil {
		return "void"
	}
	if nt, ok := te.(*ast.NamedType); ok && len(nt.Path) > 0 {
		switch nt.Path[len(nt.Path)-1] {
		case "f64", "f32":
			return "double"
		case "Vec", "Map", "HashMap", "BinaryHeap", "Arena", "Bytes", "StrVec", "StrMap", "StringBuilder", "JsonDoc", "str":
			return "ptr"
		default:
			if _, isSt := e.structSize[nt.Path[len(nt.Path)-1]]; isSt {
				return "ptr"
			}
		}
	}
	return "i64"
}

func inferDeclKind(te ast.TypeExpr) string {
	if nt, ok := te.(*ast.NamedType); ok && len(nt.Path) > 0 {
		switch nt.Path[len(nt.Path)-1] {
		case "Vec":
			return "vec"
		case "Bytes":
			return "bytes"
		case "StrVec":
			return "strvec"
		case "StrMap":
			return "strmap"
		case "StringBuilder":
			return "sb"
		case "Map", "HashMap":
			return "map"
		case "BinaryHeap":
			return "heap"
		case "Arena":
			return "arena"
		case "JsonDoc":
			return "jsondoc"
		case "str":
			return "str"
		default:
			return "struct:" + nt.Path[len(nt.Path)-1]
		}
	}
	return ""
}

func evalConstInt(ex ast.Expr) (int64, bool) {
	switch x := ex.(type) {
	case *ast.IntLitExpr:
		return x.Value, true
	case *ast.BoolLitExpr:
		if x.Value {
			return 1, true
		}
		return 0, true
	case *ast.UnaryExpr:
		if v, ok := evalConstInt(x.Expr); ok && x.Op == lexer.Minus {
			return -v, true
		}
	case *ast.BinaryExpr:
		l, ok1 := evalConstInt(x.Left)
		r, ok2 := evalConstInt(x.Right)
		if ok1 && ok2 {
			switch x.Op {
			case lexer.Plus:
				return l + r, true
			case lexer.Minus:
				return l - r, true
			case lexer.Star:
				return l * r, true
			}
		}
	}
	return 0, false
}

func (e *emitter) emitModule() string {
	var fns []*ast.FnDecl
	for _, mk := range e.chk.Program.Order {
		f := e.chk.Program.Modules[mk].File
		for _, it := range f.Items {
			switch d := it.(type) {
			case *ast.StructDecl:
				offs := map[string]int{}
				for i, fl := range d.Fields {
					offs[fl.Name] = i * 8
				}
				sz := len(d.Fields) * 8
				if sz == 0 {
					sz = 8
				}
				e.structOffs[d.Name] = offs
				e.structSize[d.Name] = sz
			case *ast.ConstDecl:
				if v, ok := evalConstInt(d.Value); ok {
					e.constInt[d.Name] = v
				} else if sl, ok := d.Value.(*ast.StrLitExpr); ok {
					e.constStr[d.Name] = sl.Value
				}
			case *ast.StaticDecl:
				ty := "i64"
				kind := ""
				if d.Type != nil {
					ty = e.llvmType(d.Type)
					kind = inferDeclKind(d.Type)
				} else if _, ok := d.Value.(*ast.StrLitExpr); ok {
					ty = "ptr"
					kind = "str"
				}
				e.globalTy[d.Name] = ty
				e.globalKind[d.Name] = kind
				if ty == "ptr" {
					if sl, ok := d.Value.(*ast.StrLitExpr); ok {
						sym, _ := e.internStr(sl.Value)
						fmt.Fprintf(&e.globalDecl, "@g_%s = internal global ptr %s, align 8\n", d.Name, sym)
					} else {
						fmt.Fprintf(&e.globalDecl, "@g_%s = internal global ptr null, align 8\n", d.Name)
					}
				} else if ty == "double" {
					fmt.Fprintf(&e.globalDecl, "@g_%s = internal global double 0.0, align 8\n", d.Name)
				} else {
					initV, _ := evalConstInt(d.Value)
					fmt.Fprintf(&e.globalDecl, "@g_%s = internal global i64 %d, align 8\n", d.Name, initV)
				}
			case *ast.FnDecl:
				if d.Body != nil || d.ExprBody != nil {
					fns = append(fns, d)
					e.fnIsFastCC[d.Name] = (d.Name != "main")
					rt := "void"
					if d.RetType != nil {
						rt = e.llvmType(d.RetType)
					} else if d.Name == "main" {
						rt = "i32"
					}
					e.fnRetTy[d.Name] = rt
					pts := make([]string, len(d.Params))
					for i, pr := range d.Params {
						pt := e.llvmType(pr.Type)
						if pt == "void" {
							pt = "i64"
						}
						pts[i] = pt
					}
					e.fnParamTy[d.Name] = pts
				}
			}
		}
	}

	var fnCode strings.Builder
	for _, fn := range fns {
		fnCode.WriteString(e.emitFn(fn))
		fnCode.WriteByte('\n')
	}

	var hdr strings.Builder
	hdr.WriteString("; ModuleID = 'ichor'\n")
	hdr.WriteString("; Generated by Ichor Native LLVM Compiler (Octagon DBM Check Elision + Inline Vec + musttail fastcc)\n")
	fmt.Fprintf(&hdr, "; Octagon Proofs Elided: bounds=%d div0=%d overflow=%d | musttail=%d\n\n",
		e.stats.BoundsElided, e.stats.DivElided, e.stats.OverflowElided, e.stats.MustTailCalls)

	hdr.WriteString(`%struct.IchorVec = type { ptr, i64, i64 }
%struct.IchorBytes = type { ptr, i64, i64 }

declare void @ichor_rt_init_args(i32, ptr)
declare void @ichor_bounds_trap(i64, i64) noreturn
declare void @ichor_div0_trap() noreturn
declare void @ichor_assert(i64)
declare void @ichor_println_i64(i64)
declare void @ichor_println_f64(double)
declare void @ichor_println_bool(i64)
declare void @ichor_println_str(ptr, i64)
declare void @ichor_println_cstr(ptr)
declare void @ichor_eprintln_cstr(ptr)
declare void @ichor_print_cstr(ptr)
declare void @ichor_print_i64(i64)
declare ptr @malloc(i64)

declare ptr @ichor_vec_new(i64)
declare void @ichor_vec_grow(ptr)
declare void @ichor_vec_push(ptr, i64)
declare i64 @ichor_vec_pop(ptr)
declare i64 @ichor_vec_len(ptr)
declare i64 @ichor_vec_get_checked(ptr, i64)
declare void @ichor_vec_set_checked(ptr, i64, i64)
declare void @ichor_vec_clear(ptr)
declare void @ichor_vec_free(ptr)

declare ptr @ichor_bytes_new(i64)
declare ptr @ichor_bytes_zeroed(i64)
declare void @ichor_bytes_push(ptr, i64)
declare i64 @ichor_bytes_len(ptr)
declare i64 @ichor_bytes_get(ptr, i64)
declare void @ichor_bytes_set(ptr, i64, i64)
declare void @ichor_bytes_free(ptr)

declare ptr @ichor_strvec_new(i64)
declare void @ichor_strvec_push(ptr, ptr)
declare ptr @ichor_strvec_pop(ptr)
declare ptr @ichor_strvec_get(ptr, i64)
declare void @ichor_strvec_set(ptr, i64, ptr)
declare i64 @ichor_strvec_len(ptr)
declare void @ichor_strvec_clear(ptr)
declare void @ichor_strvec_free(ptr)

declare ptr @ichor_strmap_new(i64)
declare void @ichor_strmap_insert(ptr, ptr, i64)
declare i64 @ichor_strmap_get_or(ptr, ptr, i64)
declare i64 @ichor_strmap_contains(ptr, ptr)
declare void @ichor_strmap_clear(ptr)
declare void @ichor_strmap_free(ptr)

declare ptr @ichor_sb_new(i64)
declare void @ichor_sb_push_str(ptr, ptr)
declare void @ichor_sb_push_slice(ptr, ptr, i64, i64)
declare void @ichor_sb_push_byte(ptr, i64)
declare void @ichor_sb_push_i64(ptr, i64)
declare i64 @ichor_sb_len(ptr)
declare ptr @ichor_sb_finish(ptr)
declare void @ichor_sb_clear(ptr)
declare void @ichor_sb_free(ptr)

declare i64 @ichor_str_len(ptr)
declare i64 @ichor_str_eq(ptr, ptr)
declare i64 @ichor_str_byte_at(ptr, i64)
declare ptr @ichor_str_slice(ptr, i64, i64)
declare ptr @ichor_str_concat(ptr, ptr)
declare i64 @ichor_str_contains(ptr, ptr)
declare i64 @ichor_str_starts_with(ptr, ptr)
declare i64 @ichor_str_ends_with(ptr, ptr)
declare i64 @ichor_str_find(ptr, ptr)
declare ptr @ichor_str_from_i64(i64)
declare i64 @ichor_str_parse_i64(ptr)

declare ptr @ichor_arena_new(i64)
declare ptr @ichor_arena_alloc(ptr, i64)
declare void @ichor_arena_free(ptr)

declare ptr @ichor_map_new(i64)
declare void @ichor_map_insert(ptr, i64, i64)
declare i64 @ichor_map_get_or(ptr, i64, i64)
declare i64 @ichor_map_contains(ptr, i64)
declare i64 @ichor_map_remove(ptr, i64)
declare i64 @ichor_map_len(ptr)
declare void @ichor_map_free(ptr)

declare ptr @ichor_heap_new(i64)
declare void @ichor_heap_push(ptr, i64)
declare i64 @ichor_heap_pop(ptr)
declare i64 @ichor_heap_len(ptr)
declare void @ichor_heap_free(ptr)

declare void @ichor_sort_asc(ptr)
declare void @ichor_sort_desc(ptr)
declare i64 @ichor_sort_is_sorted(ptr)
declare i64 @ichor_crc32c_bytes(ptr)
declare i64 @ichor_wyhash_u64(i64)
declare ptr @ichor_sha256_bytes(ptr)
declare ptr @ichor_sha256_str(ptr)
declare ptr @ichor_base64_encode_bytes(ptr)
declare ptr @ichor_base64_decode_to_bytes(ptr)
declare ptr @ichor_json_parse(ptr)
declare i64 @ichor_json_is_valid(ptr)
declare i64 @ichor_json_len(ptr)
declare void @ichor_json_free(ptr)

declare i64 @ichor_sys_argc()
declare ptr @ichor_sys_arg(i64)
declare i64 @ichor_sys_exec(ptr)
declare void @ichor_sys_exit(i64) noreturn
declare ptr @ichor_fs_read_text(ptr)
declare i64 @ichor_fs_write_text(ptr, ptr)
declare i64 @ichor_fs_exists(ptr)
declare i64 @ichor_time_now_ns()
declare i64 @ichor_splitmix64(i64)

`)
	hdr.WriteString(e.globalDecl.String())
	hdr.WriteByte('\n')
	hdr.WriteString(e.strDecls.String())
	hdr.WriteByte('\n')
	hdr.WriteString(fnCode.String())
	return hdr.String()
}

func (e *emitter) emitFn(fn *ast.FnDecl) string {
	e.curFn = fn
	e.curFastCC = e.fnIsFastCC[fn.Name]
	e.curRetTy = e.fnRetTy[fn.Name]
	if fn.Name == "main" {
		e.curRetTy = "i32"
	}
	e.regN = 0
	e.lblN = 0
	e.allocas.Reset()
	e.body.Reset()
	e.locals = map[string]string{}
	e.localTy = map[string]string{}
	e.localKind = map[string]string{}
	e.loopStack = nil
	e.ownedScopes = nil
	e.terminated = false

	cc := ""
	sym := "main"
	if fn.Name != "main" {
		cc = "fastcc "
		sym = "ichor_fn_" + fn.Name
	}

	var sig strings.Builder
	if fn.Name == "main" {
		sig.WriteString("define i32 @main(i32 %argc, ptr %argv) {\nentry:\n")
		e.body.WriteString("  call void @ichor_rt_init_args(i32 %argc, ptr %argv)\n")
	} else {
		fmt.Fprintf(&sig, "define %s%s @%s(", cc, e.curRetTy, sym)
		for i, pr := range fn.Params {
			if i > 0 {
				sig.WriteString(", ")
			}
			pt := e.llvmType(pr.Type)
			if pt == "void" {
				pt = "i64"
			}
			fmt.Fprintf(&sig, "%s %%arg_%s", pt, pr.Name)
			addr := fmt.Sprintf("%%p_%s.addr", pr.Name)
			fmt.Fprintf(&e.allocas, "  %s = alloca %s, align 8\n", addr, pt)
			fmt.Fprintf(&e.body, "  store %s %%arg_%s, ptr %s, align 8\n", pt, pr.Name, addr)
			e.locals[pr.Name] = addr
			e.localTy[pr.Name] = pt
			e.localKind[pr.Name] = inferDeclKind(pr.Type)
		}
		sig.WriteString(") {\nentry:\n")
	}

	if fn.ExprBody != nil {
		v, ty := e.emitExpr(fn.ExprBody)
		if !e.terminated {
			e.emitRetVal(v, ty)
		}
	} else if fn.Body != nil {
		v, ty := e.emitBlock(fn.Body)
		if !e.terminated {
			e.emitRetVal(v, ty)
		}
	}

	var full strings.Builder
	full.WriteString(sig.String())
	full.WriteString(e.allocas.String())
	full.WriteString(e.body.String())
	full.WriteString("}\n")
	return full.String()
}

func (e *emitter) emitRetVal(val, ty string) {
	if e.curRetTy == "void" {
		e.body.WriteString("  ret void\n")
	} else if e.curRetTy == "i32" {
		if ty == "i64" && val != "" {
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = trunc i64 %s to i32\n", r, val)
			fmt.Fprintf(&e.body, "  ret i32 %s\n", r)
		} else {
			e.body.WriteString("  ret i32 0\n")
		}
	} else {
		if val == "" {
			if e.curRetTy == "double" {
				val = "0.0"
			} else if e.curRetTy == "ptr" {
				val = "null"
			} else {
				val = "0"
			}
		}
		fmt.Fprintf(&e.body, "  ret %s %s\n", e.curRetTy, val)
	}
	e.terminated = true
}

func (e *emitter) allocLocal(name, ty, kind string) string {
	if addr, ok := e.locals[name]; ok && e.localTy[name] == ty {
		if kind != "" {
			e.localKind[name] = kind
		}
		return addr
	}
	e.regN++
	addr := fmt.Sprintf("%%loc_%s_%d", name, e.regN)
	fmt.Fprintf(&e.allocas, "  %s = alloca %s, align 8\n", addr, ty)
	e.locals[name] = addr
	e.localTy[name] = ty
	e.localKind[name] = kind
	return addr
}

func (e *emitter) emitDrops(items []scopeOwned, skipName string) {
	for i := len(items) - 1; i >= 0; i-- {
		it := items[i]
		if it.name == skipName {
			continue
		}
		r := e.nextReg()
		fmt.Fprintf(&e.body, "  %s = load ptr, ptr %s, align 8\n", r, it.addr)
		switch it.kind {
		case "vec":
			fmt.Fprintf(&e.body, "  call void @ichor_vec_free(ptr %s)\n", r)
		case "bytes":
			fmt.Fprintf(&e.body, "  call void @ichor_bytes_free(ptr %s)\n", r)
		case "map":
			fmt.Fprintf(&e.body, "  call void @ichor_map_free(ptr %s)\n", r)
		case "heap":
			fmt.Fprintf(&e.body, "  call void @ichor_heap_free(ptr %s)\n", r)
		case "jsondoc":
			fmt.Fprintf(&e.body, "  call void @ichor_json_free(ptr %s)\n", r)
		case "arena":
			fmt.Fprintf(&e.body, "  call void @ichor_arena_free(ptr %s)\n", r)
		}
	}
}

func (e *emitter) emitBlock(b *ast.BlockExpr) (string, string) {
	e.ownedScopes = append(e.ownedScopes, nil)
	for _, s := range b.Stmts {
		if e.terminated {
			break
		}
		e.emitStmt(s)
	}
	var tv, tty string
	if !e.terminated && b.Tail != nil {
		tv, tty = e.emitExpr(b.Tail)
	} else {
		tv, tty = "", "void"
	}
	top := e.ownedScopes[len(e.ownedScopes)-1]
	e.ownedScopes = e.ownedScopes[:len(e.ownedScopes)-1]
	if !e.terminated && len(top) > 0 {
		skip := ""
		if id, ok := b.Tail.(*ast.IdentExpr); ok {
			skip = id.Name
		}
		e.emitDrops(top, skip)
	}
	return tv, tty
}

func (e *emitter) inferExprKind(ex ast.Expr) string {
	switch x := ex.(type) {
	case *ast.StrLitExpr:
		return "str"
	case *ast.IdentExpr:
		if k, ok := e.localKind[x.Name]; ok && k != "" {
			return k
		}
		if k, ok := e.globalKind[x.Name]; ok && k != "" {
			return k
		}
	case *ast.StructLitExpr:
		return "struct:" + x.TypePath[len(x.TypePath)-1]
	case *ast.MethodCallExpr:
		if id, ok := x.Receiver.(*ast.IdentExpr); ok {
			switch id.Name {
			case "Vec":
				return "vec"
			case "Bytes":
				return "bytes"
			case "StrVec":
				return "strvec"
			case "StrMap":
				return "strmap"
			case "StringBuilder":
				return "sb"
			case "Map", "HashMap":
				return "map"
			case "BinaryHeap":
				return "heap"
			case "Arena":
				return "arena"
			case "json", "JsonDoc":
				if x.Method == "parse" {
					return "jsondoc"
				}
			case "enc":
				if x.Method == "base64_decode" {
					return "bytes"
				}
				return "str"
			case "crypto", "str", "fs", "sys":
				if x.Method == "sha256_bytes" || x.Method == "sha256_str" || x.Method == "read_text" ||
					x.Method == "arg" || x.Method == "slice" || x.Method == "concat" || x.Method == "from_i64" {
					return "str"
				}
			}
		}
	}
	return ""
}

func (e *emitter) emitStmt(s ast.Stmt) {
	switch x := s.(type) {
	case *ast.LetStmt:
		if x.Value == nil {
			return
		}
		v, ty := e.emitExpr(x.Value)
		if idp, ok := x.Pat.(*ast.IdentPat); ok {
			if ty == "void" {
				ty = "i64"
				v = "0"
			}
			kind := e.inferExprKind(x.Value)
			if kind == "" && x.Type != nil {
				kind = inferDeclKind(x.Type)
			}
			addr := e.allocLocal(idp.Name, ty, kind)
			fmt.Fprintf(&e.body, "  store %s %s, ptr %s, align 8\n", ty, v, addr)
			// Track locally-created owned containers for deterministic RAII scope-exit drops (zero GC, minimal Peak RSS!)
			if ty == "ptr" && len(e.ownedScopes) > 0 && isOwnedContainerCreate(x.Value, kind) {
				idx := len(e.ownedScopes) - 1
				e.ownedScopes[idx] = append(e.ownedScopes[idx], scopeOwned{name: idp.Name, addr: addr, kind: kind})
			}
		}
	case *ast.ExprStmt:
		e.emitExpr(x.Expr)
	case *ast.AssertStmt:
		v, _ := e.emitExpr(x.Cond)
		fmt.Fprintf(&e.body, "  call void @ichor_assert(i64 %s)\n", v)
	case *ast.CheckStmt:
		c, _ := e.emitExpr(x.Cond)
		cond1 := e.nextReg()
		okLbl := e.nextLabel("check_ok")
		failLbl := e.nextLabel("check_fail")
		fmt.Fprintf(&e.body, "  %s = icmp ne i64 %s, 0\n", cond1, c)
		fmt.Fprintf(&e.body, "  br i1 %s, label %%%s, label %%%s\n", cond1, okLbl, failLbl)
		fmt.Fprintf(&e.body, "%s:\n", failLbl)
		e.terminated = false
		e.emitExpr(x.Else)
		if !e.terminated {
			fmt.Fprintf(&e.body, "  br label %%%s\n", okLbl)
		}
		fmt.Fprintf(&e.body, "%s:\n", okLbl)
		e.terminated = false
	}
}

func isOwnedContainerCreate(val ast.Expr, kind string) bool {
	if kind != "vec" && kind != "bytes" && kind != "map" && kind != "heap" && kind != "jsondoc" && kind != "arena" {
		return false
	}
	mc, ok := val.(*ast.MethodCallExpr)
	if !ok {
		return false
	}
	id, ok := mc.Receiver.(*ast.IdentExpr)
	if !ok {
		return false
	}
	switch id.Name {
	case "Vec", "Bytes", "Map", "HashMap", "BinaryHeap", "Arena", "json", "JsonDoc", "enc":
		return true
	}
	return false
}

func (e *emitter) emitExpr(ex ast.Expr) (string, string) {
	switch x := ex.(type) {
	case *ast.IntLitExpr:
		return fmt.Sprintf("%d", x.Value), "i64"
	case *ast.DurationLitExpr:
		return fmt.Sprintf("%d", x.Nanos), "i64"
	case *ast.FloatLitExpr:
		return fmt.Sprintf("%e", x.Value), "double"
	case *ast.BoolLitExpr:
		if x.Value {
			return "1", "i64"
		}
		return "0", "i64"
	case *ast.CharLitExpr:
		return fmt.Sprintf("%d", int64(x.Value)), "i64"
	case *ast.StrLitExpr:
		sym, _ := e.internStr(x.Value)
		return sym, "ptr"
	case *ast.IdentExpr:
		if addr, ok := e.locals[x.Name]; ok {
			ty := e.localTy[x.Name]
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = load %s, ptr %s, align 8\n", r, ty, addr)
			return r, ty
		}
		if cv, ok := e.constInt[x.Name]; ok {
			return fmt.Sprintf("%d", cv), "i64"
		}
		if cs, ok := e.constStr[x.Name]; ok {
			sym, _ := e.internStr(cs)
			return sym, "ptr"
		}
		if gty, ok := e.globalTy[x.Name]; ok {
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = load %s, ptr @g_%s, align 8\n", r, gty, x.Name)
			return r, gty
		}
		return "0", "i64"

	case *ast.UnaryExpr:
		v, ty := e.emitExpr(x.Expr)
		switch x.Op {
		case lexer.Minus:
			r := e.nextReg()
			if ty == "double" {
				fmt.Fprintf(&e.body, "  %s = fneg double %s\n", r, v)
			} else {
				fmt.Fprintf(&e.body, "  %s = sub i64 0, %s\n", r, v)
			}
			return r, ty
		case lexer.Bang:
			c := e.nextReg()
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = icmp eq i64 %s, 0\n", c, v)
			fmt.Fprintf(&e.body, "  %s = zext i1 %s to i64\n", r, c)
			return r, "i64"
		case lexer.Tilde:
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = xor i64 %s, -1\n", r, v)
			return r, "i64"
		}
		return v, ty

	case *ast.BinaryExpr:
		// True short-circuit `&&` and `||` (vital for compiler code like `i < n && buf[i] == ...`)!
		if x.Op == lexer.AmpAmp || x.Op == lexer.PipePipe {
			resAddr := e.allocLocal("__sc", "i64", "")
			lv, _ := e.emitExpr(x.Left)
			c1 := e.nextReg()
			rhsL := e.nextLabel("sc_rhs")
			endL := e.nextLabel("sc_end")
			if x.Op == lexer.AmpAmp {
				fmt.Fprintf(&e.body, "  store i64 0, ptr %s, align 8\n", resAddr)
				fmt.Fprintf(&e.body, "  %s = icmp ne i64 %s, 0\n", c1, lv)
				fmt.Fprintf(&e.body, "  br i1 %s, label %%%s, label %%%s\n", c1, rhsL, endL)
			} else {
				fmt.Fprintf(&e.body, "  store i64 1, ptr %s, align 8\n", resAddr)
				fmt.Fprintf(&e.body, "  %s = icmp eq i64 %s, 0\n", c1, lv)
				fmt.Fprintf(&e.body, "  br i1 %s, label %%%s, label %%%s\n", c1, rhsL, endL)
			}
			fmt.Fprintf(&e.body, "%s:\n", rhsL)
			e.terminated = false
			rv, _ := e.emitExpr(x.Right)
			c2 := e.nextReg()
			z2 := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = icmp ne i64 %s, 0\n", c2, rv)
			fmt.Fprintf(&e.body, "  %s = zext i1 %s to i64\n", z2, c2)
			fmt.Fprintf(&e.body, "  store i64 %s, ptr %s, align 8\n", z2, resAddr)
			fmt.Fprintf(&e.body, "  br label %%%s\n%s:\n", endL, endL)
			e.terminated = false
			out := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = load i64, ptr %s, align 8\n", out, resAddr)
			return out, "i64"
		}

		lv, lt := e.emitExpr(x.Left)
		rv, rt := e.emitExpr(x.Right)
		if lt == "ptr" && rt == "ptr" {
			if x.Op == lexer.Plus {
				r := e.nextReg()
				fmt.Fprintf(&e.body, "  %s = call ptr @ichor_str_concat(ptr %s, ptr %s)\n", r, lv, rv)
				return r, "ptr"
			}
			if x.Op == lexer.EqEq || x.Op == lexer.BangEq {
				r := e.nextReg()
				fmt.Fprintf(&e.body, "  %s = call i64 @ichor_str_eq(ptr %s, ptr %s)\n", r, lv, rv)
				if x.Op == lexer.BangEq {
					r2 := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = xor i64 %s, 1\n", r2, r)
					return r2, "i64"
				}
				return r, "i64"
			}
		}
		if lt == "double" || rt == "double" {
			r := e.nextReg()
			switch x.Op {
			case lexer.Plus:
				fmt.Fprintf(&e.body, "  %s = fadd double %s, %s\n", r, lv, rv)
				return r, "double"
			case lexer.Minus:
				fmt.Fprintf(&e.body, "  %s = fsub double %s, %s\n", r, lv, rv)
				return r, "double"
			case lexer.Star:
				fmt.Fprintf(&e.body, "  %s = fmul double %s, %s\n", r, lv, rv)
				return r, "double"
			case lexer.Slash:
				fmt.Fprintf(&e.body, "  %s = fdiv double %s, %s\n", r, lv, rv)
				return r, "double"
			}
			pred := map[lexer.Kind]string{
				lexer.EqEq: "oeq", lexer.BangEq: "one", lexer.Lt: "olt",
				lexer.LtEq: "ole", lexer.Gt: "ogt", lexer.GtEq: "oge",
			}[x.Op]
			c := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = fcmp %s double %s, %s\n", c, pred, lv, rv)
			fmt.Fprintf(&e.body, "  %s = zext i1 %s to i64\n", r, c)
			return r, "i64"
		}

		nsw := ""
		if e.proofs != nil && (x.Op == lexer.Plus || x.Op == lexer.Minus) {
			if _, proved := e.proofs.NoOverflow[x]; proved {
				nsw = " nsw"
				e.stats.OverflowElided++
			}
		}
		if x.Op == lexer.Slash || x.Op == lexer.Percent {
			proved := e.proofs != nil && e.proofs.DivNonZero[x] != nil
			if proved {
				e.stats.DivElided++
			} else {
				isZero := e.nextReg()
				okLbl := e.nextLabel("div_ok")
				trapLbl := e.nextLabel("div_trap")
				fmt.Fprintf(&e.body, "  %s = icmp eq i64 %s, 0\n", isZero, rv)
				fmt.Fprintf(&e.body, "  br i1 %s, label %%%s, label %%%s\n", isZero, trapLbl, okLbl)
				fmt.Fprintf(&e.body, "%s:\n  call void @ichor_div0_trap()\n  unreachable\n%s:\n", trapLbl, okLbl)
			}
		}

		r := e.nextReg()
		switch x.Op {
		case lexer.Plus:
			fmt.Fprintf(&e.body, "  %s = add%s i64 %s, %s\n", r, nsw, lv, rv)
		case lexer.Minus:
			fmt.Fprintf(&e.body, "  %s = sub%s i64 %s, %s\n", r, nsw, lv, rv)
		case lexer.Star:
			fmt.Fprintf(&e.body, "  %s = mul i64 %s, %s\n", r, lv, rv)
		case lexer.Slash:
			fmt.Fprintf(&e.body, "  %s = sdiv i64 %s, %s\n", r, lv, rv)
		case lexer.Percent:
			fmt.Fprintf(&e.body, "  %s = srem i64 %s, %s\n", r, lv, rv)
		case lexer.Amp:
			fmt.Fprintf(&e.body, "  %s = and i64 %s, %s\n", r, lv, rv)
		case lexer.Pipe:
			fmt.Fprintf(&e.body, "  %s = or i64 %s, %s\n", r, lv, rv)
		case lexer.Caret:
			fmt.Fprintf(&e.body, "  %s = xor i64 %s, %s\n", r, lv, rv)
		case lexer.Shl:
			fmt.Fprintf(&e.body, "  %s = shl i64 %s, %s\n", r, lv, rv)
		case lexer.Shr:
			fmt.Fprintf(&e.body, "  %s = ashr i64 %s, %s\n", r, lv, rv)
		default:
			pred := map[lexer.Kind]string{
				lexer.EqEq: "eq", lexer.BangEq: "ne", lexer.Lt: "slt",
				lexer.LtEq: "sle", lexer.Gt: "sgt", lexer.GtEq: "sge",
			}[x.Op]
			c := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = icmp %s i64 %s, %s\n", c, pred, lv, rv)
			fmt.Fprintf(&e.body, "  %s = zext i1 %s to i64\n", r, c)
		}
		return r, "i64"

	case *ast.AssignExpr:
		rv, rty := e.emitExpr(x.Value)
		if id, ok := x.Target.(*ast.IdentExpr); ok {
			addr, isLoc := e.locals[id.Name]
			ty := e.localTy[id.Name]
			if !isLoc {
				addr = "@g_" + id.Name
				ty = e.globalTy[id.Name]
			}
			val := rv
			if x.Op != lexer.Eq {
				cur := e.nextReg()
				fmt.Fprintf(&e.body, "  %s = load %s, ptr %s, align 8\n", cur, ty, addr)
				res := e.nextReg()
				switch x.Op {
				case lexer.PlusEq:
					fmt.Fprintf(&e.body, "  %s = add i64 %s, %s\n", res, cur, rv)
				case lexer.MinusEq:
					fmt.Fprintf(&e.body, "  %s = sub i64 %s, %s\n", res, cur, rv)
				case lexer.StarEq:
					fmt.Fprintf(&e.body, "  %s = mul i64 %s, %s\n", res, cur, rv)
				case lexer.PipeEq:
					fmt.Fprintf(&e.body, "  %s = or i64 %s, %s\n", res, cur, rv)
				case lexer.AmpEq:
					fmt.Fprintf(&e.body, "  %s = and i64 %s, %s\n", res, cur, rv)
				}
				val = res
			}
			fmt.Fprintf(&e.body, "  store %s %s, ptr %s, align 8\n", rty, val, addr)
		} else if ix, ok := x.Target.(*ast.IndexExpr); ok {
			ov, _ := e.emitExpr(ix.Object)
			iv, _ := e.emitExpr(ix.Index)
			if e.inferExprKind(ix.Object) == "bytes" {
				// Inline fast byte store!
				dp := e.nextReg()
				data := e.nextReg()
				ep := e.nextReg()
				bv := e.nextReg()
				fmt.Fprintf(&e.body, "  %s = getelementptr inbounds %%struct.IchorBytes, ptr %s, i32 0, i32 0\n", dp, ov)
				fmt.Fprintf(&e.body, "  %s = load ptr, ptr %s, align 8\n", data, dp)
				fmt.Fprintf(&e.body, "  %s = getelementptr inbounds i8, ptr %s, i64 %s\n", ep, data, iv)
				fmt.Fprintf(&e.body, "  %s = trunc i64 %s to i8\n", bv, rv)
				fmt.Fprintf(&e.body, "  store i8 %s, ptr %s, align 1\n", bv, ep)
			} else if e.proofs != nil && e.proofs.Bounds[ix] != nil {
				e.stats.BoundsElided++
				dp := e.nextReg()
				data := e.nextReg()
				ep := e.nextReg()
				fmt.Fprintf(&e.body, "  ; @proved(bounds) unchecked store\n")
				fmt.Fprintf(&e.body, "  %s = getelementptr inbounds %%struct.IchorVec, ptr %s, i32 0, i32 0\n", dp, ov)
				fmt.Fprintf(&e.body, "  %s = load ptr, ptr %s, align 8\n", data, dp)
				fmt.Fprintf(&e.body, "  %s = getelementptr inbounds i64, ptr %s, i64 %s\n", ep, data, iv)
				fmt.Fprintf(&e.body, "  store i64 %s, ptr %s, align 8\n", rv, ep)
			} else {
				fmt.Fprintf(&e.body, "  call void @ichor_vec_set_checked(ptr %s, i64 %s, i64 %s)\n", ov, iv, rv)
			}
		}
		return "", "void"

	case *ast.IndexExpr:
		ov, _ := e.emitExpr(x.Object)
		iv, _ := e.emitExpr(x.Index)
		if e.inferExprKind(x.Object) == "bytes" {
			dp := e.nextReg()
			data := e.nextReg()
			ep := e.nextReg()
			bv := e.nextReg()
			zv := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = getelementptr inbounds %%struct.IchorBytes, ptr %s, i32 0, i32 0\n", dp, ov)
			fmt.Fprintf(&e.body, "  %s = load ptr, ptr %s, align 8\n", data, dp)
			fmt.Fprintf(&e.body, "  %s = getelementptr inbounds i8, ptr %s, i64 %s\n", ep, data, iv)
			fmt.Fprintf(&e.body, "  %s = load i8, ptr %s, align 1\n", bv, ep)
			fmt.Fprintf(&e.body, "  %s = zext i8 %s to i64\n", zv, bv)
			return zv, "i64"
		}
		if e.proofs != nil && e.proofs.Bounds[x] != nil {
			e.stats.BoundsElided++
			dp := e.nextReg()
			data := e.nextReg()
			ep := e.nextReg()
			val := e.nextReg()
			fmt.Fprintf(&e.body, "  ; @proved(bounds) Octagon DBM elided bounds check!\n")
			fmt.Fprintf(&e.body, "  %s = getelementptr inbounds %%struct.IchorVec, ptr %s, i32 0, i32 0\n", dp, ov)
			fmt.Fprintf(&e.body, "  %s = load ptr, ptr %s, align 8\n", data, dp)
			fmt.Fprintf(&e.body, "  %s = getelementptr inbounds i64, ptr %s, i64 %s\n", ep, data, iv)
			fmt.Fprintf(&e.body, "  %s = load i64, ptr %s, align 8\n", val, ep)
			return val, "i64"
		}
		r := e.nextReg()
		fmt.Fprintf(&e.body, "  %s = call i64 @ichor_vec_get_checked(ptr %s, i64 %s)\n", r, ov, iv)
		return r, "i64"

	case *ast.StructLitExpr:
		tname := x.TypePath[len(x.TypePath)-1]
		sz := e.structSize[tname]
		if sz == 0 {
			sz = 8
		}
		p := e.nextReg()
		fmt.Fprintf(&e.body, "  %s = call ptr @malloc(i64 %d)\n", p, sz)
		for _, fl := range x.Fields {
			fv, fty := e.emitExpr(fl.Value)
			off := e.structOffs[tname][fl.Name]
			fp := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = getelementptr inbounds i8, ptr %s, i64 %d\n", fp, p, off)
			fmt.Fprintf(&e.body, "  store %s %s, ptr %s, align 8\n", fty, fv, fp)
		}
		return p, "ptr"

	case *ast.FieldAccessExpr:
		ov, _ := e.emitExpr(x.Object)
		off := 0
		if k := e.inferExprKind(x.Object); strings.HasPrefix(k, "struct:") {
			sn := strings.TrimPrefix(k, "struct:")
			off = e.structOffs[sn][x.Field]
		}
		fp := e.nextReg()
		r := e.nextReg()
		fmt.Fprintf(&e.body, "  %s = getelementptr inbounds i8, ptr %s, i64 %d\n", fp, ov, off)
		fmt.Fprintf(&e.body, "  %s = load i64, ptr %s, align 8\n", r, fp)
		return r, "i64"

	case *ast.CallExpr:
		if id, ok := x.Callee.(*ast.IdentExpr); ok {
			if (id.Name == "println" || id.Name == "eprintln" || id.Name == "print") && len(x.Args) == 1 {
				if sl, ok2 := x.Args[0].Val.(*ast.StrLitExpr); ok2 {
					sym, slen := e.internStr(sl.Value)
					if id.Name == "eprintln" {
						fmt.Fprintf(&e.body, "  call void @ichor_eprintln_cstr(ptr %s)\n", sym)
					} else if id.Name == "print" {
						fmt.Fprintf(&e.body, "  call void @ichor_print_cstr(ptr %s)\n", sym)
					} else {
						fmt.Fprintf(&e.body, "  call void @ichor_println_str(ptr %s, i64 %d)\n", sym, slen)
					}
					return "", "void"
				}
				v, ty := e.emitExpr(x.Args[0].Val)
				if ty == "ptr" {
					if id.Name == "eprintln" {
						fmt.Fprintf(&e.body, "  call void @ichor_eprintln_cstr(ptr %s)\n", v)
					} else if id.Name == "print" {
						fmt.Fprintf(&e.body, "  call void @ichor_print_cstr(ptr %s)\n", v)
					} else {
						fmt.Fprintf(&e.body, "  call void @ichor_println_cstr(ptr %s)\n", v)
					}
				} else if ty == "double" {
					fmt.Fprintf(&e.body, "  call void @ichor_println_f64(double %s)\n", v)
				} else if id.Name == "print" {
					fmt.Fprintf(&e.body, "  call void @ichor_print_i64(i64 %s)\n", v)
				} else {
					fmt.Fprintf(&e.body, "  call void @ichor_println_i64(i64 %s)\n", v)
				}
				return "", "void"
			}
			if e.chk != nil {
				if _, isRef := e.chk.Refined[id.Name]; isRef && len(x.Args) == 1 {
					return e.emitExpr(x.Args[0].Val)
				}
			}
			var argStrs []string
			pts := e.fnParamTy[id.Name]
			for i, a := range x.Args {
				v, ty := e.emitExpr(a.Val)
				if i < len(pts) && pts[i] != ty {
					if pts[i] == "ptr" && ty == "i64" {
						v = "null"
						ty = "ptr"
					}
				}
				argStrs = append(argStrs, ty+" "+v)
			}
			rt := e.fnRetTy[id.Name]
			if rt == "" {
				rt = "i64"
			}
			cc := ""
			sym := "ichor_fn_" + id.Name
			if e.fnIsFastCC[id.Name] {
				cc = "fastcc "
			}
			if rt == "void" {
				fmt.Fprintf(&e.body, "  call %svoid @%s(%s)\n", cc, sym, strings.Join(argStrs, ", "))
				return "", "void"
			}
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = call %s%s @%s(%s)\n", r, cc, rt, sym, strings.Join(argStrs, ", "))
			return r, rt
		}
		return "0", "i64"

	case *ast.MethodCallExpr:
		return e.emitMethodCall(x)

	case *ast.BecomeExpr:
		if call, ok := x.Call.(*ast.CallExpr); ok {
			if id, ok2 := call.Callee.(*ast.IdentExpr); ok2 {
				e.stats.MustTailCalls++
				var argStrs []string
				for _, a := range call.Args {
					v, ty := e.emitExpr(a.Val)
					argStrs = append(argStrs, ty+" "+v)
				}
				rt := e.fnRetTy[id.Name]
				if rt == "" {
					rt = "i64"
				}
				sym := "ichor_fn_" + id.Name
				if rt == "void" {
					fmt.Fprintf(&e.body, "  musttail call fastcc void @%s(%s)\n  ret void\n", sym, strings.Join(argStrs, ", "))
				} else {
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = musttail call fastcc %s @%s(%s)\n  ret %s %s\n",
						r, rt, sym, strings.Join(argStrs, ", "), rt, r)
				}
				e.terminated = true
				return "", "void"
			}
		}
		return "", "void"

	case *ast.ReturnExpr:
		var v, ty string
		skip := ""
		if x.Value != nil {
			if id, ok := x.Value.(*ast.IdentExpr); ok {
				skip = id.Name
			}
			v, ty = e.emitExpr(x.Value)
		}
		for i := len(e.ownedScopes) - 1; i >= 0; i-- {
			e.emitDrops(e.ownedScopes[i], skip)
		}
		if x.Value != nil {
			e.emitRetVal(v, ty)
		} else {
			e.emitRetVal("", "void")
		}
		return "", "void"

	case *ast.BreakExpr:
		if len(e.loopStack) > 0 {
			fmt.Fprintf(&e.body, "  br label %%%s\n", e.loopStack[len(e.loopStack)-1].endLbl)
			e.terminated = true
		}
		return "", "void"

	case *ast.ContinueExpr:
		if len(e.loopStack) > 0 {
			fmt.Fprintf(&e.body, "  br label %%%s\n", e.loopStack[len(e.loopStack)-1].condLbl)
			e.terminated = true
		}
		return "", "void"

	case *ast.IfExpr:
		c, _ := e.emitExpr(x.Cond)
		c1 := e.nextReg()
		thenL := e.nextLabel("if_then")
		elseL := e.nextLabel("if_else")
		endL := e.nextLabel("if_end")
		fmt.Fprintf(&e.body, "  %s = icmp ne i64 %s, 0\n", c1, c)
		fmt.Fprintf(&e.body, "  br i1 %s, label %%%s, label %%%s\n", c1, thenL, elseL)

		hasVal := x.Else != nil && x.Then.Tail != nil && e.exprProducesLLVMVal(x.Then.Tail)
		resTy := "i64"
		var resAddr string
		if hasVal {
			if e.chk != nil && e.chk.ExprTypes[x.Then.Tail] == types.Str {
				resTy = "ptr"
			}
			resAddr = e.allocLocal("__if_res", resTy, "")
		}

		fmt.Fprintf(&e.body, "%s:\n", thenL)
		e.terminated = false
		tv, tty := e.emitBlock(x.Then)
		if !e.terminated {
			if hasVal && tv != "" && tty == resTy {
				fmt.Fprintf(&e.body, "  store %s %s, ptr %s, align 8\n", resTy, tv, resAddr)
			}
			fmt.Fprintf(&e.body, "  br label %%%s\n", endL)
		}

		fmt.Fprintf(&e.body, "%s:\n", elseL)
		e.terminated = false
		if x.Else != nil {
			ev, ety := e.emitExpr(x.Else)
			if !e.terminated && hasVal && ev != "" && ety == resTy {
				fmt.Fprintf(&e.body, "  store %s %s, ptr %s, align 8\n", resTy, ev, resAddr)
			}
		}
		if !e.terminated {
			fmt.Fprintf(&e.body, "  br label %%%s\n", endL)
		}
		fmt.Fprintf(&e.body, "%s:\n", endL)
		e.terminated = false
		if hasVal {
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = load %s, ptr %s, align 8\n", r, resTy, resAddr)
			return r, resTy
		}
		return "", "void"

	case *ast.WhileExpr:
		condL := e.nextLabel("while_cond")
		bodyL := e.nextLabel("while_body")
		endL := e.nextLabel("while_end")
		fmt.Fprintf(&e.body, "  br label %%%s\n%s:\n", condL, condL)
		c, _ := e.emitExpr(x.Cond)
		c1 := e.nextReg()
		fmt.Fprintf(&e.body, "  %s = icmp ne i64 %s, 0\n", c1, c)
		fmt.Fprintf(&e.body, "  br i1 %s, label %%%s, label %%%s\n%s:\n", c1, bodyL, endL, bodyL)
		e.loopStack = append(e.loopStack, loopTarget{condLbl: condL, endLbl: endL})
		e.terminated = false
		e.emitBlock(x.Body)
		e.loopStack = e.loopStack[:len(e.loopStack)-1]
		if !e.terminated {
			fmt.Fprintf(&e.body, "  br label %%%s\n", condL)
		}
		fmt.Fprintf(&e.body, "%s:\n", endL)
		e.terminated = false
		return "", "void"

	case *ast.LoopExpr:
		bodyL := e.nextLabel("loop_body")
		endL := e.nextLabel("loop_end")
		fmt.Fprintf(&e.body, "  br label %%%s\n%s:\n", bodyL, bodyL)
		e.loopStack = append(e.loopStack, loopTarget{condLbl: bodyL, endLbl: endL})
		e.terminated = false
		e.emitBlock(x.Body)
		e.loopStack = e.loopStack[:len(e.loopStack)-1]
		if !e.terminated {
			fmt.Fprintf(&e.body, "  br label %%%s\n", bodyL)
		}
		fmt.Fprintf(&e.body, "%s:\n", endL)
		e.terminated = false
		return "", "void"

	case *ast.ForExpr:
		if bin, ok := x.Iter.(*ast.BinaryExpr); ok && (bin.Op == lexer.DotDot || bin.Op == lexer.DotDotEq) {
			lo, _ := e.emitExpr(bin.Left)
			hi, _ := e.emitExpr(bin.Right)
			vAddr := e.allocLocal(x.Var, "i64", "")
			fmt.Fprintf(&e.body, "  store i64 %s, ptr %s, align 8\n", lo, vAddr)
			condL := e.nextLabel("for_cond")
			bodyL := e.nextLabel("for_body")
			stepL := e.nextLabel("for_step")
			endL := e.nextLabel("for_end")
			fmt.Fprintf(&e.body, "  br label %%%s\n%s:\n", condL, condL)
			cur := e.nextReg()
			cmp := e.nextReg()
			pred := "slt"
			if bin.Op == lexer.DotDotEq {
				pred = "sle"
			}
			fmt.Fprintf(&e.body, "  %s = load i64, ptr %s, align 8\n", cur, vAddr)
			fmt.Fprintf(&e.body, "  %s = icmp %s i64 %s, %s\n", cmp, pred, cur, hi)
			fmt.Fprintf(&e.body, "  br i1 %s, label %%%s, label %%%s\n%s:\n", cmp, bodyL, endL, bodyL)
			e.loopStack = append(e.loopStack, loopTarget{condLbl: stepL, endLbl: endL})
			e.terminated = false
			e.emitBlock(x.Body)
			e.loopStack = e.loopStack[:len(e.loopStack)-1]
			if !e.terminated {
				fmt.Fprintf(&e.body, "  br label %%%s\n", stepL)
			}
			fmt.Fprintf(&e.body, "%s:\n", stepL)
			cur2 := e.nextReg()
			nxt := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = load i64, ptr %s, align 8\n", cur2, vAddr)
			fmt.Fprintf(&e.body, "  %s = add nsw i64 %s, 1\n", nxt, cur2)
			fmt.Fprintf(&e.body, "  store i64 %s, ptr %s, align 8\n", nxt, vAddr)
			fmt.Fprintf(&e.body, "  br label %%%s\n%s:\n", condL, endL)
			e.terminated = false
		}
		return "", "void"

	case *ast.WithExpr:
		return e.emitBlock(x.Body)
	case *ast.BlockExpr:
		return e.emitBlock(x)
	}
	return "0", "i64"
}

func (e *emitter) exprProducesLLVMVal(ex ast.Expr) bool {
	switch x := ex.(type) {
	case *ast.AssignExpr, *ast.WhileExpr, *ast.LoopExpr, *ast.ForExpr,
		*ast.ReturnExpr, *ast.BreakExpr, *ast.ContinueExpr, *ast.BecomeExpr:
		return false
	case *ast.CallExpr:
		if id, ok := x.Callee.(*ast.IdentExpr); ok {
			return e.fnRetTy[id.Name] != "void" && id.Name != "println" && id.Name != "eprintln" && id.Name != "print"
		}
	}
	return true
}

func (e *emitter) emitMethodCall(x *ast.MethodCallExpr) (string, string) {
	if id, ok := x.Receiver.(*ast.IdentExpr); ok {
		_, isLoc := e.locals[id.Name]
		_, isGlob := e.globalTy[id.Name]
		if !isLoc && !isGlob {
			switch id.Name {
			case "Vec":
				capV := "16"
				if len(x.Args) > 0 {
					capV, _ = e.emitExpr(x.Args[0].Val)
				}
				r := e.nextReg()
				fmt.Fprintf(&e.body, "  %s = call ptr @ichor_vec_new(i64 %s)\n", r, capV)
				return r, "ptr"
			case "Bytes":
				if x.Method == "zeroed" {
					n, _ := e.emitExpr(x.Args[0].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call ptr @ichor_bytes_zeroed(i64 %s)\n", r, n)
					return r, "ptr"
				}
				capV := "16"
				if len(x.Args) > 0 {
					capV, _ = e.emitExpr(x.Args[0].Val)
				}
				r := e.nextReg()
				fmt.Fprintf(&e.body, "  %s = call ptr @ichor_bytes_new(i64 %s)\n", r, capV)
				return r, "ptr"
			case "StrVec":
				capV := "16"
				if len(x.Args) > 0 {
					capV, _ = e.emitExpr(x.Args[0].Val)
				}
				r := e.nextReg()
				fmt.Fprintf(&e.body, "  %s = call ptr @ichor_strvec_new(i64 %s)\n", r, capV)
				return r, "ptr"
			case "StrMap":
				capV := "32"
				if len(x.Args) > 0 {
					capV, _ = e.emitExpr(x.Args[0].Val)
				}
				r := e.nextReg()
				fmt.Fprintf(&e.body, "  %s = call ptr @ichor_strmap_new(i64 %s)\n", r, capV)
				return r, "ptr"
			case "StringBuilder":
				capV := "128"
				if len(x.Args) > 0 {
					capV, _ = e.emitExpr(x.Args[0].Val)
				}
				r := e.nextReg()
				fmt.Fprintf(&e.body, "  %s = call ptr @ichor_sb_new(i64 %s)\n", r, capV)
				return r, "ptr"
			case "Map", "HashMap":
				capV := "16"
				if len(x.Args) > 0 {
					capV, _ = e.emitExpr(x.Args[0].Val)
				}
				r := e.nextReg()
				fmt.Fprintf(&e.body, "  %s = call ptr @ichor_map_new(i64 %s)\n", r, capV)
				return r, "ptr"
			case "BinaryHeap":
				capV := "16"
				if len(x.Args) > 0 {
					capV, _ = e.emitExpr(x.Args[0].Val)
				}
				r := e.nextReg()
				fmt.Fprintf(&e.body, "  %s = call ptr @ichor_heap_new(i64 %s)\n", r, capV)
				return r, "ptr"
			case "Arena":
				r := e.nextReg()
				fmt.Fprintf(&e.body, "  %s = call ptr @ichor_arena_new(i64 65536)\n", r)
				return r, "ptr"
			case "sort":
				v, _ := e.emitExpr(x.Args[0].Val)
				if x.Method == "asc" {
					fmt.Fprintf(&e.body, "  call void @ichor_sort_asc(ptr %s)\n", v)
					return "", "void"
				}
				if x.Method == "desc" {
					fmt.Fprintf(&e.body, "  call void @ichor_sort_desc(ptr %s)\n", v)
					return "", "void"
				}
				r := e.nextReg()
				fmt.Fprintf(&e.body, "  %s = call i64 @ichor_sort_is_sorted(ptr %s)\n", r, v)
				return r, "i64"
			case "hash":
				if x.Method == "crc32c_bytes" {
					v, _ := e.emitExpr(x.Args[0].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call i64 @ichor_crc32c_bytes(ptr %s)\n", r, v)
					return r, "i64"
				}
				if x.Method == "wyhash_u64" {
					v, _ := e.emitExpr(x.Args[0].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call i64 @ichor_wyhash_u64(i64 %s)\n", r, v)
					return r, "i64"
				}
			case "crypto":
				if x.Method == "sha256_bytes" {
					v, _ := e.emitExpr(x.Args[0].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call ptr @ichor_sha256_bytes(ptr %s)\n", r, v)
					return r, "ptr"
				}
				if x.Method == "sha256_str" {
					v, _ := e.emitExpr(x.Args[0].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call ptr @ichor_sha256_str(ptr %s)\n", r, v)
					return r, "ptr"
				}
			case "enc":
				if x.Method == "base64_encode_bytes" {
					v, _ := e.emitExpr(x.Args[0].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call ptr @ichor_base64_encode_bytes(ptr %s)\n", r, v)
					return r, "ptr"
				}
				if x.Method == "base64_decode" {
					v, _ := e.emitExpr(x.Args[0].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call ptr @ichor_base64_decode_to_bytes(ptr %s)\n", r, v)
					return r, "ptr"
				}
			case "json", "JsonDoc":
				if x.Method == "parse" {
					v, _ := e.emitExpr(x.Args[0].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call ptr @ichor_json_parse(ptr %s)\n", r, v)
					return r, "ptr"
				}
			case "str":
				switch x.Method {
				case "len":
					a0, _ := e.emitExpr(x.Args[0].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call i64 @ichor_str_len(ptr %s)\n", r, a0)
					return r, "i64"
				case "eq":
					a0, _ := e.emitExpr(x.Args[0].Val)
					a1, _ := e.emitExpr(x.Args[1].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call i64 @ichor_str_eq(ptr %s, ptr %s)\n", r, a0, a1)
					return r, "i64"
				case "byte_at":
					a0, _ := e.emitExpr(x.Args[0].Val)
					a1, _ := e.emitExpr(x.Args[1].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call i64 @ichor_str_byte_at(ptr %s, i64 %s)\n", r, a0, a1)
					return r, "i64"
				case "slice":
					a0, _ := e.emitExpr(x.Args[0].Val)
					a1, _ := e.emitExpr(x.Args[1].Val)
					a2, _ := e.emitExpr(x.Args[2].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call ptr @ichor_str_slice(ptr %s, i64 %s, i64 %s)\n", r, a0, a1, a2)
					return r, "ptr"
				case "concat":
					a0, _ := e.emitExpr(x.Args[0].Val)
					a1, _ := e.emitExpr(x.Args[1].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call ptr @ichor_str_concat(ptr %s, ptr %s)\n", r, a0, a1)
					return r, "ptr"
				case "contains":
					a0, _ := e.emitExpr(x.Args[0].Val)
					a1, _ := e.emitExpr(x.Args[1].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call i64 @ichor_str_contains(ptr %s, ptr %s)\n", r, a0, a1)
					return r, "i64"
				case "starts_with":
					a0, _ := e.emitExpr(x.Args[0].Val)
					a1, _ := e.emitExpr(x.Args[1].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call i64 @ichor_str_starts_with(ptr %s, ptr %s)\n", r, a0, a1)
					return r, "i64"
				case "ends_with":
					a0, _ := e.emitExpr(x.Args[0].Val)
					a1, _ := e.emitExpr(x.Args[1].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call i64 @ichor_str_ends_with(ptr %s, ptr %s)\n", r, a0, a1)
					return r, "i64"
				case "find":
					a0, _ := e.emitExpr(x.Args[0].Val)
					a1, _ := e.emitExpr(x.Args[1].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call i64 @ichor_str_find(ptr %s, ptr %s)\n", r, a0, a1)
					return r, "i64"
				case "from_i64":
					a0, _ := e.emitExpr(x.Args[0].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call ptr @ichor_str_from_i64(i64 %s)\n", r, a0)
					return r, "ptr"
				case "parse_i64":
					a0, _ := e.emitExpr(x.Args[0].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call i64 @ichor_str_parse_i64(ptr %s)\n", r, a0)
					return r, "i64"
				}
			case "fs":
				switch x.Method {
				case "read_text":
					a0, _ := e.emitExpr(x.Args[0].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call ptr @ichor_fs_read_text(ptr %s)\n", r, a0)
					return r, "ptr"
				case "write_text":
					a0, _ := e.emitExpr(x.Args[0].Val)
					a1, _ := e.emitExpr(x.Args[1].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call i64 @ichor_fs_write_text(ptr %s, ptr %s)\n", r, a0, a1)
					return r, "i64"
				case "exists":
					a0, _ := e.emitExpr(x.Args[0].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call i64 @ichor_fs_exists(ptr %s)\n", r, a0)
					return r, "i64"
				}
			case "sys":
				switch x.Method {
				case "argc":
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call i64 @ichor_sys_argc()\n", r)
					return r, "i64"
				case "arg":
					a0, _ := e.emitExpr(x.Args[0].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call ptr @ichor_sys_arg(i64 %s)\n", r, a0)
					return r, "ptr"
				case "exec":
					a0, _ := e.emitExpr(x.Args[0].Val)
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call i64 @ichor_sys_exec(ptr %s)\n", r, a0)
					return r, "i64"
				case "exit":
					a0, _ := e.emitExpr(x.Args[0].Val)
					fmt.Fprintf(&e.body, "  call void @ichor_sys_exit(i64 %s)\n  unreachable\n", a0)
					e.terminated = true
					return "", "void"
				}
			case "time":
				if x.Method == "now_ns" {
					r := e.nextReg()
					fmt.Fprintf(&e.body, "  %s = call i64 @ichor_time_now_ns()\n", r)
					return r, "i64"
				}
			}
		}
	}

	rv, _ := e.emitExpr(x.Receiver)
	kind := e.inferExprKind(x.Receiver)
	if kind == "" {
		kind = "vec"
	}

	switch kind {
	case "vec":
		switch x.Method {
		case "push":
			// INLINE 5-instruction fast path for Vec.push (zero function call overhead on hot loops!)
			a0, _ := e.emitExpr(x.Args[0].Val)
			lp := e.nextReg()
			cp := e.nextReg()
			lv := e.nextReg()
			cv := e.nextReg()
			full := e.nextReg()
			growL := e.nextLabel("vgrow")
			putL := e.nextLabel("vput")
			fmt.Fprintf(&e.body, "  %s = getelementptr inbounds %%struct.IchorVec, ptr %s, i32 0, i32 1\n", lp, rv)
			fmt.Fprintf(&e.body, "  %s = getelementptr inbounds %%struct.IchorVec, ptr %s, i32 0, i32 2\n", cp, rv)
			fmt.Fprintf(&e.body, "  %s = load i64, ptr %s, align 8\n", lv, lp)
			fmt.Fprintf(&e.body, "  %s = load i64, ptr %s, align 8\n", cv, cp)
			fmt.Fprintf(&e.body, "  %s = icmp eq i64 %s, %s\n", full, lv, cv)
			fmt.Fprintf(&e.body, "  br i1 %s, label %%%s, label %%%s\n%s:\n", full, growL, putL, growL)
			fmt.Fprintf(&e.body, "  call void @ichor_vec_grow(ptr %s)\n  br label %%%s\n%s:\n", rv, putL, putL)
			dp := e.nextReg()
			data := e.nextReg()
			ep := e.nextReg()
			nl := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = getelementptr inbounds %%struct.IchorVec, ptr %s, i32 0, i32 0\n", dp, rv)
			fmt.Fprintf(&e.body, "  %s = load ptr, ptr %s, align 8\n", data, dp)
			fmt.Fprintf(&e.body, "  %s = getelementptr inbounds i64, ptr %s, i64 %s\n", ep, data, lv)
			fmt.Fprintf(&e.body, "  store i64 %s, ptr %s, align 8\n", a0, ep)
			fmt.Fprintf(&e.body, "  %s = add nsw i64 %s, 1\n", nl, lv)
			fmt.Fprintf(&e.body, "  store i64 %s, ptr %s, align 8\n", nl, lp)
			return "", "void"
		case "pop":
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = call i64 @ichor_vec_pop(ptr %s)\n", r, rv)
			return r, "i64"
		case "len":
			lp := e.nextReg()
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = getelementptr inbounds %%struct.IchorVec, ptr %s, i32 0, i32 1\n", lp, rv)
			fmt.Fprintf(&e.body, "  %s = load i64, ptr %s, align 8\n", r, lp)
			return r, "i64"
		case "clear":
			fmt.Fprintf(&e.body, "  call void @ichor_vec_clear(ptr %s)\n", rv)
			return "", "void"
		}
	case "bytes":
		switch x.Method {
		case "push":
			a0, _ := e.emitExpr(x.Args[0].Val)
			fmt.Fprintf(&e.body, "  call void @ichor_bytes_push(ptr %s, i64 %s)\n", rv, a0)
			return "", "void"
		case "len":
			lp := e.nextReg()
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = getelementptr inbounds %%struct.IchorBytes, ptr %s, i32 0, i32 1\n", lp, rv)
			fmt.Fprintf(&e.body, "  %s = load i64, ptr %s, align 8\n", r, lp)
			return r, "i64"
		}
	case "strvec":
		switch x.Method {
		case "push":
			a0, _ := e.emitExpr(x.Args[0].Val)
			fmt.Fprintf(&e.body, "  call void @ichor_strvec_push(ptr %s, ptr %s)\n", rv, a0)
			return "", "void"
		case "pop":
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = call ptr @ichor_strvec_pop(ptr %s)\n", r, rv)
			return r, "ptr"
		case "get":
			a0, _ := e.emitExpr(x.Args[0].Val)
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = call ptr @ichor_strvec_get(ptr %s, i64 %s)\n", r, rv, a0)
			return r, "ptr"
		case "set":
			a0, _ := e.emitExpr(x.Args[0].Val)
			a1, _ := e.emitExpr(x.Args[1].Val)
			fmt.Fprintf(&e.body, "  call void @ichor_strvec_set(ptr %s, i64 %s, ptr %s)\n", rv, a0, a1)
			return "", "void"
		case "len":
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = call i64 @ichor_strvec_len(ptr %s)\n", r, rv)
			return r, "i64"
		case "clear":
			fmt.Fprintf(&e.body, "  call void @ichor_strvec_clear(ptr %s)\n", rv)
			return "", "void"
		}
	case "strmap":
		switch x.Method {
		case "insert":
			k, _ := e.emitExpr(x.Args[0].Val)
			v, _ := e.emitExpr(x.Args[1].Val)
			fmt.Fprintf(&e.body, "  call void @ichor_strmap_insert(ptr %s, ptr %s, i64 %s)\n", rv, k, v)
			return "", "void"
		case "get_or":
			k, _ := e.emitExpr(x.Args[0].Val)
			d, _ := e.emitExpr(x.Args[1].Val)
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = call i64 @ichor_strmap_get_or(ptr %s, ptr %s, i64 %s)\n", r, rv, k, d)
			return r, "i64"
		case "contains":
			k, _ := e.emitExpr(x.Args[0].Val)
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = call i64 @ichor_strmap_contains(ptr %s, ptr %s)\n", r, rv, k)
			return r, "i64"
		case "clear":
			fmt.Fprintf(&e.body, "  call void @ichor_strmap_clear(ptr %s)\n", rv)
			return "", "void"
		}
	case "sb":
		switch x.Method {
		case "push_str":
			a0, _ := e.emitExpr(x.Args[0].Val)
			fmt.Fprintf(&e.body, "  call void @ichor_sb_push_str(ptr %s, ptr %s)\n", rv, a0)
			return "", "void"
		case "push_slice":
			a0, _ := e.emitExpr(x.Args[0].Val)
			a1, _ := e.emitExpr(x.Args[1].Val)
			a2, _ := e.emitExpr(x.Args[2].Val)
			fmt.Fprintf(&e.body, "  call void @ichor_sb_push_slice(ptr %s, ptr %s, i64 %s, i64 %s)\n", rv, a0, a1, a2)
			return "", "void"
		case "push_byte":
			a0, _ := e.emitExpr(x.Args[0].Val)
			fmt.Fprintf(&e.body, "  call void @ichor_sb_push_byte(ptr %s, i64 %s)\n", rv, a0)
			return "", "void"
		case "push_i64":
			a0, _ := e.emitExpr(x.Args[0].Val)
			fmt.Fprintf(&e.body, "  call void @ichor_sb_push_i64(ptr %s, i64 %s)\n", rv, a0)
			return "", "void"
		case "len":
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = call i64 @ichor_sb_len(ptr %s)\n", r, rv)
			return r, "i64"
		case "finish":
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = call ptr @ichor_sb_finish(ptr %s)\n", r, rv)
			return r, "ptr"
		case "clear":
			fmt.Fprintf(&e.body, "  call void @ichor_sb_clear(ptr %s)\n", rv)
			return "", "void"
		}
	case "map":
		switch x.Method {
		case "insert":
			k, _ := e.emitExpr(x.Args[0].Val)
			v, _ := e.emitExpr(x.Args[1].Val)
			fmt.Fprintf(&e.body, "  call void @ichor_map_insert(ptr %s, i64 %s, i64 %s)\n", rv, k, v)
			return "", "void"
		case "get_or":
			k, _ := e.emitExpr(x.Args[0].Val)
			d, _ := e.emitExpr(x.Args[1].Val)
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = call i64 @ichor_map_get_or(ptr %s, i64 %s, i64 %s)\n", r, rv, k, d)
			return r, "i64"
		case "contains":
			k, _ := e.emitExpr(x.Args[0].Val)
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = call i64 @ichor_map_contains(ptr %s, i64 %s)\n", r, rv, k)
			return r, "i64"
		case "remove":
			k, _ := e.emitExpr(x.Args[0].Val)
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = call i64 @ichor_map_remove(ptr %s, i64 %s)\n", r, rv, k)
			return r, "i64"
		case "len":
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = call i64 @ichor_map_len(ptr %s)\n", r, rv)
			return r, "i64"
		}
	case "heap":
		switch x.Method {
		case "push":
			v, _ := e.emitExpr(x.Args[0].Val)
			fmt.Fprintf(&e.body, "  call void @ichor_heap_push(ptr %s, i64 %s)\n", rv, v)
			return "", "void"
		case "pop":
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = call i64 @ichor_heap_pop(ptr %s)\n", r, rv)
			return r, "i64"
		case "len":
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = call i64 @ichor_heap_len(ptr %s)\n", r, rv)
			return r, "i64"
		}
	case "jsondoc":
		switch x.Method {
		case "is_valid":
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = call i64 @ichor_json_is_valid(ptr %s)\n", r, rv)
			return r, "i64"
		case "len":
			r := e.nextReg()
			fmt.Fprintf(&e.body, "  %s = call i64 @ichor_json_len(ptr %s)\n", r, rv)
			return r, "i64"
		}
	}
	return "0", "i64"
}

// CompileToBinary compiles LLVM IR + cached `ichor_rt.o` (with native CPU SIMD/Crypto flags!)
// into a lean, dead-stripped native executable using `clang`.
func CompileToBinary(irText string, rtHeader, rtSource []byte, outBin string, release bool) error {
	clangPath, err := exec.LookPath("clang")
	if err != nil {
		return fmt.Errorf("clang not found in PATH")
	}
	cacheDir := filepath.Join(os.TempDir(), "ichor-build-cache-v2")
	_ = os.MkdirAll(cacheDir, 0755)

	archFlag := "-mcpu=native"
	if runtime.GOARCH == "amd64" {
		archFlag = "-march=native"
	}
	rtHash := sha256.Sum256(append(append([]byte(archFlag), rtHeader...), rtSource...))
	rtObj := filepath.Join(cacheDir, "ichor_rt_"+hex.EncodeToString(rtHash[:8])+".o")
	if _, err := os.Stat(rtObj); err != nil {
		hPath := filepath.Join(cacheDir, "ichor_rt.h")
		cPath := filepath.Join(cacheDir, "ichor_rt.c")
		_ = os.WriteFile(hPath, rtHeader, 0644)
		_ = os.WriteFile(cPath, rtSource, 0644)
		cmd := exec.Command(clangPath, "-O3", archFlag, "-ffunction-sections", "-fdata-sections", "-c", cPath, "-I"+cacheDir, "-o", rtObj)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("failed compiling ichor runtime: %v\n%s", err, string(out))
		}
	}

	irHash := sha256.Sum256([]byte(irText))
	llPath := filepath.Join(cacheDir, "prog_"+hex.EncodeToString(irHash[:8])+".ll")
	if err := os.WriteFile(llPath, []byte(irText), 0644); err != nil {
		return err
	}

	optFlag := "-O0"
	if release {
		optFlag = "-O3"
	}
	gcFlag := "-Wl,--gc-sections"
	if runtime.GOOS == "darwin" {
		gcFlag = "-Wl,-dead_strip"
	}
	cmd := exec.Command(clangPath, optFlag, archFlag, gcFlag, "-Wno-override-module", llPath, rtObj, "-o", outBin)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("clang failed compiling LLVM IR: %v\n%s", err, string(out))
	}
	return nil
}
