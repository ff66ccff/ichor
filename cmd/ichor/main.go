package main

import (
	"fmt"
	"ichor"
	"ichor/internal/borrow"
	"ichor/internal/checker"
	"ichor/internal/codegen/cback"
	"ichor/internal/codegen/llvm"
	"ichor/internal/codegen/wasm"
	"ichor/internal/diag"
	"ichor/internal/ir"
	"ichor/internal/module"
	"ichor/internal/octagon"
	"ichor/internal/tooling"
	"ichor/internal/vm"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const Version = "0.1.0"

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(0)
	}
	cmd := os.Args[1]
	args := os.Args[2:]
	var code int
	switch cmd {
	case "version", "--version", "-V":
		fmt.Printf("ichor %s (Octagon DBM Verifier + Typed Algebraic Effects + LLVM/C11/Wasm32/VM)\n", Version)
	case "help", "--help", "-h":
		printUsage()
	case "new":
		code = cmdNew(args)
	case "check":
		code = cmdCheck(args)
	case "run":
		code = cmdRun(args)
	case "build":
		code = cmdBuild(args)
	case "test":
		code = cmdTest(args)
	case "fmt":
		code = cmdFmt(args)
	case "lint":
		code = cmdLint(args)
	case "audit":
		code = cmdAudit(args)
	case "repl":
		if err := tooling.RunREPL(os.Stdin, os.Stdout, ichor.LookupStdlib); err != nil {
			fmt.Fprintf(os.Stderr, "repl error: %v\n", err)
			code = 1
		}
	case "lsp":
		if err := tooling.RunLSP(os.Stdin, os.Stdout, ichor.LookupStdlib); err != nil {
			fmt.Fprintf(os.Stderr, "lsp error: %v\n", err)
			code = 1
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", cmd)
		printUsage()
		code = 1
	}
	os.Exit(code)
}

func printUsage() {
	fmt.Print(`Ichor — Ethereal speed. Proved by construction. Unified algebraic effects.

Usage:
  ichor <command> [options] [file]

Commands:
  new <name>          Scaffold a new Ichor project (ichor.toml + src/main.ichor)
  check <file>        Type, trait, effect, borrow/must, and Octagon DBM verify
                        Flags: --proofs, --json
  run <file>          Verify and execute (default: instant VM; --native for LLVM/C11)
  build <file>        Compile to native binary, Wasm32 (.wasm), SSA IIR, LLVM IR, or C11
                        Flags: -o <out>, --release, --dev, --target wasm32, --wasm-tail-call,
                               --emit-ir, --emit-llvm, --emit-c, --backend llvm|c
  test <file>         Run unit tests & property-based fuzzing with shrinking
                        Flags: --replay <seed>, --cases <N>
  fmt <file>          Format source file with real AST pretty-printer (--check)
  lint <file>         Run multi-rule static semantic linter
  audit <file>        Run transitive call-graph capability & FFI security audit
  repl                Launch instant VM-backed interactive REPL
  lsp                 Launch JSON-RPC 2.0 Language Server over stdio
  version             Print compiler version
`)
}

func resolveInputFile(args []string) (string, []string) {
	var file string
	var rest []string
	for i := 0; i < len(args); i++ {
		if strings.HasPrefix(args[i], "-") {
			rest = append(rest, args[i])
			if (args[i] == "-o" || args[i] == "--target" || args[i] == "--replay" || args[i] == "--cases" || args[i] == "--backend") && i+1 < len(args) {
				i++
				rest = append(rest, args[i])
			}
			continue
		}
		if file == "" {
			file = args[i]
		} else {
			rest = append(rest, args[i])
		}
	}
	if file == "" {
		if _, err := os.Stat("src/main.ichor"); err == nil {
			file = "src/main.ichor"
		}
	}
	return file, rest
}

func loadAndVerify(file string) (*module.Program, *checker.Result, *octagon.ProofTable, *diag.Bag, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	bag := &diag.Bag{}
	prog := module.LoadProgram(file, string(data), ichor.LookupStdlib, bag)
	if bag.HasErrors() {
		return prog, nil, nil, bag, nil
	}
	chk := checker.Check(prog, bag)
	if !bag.HasErrors() {
		borrow.Verify(chk, bag)
		proofs := octagon.Verify(chk, bag)
		return prog, chk, proofs, bag, nil
	}
	return prog, chk, nil, bag, nil
}

func isColorTTY() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	fi, err := os.Stderr.Stat()
	return err == nil && (fi.Mode()&os.ModeCharDevice) != 0
}

func cmdNew(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: ichor new <project-name>")
		return 1
	}
	name := args[0]
	if err := os.MkdirAll(filepath.Join(name, "src"), 0755); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	toml := fmt.Sprintf("[package]\nname = %q\nversion = \"0.1.0\"\ncaps = [\"io.Stdout\"]\n", name)
	mainSrc := `// Welcome to Ichor!
type Percent = i64 where self >= 0 && self <= 100

fn safe_sum(v: Vec[i64]) -> i64 {
    var acc: i64 = 0
    for i in 0..v.len() {
        acc += v[i] // Octagon DBM proves 0 <= i < v.len() statically!
    }
    acc
}

pub fn main() -> i64 {
    var xs = Vec.with_capacity(8)
    for i in 1..=5 {
        xs.push(i * 10)
    }
    let p: Percent = 100
    println("Ichor ready! sum=${safe_sum(xs)}, proved=${p}%")
    0
}

test "sum works" {
    var xs = Vec.new()
    xs.push(10)
    xs.push(32)
    assert safe_sum(xs) == 42
}
`
	_ = os.WriteFile(filepath.Join(name, "ichor.toml"), []byte(toml), 0644)
	_ = os.WriteFile(filepath.Join(name, "src", "main.ichor"), []byte(mainSrc), 0644)
	fmt.Printf("Created new Ichor project `%s`\n  cd %s && ichor run\n", name, name)
	return 0
}

func cmdCheck(args []string) int {
	file, flags := resolveInputFile(args)
	if file == "" {
		fmt.Fprintln(os.Stderr, "usage: ichor check [--proofs] [--json] <file>")
		return 1
	}
	showProofs := false
	asJSON := false
	for _, fl := range flags {
		if fl == "--proofs" {
			showProofs = true
		} else if fl == "--json" {
			asJSON = true
		}
	}
	start := time.Now()
	prog, _, proofs, bag, err := loadAndVerify(file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	dur := time.Since(start)
	if asJSON {
		fmt.Println(bag.RenderJSON(prog.Sources, showProofs))
		if bag.HasErrors() {
			return 1
		}
		return 0
	}
	rendered := bag.Render(prog.Sources, isColorTTY(), showProofs)
	if rendered != "" {
		fmt.Fprint(os.Stderr, rendered)
	}
	if bag.HasErrors() {
		fmt.Fprintf(os.Stderr, "check failed: %d error(s), %d warning(s) (%v)\n",
			bag.ErrorCount(), bag.WarningCount(), dur.Round(time.Microsecond))
		return 1
	}
	pCount := 0
	if proofs != nil {
		pCount = len(proofs.All)
	}
	fmt.Printf("check ok: %s (0 errors, %d warnings, %d Octagon DBM proofs discharged in %v)\n",
		file, bag.WarningCount(), pCount, dur.Round(time.Microsecond))
	return 0
}

func cmdRun(args []string) int {
	file, flags := resolveInputFile(args)
	if file == "" {
		fmt.Fprintln(os.Stderr, "usage: ichor run [--vm|--native|--c] <file>")
		return 1
	}
	useNative := false
	backend := "auto"
	for i := 0; i < len(flags); i++ {
		switch flags[i] {
		case "--native", "--release":
			useNative = true
		case "--c":
			useNative = true
			backend = "c"
		case "--vm":
			useNative = false
		case "--backend":
			if i+1 < len(flags) {
				i++
				backend = flags[i]
				useNative = true
			}
		}
	}

	prog, chk, proofs, bag, err := loadAndVerify(file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	if bag.HasErrors() {
		fmt.Fprint(os.Stderr, bag.Render(prog.Sources, isColorTTY(), false))
		return 1
	}

	if useNative {
		tmpBin := filepath.Join(os.TempDir(), fmt.Sprintf("ichor_run_%d", time.Now().UnixNano()))
		defer os.Remove(tmpBin)
		if err := compileNative(chk, proofs, tmpBin, true, backend); err != nil {
			fmt.Fprintf(os.Stderr, "native build failed: %v\n", err)
			return 1
		}
		cmd := exec.Command(tmpBin)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Stdin = os.Stdin
		if err := cmd.Run(); err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				return ee.ExitCode()
			}
			fmt.Fprintf(os.Stderr, "run failed: %v\n", err)
			return 1
		}
		return 0
	}

	m := vm.New(prog, chk)
	code, err := m.RunMain()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}
	return code
}

func compileNative(chk *checker.Result, proofs *octagon.ProofTable, outBin string, release bool, backend string) error {
	rtH, rtC := ichor.RuntimeSources()
	useLLVM := backend == "llvm"
	if backend == "auto" || backend == "" {
		if _, err := exec.LookPath("clang"); err == nil {
			useLLVM = true
		}
	}
	if useLLVM {
		ll, _ := llvm.Emit(chk, proofs)
		return llvm.CompileToBinary(ll, rtH, rtC, outBin, release)
	}
	cSrc := cback.Emit(chk, proofs)
	return cback.CompileToBinary(cSrc, rtH, rtC, outBin, release)
}

func cmdBuild(args []string) int {
	file, flags := resolveInputFile(args)
	if file == "" {
		fmt.Fprintln(os.Stderr, "usage: ichor build [options] <file>")
		return 1
	}
	outPath := ""
	target := "native"
	backend := "auto"
	release := false
	emitIR := false
	emitLLVM := false
	emitC := false
	wasmTailCall := false

	for i := 0; i < len(flags); i++ {
		switch flags[i] {
		case "-o":
			if i+1 < len(flags) {
				i++
				outPath = flags[i]
			}
		case "--release":
			release = true
		case "--dev":
			release = false
		case "--target":
			if i+1 < len(flags) {
				i++
				target = flags[i]
			}
		case "--backend":
			if i+1 < len(flags) {
				i++
				backend = flags[i]
			}
		case "--emit-ir":
			emitIR = true
		case "--emit-llvm":
			emitLLVM = true
		case "--emit-c":
			emitC = true
		case "--wasm-tail-call":
			wasmTailCall = true
		}
	}

	start := time.Now()
	prog, chk, proofs, bag, err := loadAndVerify(file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	if bag.HasErrors() {
		fmt.Fprint(os.Stderr, bag.Render(prog.Sources, isColorTTY(), false))
		return 1
	}

	if emitIR {
		m := ir.Lower(chk, proofs)
		if outPath != "" {
			_ = os.WriteFile(outPath, []byte(m.String()), 0644)
		} else {
			fmt.Print(m.String())
		}
		return 0
	}
	if emitLLVM {
		ll, _ := llvm.Emit(chk, proofs)
		if outPath != "" {
			_ = os.WriteFile(outPath, []byte(ll), 0644)
		} else {
			fmt.Print(ll)
		}
		return 0
	}
	if emitC {
		cSrc := cback.Emit(chk, proofs)
		if outPath != "" {
			_ = os.WriteFile(outPath, []byte(cSrc), 0644)
		} else {
			fmt.Print(cSrc)
		}
		return 0
	}

	base := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	if target == "wasm32" || target == "wasm" {
		if outPath == "" {
			outPath = base + ".wasm"
		}
		bin, err := wasm.Emit(chk, wasm.EmitOptions{TailCall: wasmTailCall})
		if err != nil {
			fmt.Fprintf(os.Stderr, "wasm32 emit error: %v\n", err)
			return 1
		}
		if err := os.WriteFile(outPath, bin, 0644); err != nil {
			fmt.Fprintf(os.Stderr, "error writing %s: %v\n", outPath, err)
			return 1
		}
		fmt.Printf("built wasm32: %s (%d bytes in %v, zero external deps)\n", outPath, len(bin), time.Since(start).Round(time.Microsecond))
		return 0
	}

	if outPath == "" {
		outPath = base
	}
	if err := compileNative(chk, proofs, outPath, release, backend); err != nil {
		fmt.Fprintf(os.Stderr, "build error: %v\n", err)
		return 1
	}
	mode := "dev"
	if release {
		mode = "release"
	}
	fmt.Printf("built native (%s): %s (%v)\n", mode, outPath, time.Since(start).Round(time.Millisecond))
	return 0
}

func cmdTest(args []string) int {
	file, flags := resolveInputFile(args)
	if file == "" {
		fmt.Fprintln(os.Stderr, "usage: ichor test [--replay <seed>] [--cases <N>] <file>")
		return 1
	}
	seed := int64(42)
	cases := 100
	for i := 0; i < len(flags); i++ {
		if flags[i] == "--replay" && i+1 < len(flags) {
			i++
			if s, err := strconv.ParseInt(flags[i], 10, 64); err == nil {
				seed = s
			}
		} else if flags[i] == "--cases" && i+1 < len(flags) {
			i++
			if n, err := strconv.Atoi(flags[i]); err == nil {
				cases = n
			}
		}
	}
	prog, chk, _, bag, err := loadAndVerify(file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	if bag.HasErrors() {
		fmt.Fprint(os.Stderr, bag.Render(prog.Sources, isColorTTY(), false))
		return 1
	}
	res := tooling.RunTests(prog, chk, seed, cases)
	fmt.Print(res.Output)
	fmt.Printf("\ntest summary: %d passed, %d failed\n", res.Passed, res.Failed)
	if res.Failed > 0 {
		return 1
	}
	return 0
}

func cmdFmt(args []string) int {
	file, flags := resolveInputFile(args)
	if file == "" {
		fmt.Fprintln(os.Stderr, "usage: ichor fmt [--check] <file>")
		return 1
	}
	checkOnly := false
	for _, fl := range flags {
		if fl == "--check" {
			checkOnly = true
		}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	formatted, err := tooling.FormatSource(file, string(data))
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}
	if string(data) == formatted {
		if checkOnly {
			fmt.Printf("ok: %s is formatted\n", file)
		}
		return 0
	}
	if checkOnly {
		fmt.Fprintf(os.Stderr, "needs formatting: %s\n", file)
		return 1
	}
	if err := os.WriteFile(file, []byte(formatted), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	fmt.Printf("formatted %s\n", file)
	return 0
}

func cmdLint(args []string) int {
	file, _ := resolveInputFile(args)
	if file == "" {
		fmt.Fprintln(os.Stderr, "usage: ichor lint <file>")
		return 1
	}
	prog, chk, _, bag, err := loadAndVerify(file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	if !bag.HasErrors() {
		tooling.Lint(prog, chk, bag)
	}
	rendered := bag.Render(prog.Sources, isColorTTY(), false)
	if rendered != "" {
		fmt.Fprint(os.Stderr, rendered)
	}
	if bag.HasErrors() {
		return 1
	}
	fmt.Printf("lint ok: %s (0 errors, %d warning(s))\n", file, bag.WarningCount())
	return 0
}

func cmdAudit(args []string) int {
	file, _ := resolveInputFile(args)
	if file == "" {
		fmt.Fprintln(os.Stderr, "usage: ichor audit <file>")
		return 1
	}
	prog, chk, _, bag, err := loadAndVerify(file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	if bag.HasErrors() {
		fmt.Fprint(os.Stderr, bag.Render(prog.Sources, isColorTTY(), false))
		return 1
	}
	fmt.Print(tooling.Audit(prog, chk))
	return 0
}
