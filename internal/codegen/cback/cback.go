package cback

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"ichor/internal/ast"
	"ichor/internal/checker"
	"ichor/internal/lexer"
	"ichor/internal/octagon"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Emit generates clean, high-performance C11 code linked against `ichor_rt.h`,
// using Octagon DBM proof certificates to emit unchecked `ichor_vec_get_unchecked`!
func Emit(chk *checker.Result, proofs *octagon.ProofTable) string {
	e := &emitter{
		chk:       chk,
		proofs:    proofs,
		localKind: map[string]string{},
	}
	return e.emitModule()
}

type emitter struct {
	chk       *checker.Result
	proofs    *octagon.ProofTable
	localKind map[string]string
	curFn     *ast.FnDecl
}

func (e *emitter) cType(te ast.TypeExpr) string {
	if te == nil {
		return "void"
	}
	if nt, ok := te.(*ast.NamedType); ok && len(nt.Path) > 0 {
		switch nt.Path[len(nt.Path)-1] {
		case "f64", "f32":
			return "double"
		case "Vec":
			return "IchorVec *"
		case "Map":
			return "IchorMap *"
		case "BinaryHeap":
			return "IchorHeap *"
		case "Arena":
			return "IchorArena *"
		case "str":
			return "const char *"
		default:
			return "int64_t"
		}
	}
	return "int64_t"
}

func (e *emitter) emitModule() string {
	var sb strings.Builder
	sb.WriteString("#include \"ichor_rt.h\"\n#include <stdio.h>\n#include <stdlib.h>\n\n")

	var fns []*ast.FnDecl
	for _, mk := range e.chk.Program.Order {
		f := e.chk.Program.Modules[mk].File
		for _, it := range f.Items {
			if sd, ok := it.(*ast.StructDecl); ok {
				fmt.Fprintf(&sb, "typedef struct %s {\n", sd.Name)
				for _, fl := range sd.Fields {
					fmt.Fprintf(&sb, "    %s %s;\n", e.cType(fl.Type), fl.Name)
				}
				fmt.Fprintf(&sb, "} %s;\n\n", sd.Name)
			}
			if fn, ok := it.(*ast.FnDecl); ok && (fn.Body != nil || fn.ExprBody != nil) {
				fns = append(fns, fn)
			}
		}
	}
	// Forward declarations
	for _, fn := range fns {
		if fn.Name == "main" {
			continue
		}
		fmt.Fprintf(&sb, "static %s ichor_fn_%s(", e.cType(fn.RetType), fn.Name)
		for i, pr := range fn.Params {
			if i > 0 {
				sb.WriteString(", ")
			}
			fmt.Fprintf(&sb, "%s %s", e.cType(pr.Type), pr.Name)
		}
		sb.WriteString(");\n")
	}
	sb.WriteByte('\n')

	for _, fn := range fns {
		e.curFn = fn
		e.localKind = map[string]string{}
		if fn.Name == "main" {
			sb.WriteString("int main(void) {\n")
		} else {
			fmt.Fprintf(&sb, "static %s ichor_fn_%s(", e.cType(fn.RetType), fn.Name)
			for i, pr := range fn.Params {
				if i > 0 {
					sb.WriteString(", ")
				}
				ct := e.cType(pr.Type)
				fmt.Fprintf(&sb, "%s %s", ct, pr.Name)
				e.localKind[pr.Name] = ct
			}
			sb.WriteString(") {\n")
		}
		if fn.ExprBody != nil {
			fmt.Fprintf(&sb, "    return %s;\n", e.emitExpr(fn.ExprBody))
		} else if fn.Body != nil {
			e.emitBlock(&sb, fn.Body, fn.RetType != nil || fn.Name == "main")
		}
		if fn.Name == "main" && (fn.Body == nil || fn.Body.Tail == nil) {
			sb.WriteString("    return 0;\n")
		}
		sb.WriteString("}\n\n")
	}
	return sb.String()
}

func (e *emitter) emitBlock(sb *strings.Builder, b *ast.BlockExpr, returnTail bool) {
	for _, s := range b.Stmts {
		e.emitStmt(sb, s)
	}
	if b.Tail != nil {
		if returnTail {
			if e.curFn != nil && e.curFn.Name == "main" {
				fmt.Fprintf(sb, "    return (int)(%s);\n", e.emitExpr(b.Tail))
			} else {
				fmt.Fprintf(sb, "    return %s;\n", e.emitExpr(b.Tail))
			}
		} else {
			e.emitStmtExpr(sb, b.Tail)
		}
	}
}

func (e *emitter) emitStmt(sb *strings.Builder, s ast.Stmt) {
	switch x := s.(type) {
	case *ast.LetStmt:
		if x.Value == nil {
			return
		}
		if idp, ok := x.Pat.(*ast.IdentPat); ok {
			ct := "int64_t"
			if x.Type != nil {
				ct = e.cType(x.Type)
			} else if mc, ok2 := x.Value.(*ast.MethodCallExpr); ok2 {
				if id, ok3 := mc.Receiver.(*ast.IdentExpr); ok3 {
					switch id.Name {
					case "Vec":
						ct = "IchorVec *"
					case "Map":
						ct = "IchorMap *"
					case "BinaryHeap":
						ct = "IchorHeap *"
					case "Arena":
						ct = "IchorArena *"
					}
				}
			} else if _, ok2 := x.Value.(*ast.FloatLitExpr); ok2 {
				ct = "double"
			} else if _, ok2 := x.Value.(*ast.StrLitExpr); ok2 {
				ct = "const char *"
			}
			e.localKind[idp.Name] = ct
			fmt.Fprintf(sb, "    %s %s = %s;\n", ct, idp.Name, e.emitExpr(x.Value))
		} else {
			fmt.Fprintf(sb, "    (void)(%s);\n", e.emitExpr(x.Value))
		}
	case *ast.ExprStmt:
		e.emitStmtExpr(sb, x.Expr)
	case *ast.AssertStmt:
		fmt.Fprintf(sb, "    ichor_assert(%s);\n", e.emitExpr(x.Cond))
	case *ast.CheckStmt:
		fmt.Fprintf(sb, "    if (!(%s)) { %s; }\n", e.emitExpr(x.Cond), e.emitExpr(x.Else))
	}
}

func (e *emitter) emitStmtExpr(sb *strings.Builder, ex ast.Expr) {
	switch x := ex.(type) {
	case *ast.IfExpr:
		fmt.Fprintf(sb, "    if (%s) {\n", e.emitExpr(x.Cond))
		e.emitBlock(sb, x.Then, false)
		if x.Else != nil {
			sb.WriteString("    } else {\n")
			if eb, ok := x.Else.(*ast.BlockExpr); ok {
				e.emitBlock(sb, eb, false)
			} else {
				e.emitStmtExpr(sb, x.Else)
			}
		}
		sb.WriteString("    }\n")
	case *ast.WhileExpr:
		fmt.Fprintf(sb, "    while (%s) {\n", e.emitExpr(x.Cond))
		e.emitBlock(sb, x.Body, false)
		sb.WriteString("    }\n")
	case *ast.ForExpr:
		if bin, ok := x.Iter.(*ast.BinaryExpr); ok && (bin.Op == lexer.DotDot || bin.Op == lexer.DotDotEq) {
			cmp := "<"
			if bin.Op == lexer.DotDotEq {
				cmp = "<="
			}
			fmt.Fprintf(sb, "    for (int64_t %s = %s, __end_%s = %s; %s %s __end_%s; %s++) {\n",
				x.Var, e.emitExpr(bin.Left), x.Var, e.emitExpr(bin.Right), x.Var, cmp, x.Var, x.Var)
			e.emitBlock(sb, x.Body, false)
			sb.WriteString("    }\n")
		}
	case *ast.ReturnExpr:
		if x.Value != nil {
			fmt.Fprintf(sb, "    return %s;\n", e.emitExpr(x.Value))
		} else {
			sb.WriteString("    return;\n")
		}
	case *ast.BecomeExpr:
		if call, ok := x.Call.(*ast.CallExpr); ok {
			fmt.Fprintf(sb, "    return %s;\n", e.emitExpr(call))
		}
	default:
		fmt.Fprintf(sb, "    %s;\n", e.emitExpr(ex))
	}
}

func (e *emitter) emitExpr(ex ast.Expr) string {
	switch x := ex.(type) {
	case *ast.IntLitExpr:
		return fmt.Sprintf("%dLL", x.Value)
	case *ast.DurationLitExpr:
		return fmt.Sprintf("%dLL", x.Nanos)
	case *ast.FloatLitExpr:
		return fmt.Sprintf("%g", x.Value)
	case *ast.BoolLitExpr:
		if x.Value {
			return "1"
		}
		return "0"
	case *ast.StrLitExpr:
		return fmt.Sprintf("%q", x.Value)
	case *ast.IdentExpr:
		return x.Name
	case *ast.UnaryExpr:
		return fmt.Sprintf("(%s%s)", x.Op.String(), e.emitExpr(x.Expr))
	case *ast.BinaryExpr:
		return fmt.Sprintf("(%s %s %s)", e.emitExpr(x.Left), x.Op.String(), e.emitExpr(x.Right))
	case *ast.AssignExpr:
		if ix, ok := x.Target.(*ast.IndexExpr); ok {
			fn := "ichor_vec_set_checked"
			if e.proofs != nil && e.proofs.Bounds[ix] != nil {
				fn = "ichor_vec_set_unchecked"
			}
			return fmt.Sprintf("%s(%s, %s, %s)", fn, e.emitExpr(ix.Object), e.emitExpr(ix.Index), e.emitExpr(x.Value))
		}
		return fmt.Sprintf("(%s %s %s)", e.emitExpr(x.Target), x.Op.String(), e.emitExpr(x.Value))
	case *ast.IndexExpr:
		fn := "ichor_vec_get_checked"
		if e.proofs != nil && e.proofs.Bounds[x] != nil {
			fn = "ichor_vec_get_unchecked"
		}
		return fmt.Sprintf("%s(%s, %s)", fn, e.emitExpr(x.Object), e.emitExpr(x.Index))
	case *ast.CallExpr:
		if id, ok := x.Callee.(*ast.IdentExpr); ok {
			if id.Name == "println" && len(x.Args) == 1 {
				if sl, ok2 := x.Args[0].Val.(*ast.StrLitExpr); ok2 {
					return fmt.Sprintf("ichor_println_str(%q, %d)", sl.Value, len(sl.Value))
				}
				return fmt.Sprintf("ichor_println_i64(%s)", e.emitExpr(x.Args[0].Val))
			}
			if e.chk != nil {
				if _, isRef := e.chk.Refined[id.Name]; isRef && len(x.Args) == 1 {
					return e.emitExpr(x.Args[0].Val)
				}
			}
			args := make([]string, len(x.Args))
			for i, a := range x.Args {
				args[i] = e.emitExpr(a.Val)
			}
			return fmt.Sprintf("ichor_fn_%s(%s)", id.Name, strings.Join(args, ", "))
		}
	case *ast.MethodCallExpr:
		if id, ok := x.Receiver.(*ast.IdentExpr); ok {
			switch id.Name {
			case "Vec":
				c := "16"
				if len(x.Args) > 0 {
					c = e.emitExpr(x.Args[0].Val)
				}
				return fmt.Sprintf("ichor_vec_new(%s)", c)
			case "Map":
				c := "16"
				if len(x.Args) > 0 {
					c = e.emitExpr(x.Args[0].Val)
				}
				return fmt.Sprintf("ichor_map_new(%s)", c)
			case "BinaryHeap":
				c := "16"
				if len(x.Args) > 0 {
					c = e.emitExpr(x.Args[0].Val)
				}
				return fmt.Sprintf("ichor_heap_new(%s)", c)
			case "Arena":
				return "ichor_arena_new(65536)"
			case "sort":
				if x.Method == "asc" {
					return fmt.Sprintf("ichor_sort_asc(%s)", e.emitExpr(x.Args[0].Val))
				}
				if x.Method == "desc" {
					return fmt.Sprintf("ichor_sort_desc(%s)", e.emitExpr(x.Args[0].Val))
				}
				return fmt.Sprintf("ichor_sort_is_sorted(%s)", e.emitExpr(x.Args[0].Val))
			case "hash":
				if x.Method == "wyhash_u64" {
					return fmt.Sprintf("(int64_t)ichor_wyhash_u64((uint64_t)(%s))", e.emitExpr(x.Args[0].Val))
				}
			case "time":
				if x.Method == "now_ns" {
					return "ichor_time_now_ns()"
				}
			}
		}
		recv := e.emitExpr(x.Receiver)
		kind := "IchorVec *"
		if id, ok := x.Receiver.(*ast.IdentExpr); ok && e.localKind[id.Name] != "" {
			kind = e.localKind[id.Name]
		}
		switch kind {
		case "IchorVec *":
			switch x.Method {
			case "push":
				return fmt.Sprintf("ichor_vec_push_fast(%s, %s)", recv, e.emitExpr(x.Args[0].Val))
			case "pop":
				return fmt.Sprintf("ichor_vec_pop(%s)", recv)
			case "len":
				return fmt.Sprintf("(%s)->len", recv)
			case "clear":
				return fmt.Sprintf("ichor_vec_clear(%s)", recv)
			}
		case "IchorMap *":
			switch x.Method {
			case "insert":
				return fmt.Sprintf("ichor_map_insert(%s, %s, %s)", recv, e.emitExpr(x.Args[0].Val), e.emitExpr(x.Args[1].Val))
			case "get_or":
				return fmt.Sprintf("ichor_map_get_or(%s, %s, %s)", recv, e.emitExpr(x.Args[0].Val), e.emitExpr(x.Args[1].Val))
			case "contains":
				return fmt.Sprintf("ichor_map_contains(%s, %s)", recv, e.emitExpr(x.Args[0].Val))
			case "remove":
				return fmt.Sprintf("ichor_map_remove(%s, %s)", recv, e.emitExpr(x.Args[0].Val))
			case "len":
				return fmt.Sprintf("ichor_map_len(%s)", recv)
			}
		case "IchorHeap *":
			switch x.Method {
			case "push":
				return fmt.Sprintf("ichor_heap_push(%s, %s)", recv, e.emitExpr(x.Args[0].Val))
			case "pop":
				return fmt.Sprintf("ichor_heap_pop(%s)", recv)
			case "len":
				return fmt.Sprintf("ichor_heap_len(%s)", recv)
			}
		}
	case *ast.IfExpr:
		if x.Else != nil && x.Then.Tail != nil {
			elseStr := e.emitExpr(x.Else)
			if eb, ok := x.Else.(*ast.BlockExpr); ok && eb.Tail != nil {
				elseStr = e.emitExpr(eb.Tail)
			}
			return fmt.Sprintf("((%s) ? (%s) : (%s))", e.emitExpr(x.Cond), e.emitExpr(x.Then.Tail), elseStr)
		}
	case *ast.BecomeExpr:
		if call, ok := x.Call.(*ast.CallExpr); ok {
			return e.emitExpr(call)
		}
	case *ast.ReturnExpr:
		if x.Value != nil {
			return fmt.Sprintf("return %s", e.emitExpr(x.Value))
		}
		return "return"
	}
	return "0"
}

// CompileToBinary compiles generated C11 + `ichor_rt.c` using `cc` / `gcc` / `clang`.
func CompileToBinary(cSrc string, rtHeader, rtSource []byte, outBin string, release bool) error {
	cc := ""
	for _, cand := range []string{"clang", "gcc", "cc"} {
		if p, err := exec.LookPath(cand); err == nil {
			cc = p
			break
		}
	}
	if cc == "" {
		return fmt.Errorf("no C compiler (clang/gcc/cc) found in PATH")
	}
	cacheDir := filepath.Join(os.TempDir(), "ichor-build-cache")
	_ = os.MkdirAll(cacheDir, 0755)
	_ = os.WriteFile(filepath.Join(cacheDir, "ichor_rt.h"), rtHeader, 0644)
	rtPath := filepath.Join(cacheDir, "ichor_rt.c")
	_ = os.WriteFile(rtPath, rtSource, 0644)

	h := sha256.Sum256([]byte(cSrc))
	srcPath := filepath.Join(cacheDir, "prog_"+hex.EncodeToString(h[:8])+".c")
	if err := os.WriteFile(srcPath, []byte(cSrc), 0644); err != nil {
		return err
	}
	opt := "-O0"
	if release {
		opt = "-O3"
	}
	cmd := exec.Command(cc, opt, "-std=c11", "-I"+cacheDir, srcPath, rtPath, "-o", outBin)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s failed: %v\n%s", cc, err, string(out))
	}
	return nil
}
