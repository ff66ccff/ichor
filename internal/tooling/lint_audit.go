package tooling

import (
	"fmt"
	"ichor/internal/ast"
	"ichor/internal/checker"
	"ichor/internal/diag"
	"ichor/internal/module"
	"sort"
	"strings"
)

// Lint runs a real multi-rule semantic linter over the checked program:
//  1. unused_variable     — local `let`/`var` never read (unless prefixed with `_`)
//  2. unneeded_mut        — `var x = ...` that is never mutated (`let` suffices)
//  3. unreachable_code    — statements appearing after `return` / `throw` / `become` / `break`
//  4. empty_fn_body       — empty non-trait function body
//  5. unused_import       — `use` module alias never referenced
//  6. broad_io_capability — function requesting coarse `IO` instead of least-privilege effects
func Lint(prog *module.Program, chk *checker.Result, bag *diag.Bag) {
	entry := prog.Modules[prog.EntryKey]
	if entry == nil {
		return
	}
	f := entry.File
	// Collect referenced identifiers across file for unused_import check
	usedIdents := map[string]bool{}
	for _, it := range f.Items {
		collectIdentsItem(it, usedIdents)
	}
	for _, it := range f.Items {
		switch d := it.(type) {
		case *ast.UseDecl:
			if !d.Glob && len(d.Items) == 0 && len(d.Path) > 0 {
				alias := d.Path[len(d.Path)-1]
				if d.Alias != "" {
					alias = d.Alias
				}
				if !usedIdents[alias] {
					bag.Warn("unused_import", d.Span,
						fmt.Sprintf("unused import `%s`", strings.Join(d.Path, ".")),
						"remove the unused `use` declaration")
				}
			}
		case *ast.FnDecl:
			lintFn(d, bag)
		case *ast.ImplDecl:
			for _, m := range d.Methods {
				lintFn(m, bag)
			}
		}
	}
	_ = chk
}

func lintFn(fn *ast.FnDecl, bag *diag.Bag) {
	for _, eff := range fn.Effects {
		if strings.Join(eff.Path, ".") == "IO" {
			bag.Warn("broad_io_capability", eff.Span,
				fmt.Sprintf("function `%s` requests broad `IO` capability", fn.Name),
				"prefer least-privilege capabilities like `io.Stdout`, `fs.Read`, or `Clock`")
		}
	}
	if fn.Body == nil {
		return
	}
	if len(fn.Body.Stmts) == 0 && fn.Body.Tail == nil {
		bag.Warn("empty_fn_body", fn.Span, fmt.Sprintf("function `%s` has an empty body", fn.Name))
		return
	}
	declared := map[string]diag.Span{}
	isVar := map[string]bool{}
	reads := map[string]bool{}
	writes := map[string]bool{}
	lintBlock(fn.Body, declared, isVar, reads, writes, bag)

	for name, sp := range declared {
		if strings.HasPrefix(name, "_") {
			continue
		}
		if !reads[name] && !writes[name] {
			bag.Warn("unused_variable", sp,
				fmt.Sprintf("unused local variable `%s`", name),
				fmt.Sprintf("prefix with `_%s` if intentional", name))
		} else if isVar[name] && !writes[name] {
			bag.Warn("unneeded_mut", sp,
				fmt.Sprintf("variable `%s` is declared `var` but never mutated", name),
				"change `var` to `let`")
		}
	}
}

func lintBlock(b *ast.BlockExpr, decl map[string]diag.Span, isVar, reads, writes map[string]bool, bag *diag.Bag) {
	terminated := false
	for _, s := range b.Stmts {
		if terminated {
			bag.Warn("unreachable_code", s.GetSpan(), "unreachable statement after diverging control flow")
			break
		}
		switch x := s.(type) {
		case *ast.LetStmt:
			if x.Value != nil {
				scanRW(x.Value, reads, writes)
			}
			if idp, ok := x.Pat.(*ast.IdentPat); ok {
				decl[idp.Name] = x.Span
				if x.IsVar {
					isVar[idp.Name] = true
				}
			}
		case *ast.ExprStmt:
			scanRW(x.Expr, reads, writes)
			switch x.Expr.(type) {
			case *ast.ReturnExpr, *ast.ThrowExpr, *ast.BecomeExpr, *ast.BreakExpr, *ast.ContinueExpr:
				terminated = true
			}
		case *ast.CheckStmt:
			scanRW(x.Cond, reads, writes)
			scanRW(x.Else, reads, writes)
		case *ast.AssertStmt:
			scanRW(x.Cond, reads, writes)
		case *ast.DeferStmt:
			scanRW(x.Expr, reads, writes)
		}
	}
	if b.Tail != nil {
		if terminated {
			bag.Warn("unreachable_code", b.Tail.GetSpan(), "unreachable expression after diverging statement")
		}
		scanRW(b.Tail, reads, writes)
	}
}

func scanRW(e ast.Expr, reads, writes map[string]bool) {
	if e == nil {
		return
	}
	switch x := e.(type) {
	case *ast.IdentExpr:
		reads[x.Name] = true
	case *ast.AssignExpr:
		scanRW(x.Value, reads, writes)
		if id, ok := x.Target.(*ast.IdentExpr); ok {
			writes[id.Name] = true
			if x.Op != 0 {
				reads[id.Name] = true
			}
		} else {
			markRootWrite(x.Target, writes)
			scanRW(x.Target, reads, writes)
		}
	case *ast.UnaryExpr:
		if x.Op.String() == "mut" {
			markRootWrite(x.Expr, writes)
		}
		scanRW(x.Expr, reads, writes)
	case *ast.BinaryExpr:
		scanRW(x.Left, reads, writes)
		scanRW(x.Right, reads, writes)
	case *ast.CallExpr:
		scanRW(x.Callee, reads, writes)
		for _, a := range x.Args {
			if a.Mode == ast.ModeMut {
				markRootWrite(a.Val, writes)
			}
			scanRW(a.Val, reads, writes)
		}
	case *ast.MethodCallExpr:
		switch x.Method {
		case "push", "pop", "set", "insert", "remove", "clear", "sort", "reverse", "push_str", "push_byte", "push_i64", "append", "alloc":
			markRootWrite(x.Receiver, writes)
		}
		scanRW(x.Receiver, reads, writes)
		for _, a := range x.Args {
			if a.Mode == ast.ModeMut {
				markRootWrite(a.Val, writes)
			}
			scanRW(a.Val, reads, writes)
		}
	case *ast.FieldAccessExpr:
		scanRW(x.Object, reads, writes)
	case *ast.IndexExpr:
		scanRW(x.Object, reads, writes)
		scanRW(x.Index, reads, writes)
	case *ast.BlockExpr:
		for _, s := range x.Stmts {
			if es, ok := s.(*ast.ExprStmt); ok {
				scanRW(es.Expr, reads, writes)
			} else if ls, ok := s.(*ast.LetStmt); ok {
				scanRW(ls.Value, reads, writes)
			} else if as, ok := s.(*ast.AssertStmt); ok {
				scanRW(as.Cond, reads, writes)
			}
		}
		scanRW(x.Tail, reads, writes)
	case *ast.IfExpr:
		scanRW(x.Cond, reads, writes)
		scanRW(x.Then, reads, writes)
		scanRW(x.Else, reads, writes)
	case *ast.WhileExpr:
		scanRW(x.Cond, reads, writes)
		scanRW(x.Body, reads, writes)
	case *ast.ForExpr:
		scanRW(x.Iter, reads, writes)
		scanRW(x.Body, reads, writes)
	case *ast.MatchExpr:
		scanRW(x.Scrutinee, reads, writes)
		for _, a := range x.Arms {
			scanRW(a.Guard, reads, writes)
			scanRW(a.Body, reads, writes)
		}
	case *ast.ReturnExpr:
		scanRW(x.Value, reads, writes)
	case *ast.BecomeExpr:
		scanRW(x.Call, reads, writes)
	case *ast.WithExpr:
		for _, h := range x.Handlers {
			scanRW(h, reads, writes)
		}
		scanRW(x.Body, reads, writes)
	case *ast.HandleExpr:
		scanRW(x.Body, reads, writes)
		for _, a := range x.Arms {
			scanRW(a.Body, reads, writes)
		}
	case *ast.StructLitExpr:
		for _, fl := range x.Fields {
			scanRW(fl.Value, reads, writes)
		}
	case *ast.ArrayLitExpr:
		for _, el := range x.Elems {
			scanRW(el, reads, writes)
		}
	case *ast.TupleLitExpr:
		for _, el := range x.Elems {
			scanRW(el, reads, writes)
		}
	case *ast.InterpStrExpr:
		for _, p := range x.Parts {
			scanRW(p.Expr, reads, writes)
		}
	case *ast.ClosureExpr:
		scanRW(x.Body, reads, writes)
	}
}

func markRootWrite(e ast.Expr, writes map[string]bool) {
	switch x := e.(type) {
	case *ast.IdentExpr:
		writes[x.Name] = true
	case *ast.FieldAccessExpr:
		markRootWrite(x.Object, writes)
	case *ast.IndexExpr:
		markRootWrite(x.Object, writes)
	case *ast.UnaryExpr:
		markRootWrite(x.Expr, writes)
	}
}

func collectIdentsItem(it ast.Item, out map[string]bool) {
	w := map[string]bool{}
	switch d := it.(type) {
	case *ast.FnDecl:
		if d.Body != nil {
			scanRW(d.Body, out, w)
		}
		if d.ExprBody != nil {
			scanRW(d.ExprBody, out, w)
		}
	case *ast.ImplDecl:
		for _, m := range d.Methods {
			collectIdentsItem(m, out)
		}
	case *ast.TestDecl:
		scanRW(d.Body, out, w)
	case *ast.PropertyDecl:
		scanRW(d.Body, out, w)
	case *ast.ConstDecl:
		scanRW(d.Value, out, w)
	case *ast.StaticDecl:
		scanRW(d.Value, out, w)
	}
}

// Audit builds a transitive capability & FFI security audit report across the entire call graph!
func Audit(prog *module.Program, chk *checker.Result) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Ichor Transitive Capability & FFI Audit\n")
	fmt.Fprintf(&sb, "=======================================\n")
	if prog.Manifest != nil {
		fmt.Fprintf(&sb, "Package: %s v%s | Manifest caps: [%s]\n",
			prog.Manifest.Name, prog.Manifest.Version, strings.Join(prog.Manifest.Caps, ", "))
	}

	// Compute transitive closure of effects per function via DFS over CallGraph
	fnKeys := make([]string, 0, len(chk.FnEffects))
	for k := range chk.FnEffects {
		if strings.HasPrefix(k, "main.") || !strings.HasPrefix(k, "std.") {
			fnKeys = append(fnKeys, k)
		}
	}
	sort.Strings(fnKeys)

	pureCount, effCount := 0, 0
	for _, fn := range fnKeys {
		transEffs := map[string]bool{}
		visited := map[string]bool{}
		var dfs func(string)
		dfs = func(cur string) {
			if visited[cur] {
				return
			}
			visited[cur] = true
			if row, ok := chk.FnEffects[cur]; ok {
				for e := range row.Effects {
					transEffs[e] = true
				}
			}
			for callee := range chk.CallGraph[cur] {
				if strings.HasPrefix(callee, "effect:") {
					transEffs[strings.TrimPrefix(callee, "effect:")] = true
				} else {
					dfs(callee)
				}
			}
		}
		dfs(fn)
		if len(transEffs) == 0 {
			pureCount++
			fmt.Fprintf(&sb, "  [PURE]   %s\n", fn)
		} else {
			effCount++
			list := make([]string, 0, len(transEffs))
			for e := range transEffs {
				list = append(list, e)
			}
			sort.Strings(list)
			fmt.Fprintf(&sb, "  [EFFECT] %s -> with %s\n", fn, strings.Join(list, " + "))
		}
	}

	if len(chk.ExternFns) > 0 {
		sb.WriteString("\nFFI Boundaries:\n")
		for fn, sbMode := range chk.ExternFns {
			fmt.Fprintf(&sb, "  [FFI:%s] extern fn %s\n", sbMode, fn)
		}
	}
	fmt.Fprintf(&sb, "\nSummary: %d pure fn(s), %d effectful fn(s), %d extern FFI symbol(s)\n",
		pureCount, effCount, len(chk.ExternFns))
	return sb.String()
}
