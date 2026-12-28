package tooling

import (
	"bufio"
	"fmt"
	"ichor/internal/ast"
	"ichor/internal/borrow"
	"ichor/internal/checker"
	"ichor/internal/codegen/llvm"
	"ichor/internal/diag"
	"ichor/internal/ir"
	"ichor/internal/module"
	"ichor/internal/octagon"
	"ichor/internal/vm"
	"io"
	"strings"
)

// RunREPL launches an instant VM-backed Ichor REPL supporting persistent definitions,
// statements, expressions, and inspection commands (:type, :proofs, :ir, :llvm, :reset, :quit).
func RunREPL(in io.Reader, out io.Writer, stdProvider module.StdlibProvider) error {
	fmt.Fprintln(out, "Ichor 0.1.0 REPL (instant VM + Octagon DBM + LLVM inspector)")
	fmt.Fprintln(out, "Commands: :type <expr> | :proofs <code> | :ir <code> | :llvm <code> | :reset | :quit")
	scanner := bufio.NewScanner(in)
	var history []string

	compileSource := func(src string) (*module.Program, *checker.Result, *octagon.ProofTable, *diag.Bag) {
		bag := &diag.Bag{}
		prog := module.LoadProgram("<repl>", src, stdProvider, bag)
		if bag.HasErrors() {
			return prog, nil, nil, bag
		}
		chk := checker.Check(prog, bag)
		if bag.HasErrors() {
			return prog, chk, nil, bag
		}
		borrow.Verify(chk, bag)
		proofs := octagon.Verify(chk, bag)
		return prog, chk, proofs, bag
	}

	for {
		fmt.Fprint(out, "ichor> ")
		if !scanner.Scan() {
			fmt.Fprintln(out)
			return nil
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if line == ":quit" || line == ":q" || line == "exit" {
			return nil
		}
		if line == ":reset" {
			history = nil
			fmt.Fprintln(out, "session cleared")
			continue
		}
		if strings.HasPrefix(line, ":type ") {
			exprSrc := strings.TrimPrefix(line, ":type ")
			src := strings.Join(history, "\n") + "\nfn __repl_ty() { let __v = " + exprSrc + " }\n"
			prog, chk, _, bag := compileSource(src)
			if bag.HasErrors() {
				fmt.Fprint(out, bag.Render(prog.Sources, true, false))
				continue
			}
			f := prog.Modules["main"].File
			lastFn := f.Items[len(f.Items)-1].(*ast.FnDecl)
			ls := lastFn.Body.Stmts[0].(*ast.LetStmt)
			fmt.Fprintf(out, "%s\n", chk.ExprTypes[ls.Value].String())
			continue
		}
		if strings.HasPrefix(line, ":proofs ") {
			code := strings.TrimPrefix(line, ":proofs ")
			src := strings.Join(history, "\n") + "\n" + code + "\n"
			prog, _, proofs, bag := compileSource(src)
			if bag.HasErrors() {
				fmt.Fprint(out, bag.Render(prog.Sources, true, false))
				continue
			}
			if len(proofs.All) == 0 {
				fmt.Fprintln(out, "(no Octagon DBM proof obligations in snippet)")
			} else {
				for _, p := range proofs.All {
					fmt.Fprintf(out, "  [PROVED:%s] %s\n", p.Kind.String(), p.Justification)
				}
			}
			continue
		}
		if strings.HasPrefix(line, ":ir ") {
			code := strings.TrimPrefix(line, ":ir ")
			src := strings.Join(history, "\n") + "\n" + code + "\n"
			prog, chk, proofs, bag := compileSource(src)
			if bag.HasErrors() {
				fmt.Fprint(out, bag.Render(prog.Sources, true, false))
				continue
			}
			m := ir.Lower(chk, proofs)
			fmt.Fprint(out, m.String())
			continue
		}
		if strings.HasPrefix(line, ":llvm ") {
			code := strings.TrimPrefix(line, ":llvm ")
			src := strings.Join(history, "\n") + "\n" + code + "\n"
			prog, chk, proofs, bag := compileSource(src)
			if bag.HasErrors() {
				fmt.Fprint(out, bag.Render(prog.Sources, true, false))
				continue
			}
			ll, _ := llvm.Emit(chk, proofs)
			fmt.Fprint(out, ll)
			continue
		}

		// Top-level item?
		isDecl := strings.HasPrefix(line, "fn ") || strings.HasPrefix(line, "pub ") ||
			strings.HasPrefix(line, "struct ") || strings.HasPrefix(line, "copy ") ||
			strings.HasPrefix(line, "must ") || strings.HasPrefix(line, "enum ") ||
			strings.HasPrefix(line, "trait ") || strings.HasPrefix(line, "impl ") ||
			strings.HasPrefix(line, "effect ") || strings.HasPrefix(line, "type ") ||
			strings.HasPrefix(line, "const ") || strings.HasPrefix(line, "use ")

		if isDecl {
			cand := strings.Join(append(append([]string(nil), history...), line), "\n")
			prog, _, _, bag := compileSource(cand)
			if bag.HasErrors() {
				fmt.Fprint(out, bag.Render(prog.Sources, true, false))
				continue
			}
			history = append(history, line)
			fmt.Fprintln(out, "ok")
			continue
		}

		// Statement or expression evaluation inside synthetic main
		var body string
		if strings.HasPrefix(line, "let ") || strings.HasPrefix(line, "var ") || strings.HasPrefix(line, "println") || strings.HasPrefix(line, "print") {
			body = line
		} else {
			body = "let __res = " + line + "\nprintln(__res)"
		}
		src := strings.Join(history, "\n") + "\nfn main() {\n" + body + "\n}\n"
		prog, chk, _, bag := compileSource(src)
		if bag.HasErrors() {
			fmt.Fprint(out, bag.Render(prog.Sources, true, false))
			continue
		}
		m := vm.New(prog, chk)
		m.Stdout = out
		m.Stderr = out
		if _, err := m.RunMain(); err != nil {
			fmt.Fprintf(out, "error: %v\n", err)
		}
	}
}
