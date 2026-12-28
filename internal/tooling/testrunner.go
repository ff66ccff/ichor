package tooling

import (
	"fmt"
	"ichor/internal/ast"
	"ichor/internal/checker"
	"ichor/internal/module"
	"ichor/internal/vm"
	"math/rand"
	"strings"
	"time"
)

// TestOutcome summarizes `ichor test` including property-based fuzzing + shrinking.
type TestOutcome struct {
	Passed int
	Failed int
	Output string
}

// RunTests executes all `test` blocks and all `property` blocks with deterministic PRNG fuzzing,
// automatic delta/binary shrinking on failure, and reproducible `--replay <seed>` tokens!
func RunTests(prog *module.Program, chk *checker.Result, seed int64, propCases int) TestOutcome {
	if propCases <= 0 {
		propCases = 100
	}
	var sb strings.Builder
	var out TestOutcome

	entry := prog.Modules[prog.EntryKey]
	if entry == nil {
		return out
	}

	for _, it := range entry.File.Items {
		switch d := it.(type) {
		case *ast.TestDecl:
			start := time.Now()
			m := vm.New(prog, chk)
			err := m.RunTest(d)
			dur := time.Since(start)
			if err != nil {
				out.Failed++
				fmt.Fprintf(&sb, "  FAIL  test %q (%v)\n        %v\n", d.Name, dur.Round(time.Microsecond), err)
			} else {
				out.Passed++
				fmt.Fprintf(&sb, "  PASS  test %q (%v)\n", d.Name, dur.Round(time.Microsecond))
			}

		case *ast.PropertyDecl:
			start := time.Now()
			rng := rand.New(rand.NewSource(seed))
			var failArgs []*vm.Value
			var failErr error
			failedCase := -1

			for c := 0; c < propCases; c++ {
				args := genPropertyArgs(d.Params, rng, c)
				m := vm.New(prog, chk)
				if err := m.RunProperty(d, args); err != nil {
					failArgs = args
					failErr = err
					failedCase = c
					break
				}
			}

			dur := time.Since(start)
			if failErr == nil {
				out.Passed++
				fmt.Fprintf(&sb, "  PASS  property %q (%d cases, seed=%d, %v)\n",
					d.Name, propCases, seed, dur.Round(time.Microsecond))
			} else {
				// Automatic deterministic binary shrinking to minimal counterexample!
				shrunk, shrinkSteps := shrinkProperty(prog, chk, d, failArgs)
				out.Failed++
				argStrs := make([]string, len(shrunk))
				for i, a := range shrunk {
					argStrs[i] = fmt.Sprintf("%s=%s", d.Params[i].Name, a.String())
				}
				fmt.Fprintf(&sb, "  FAIL  property %q (failed on case #%d, shrunk in %d steps, %v)\n",
					d.Name, failedCase+1, shrinkSteps, dur.Round(time.Microsecond))
				fmt.Fprintf(&sb, "        minimal counterexample: (%s)\n", strings.Join(argStrs, ", "))
				fmt.Fprintf(&sb, "        error: %v\n", failErr)
				fmt.Fprintf(&sb, "        replay: ichor test --replay %d\n", seed)
			}
		}
	}
	out.Output = sb.String()
	return out
}

func genPropertyArgs(params []ast.Param, rng *rand.Rand, caseIdx int) []*vm.Value {
	edgeInts := []int64{0, 1, -1, 2, -2, 7, 100, -100, 1024}
	args := make([]*vm.Value, len(params))
	for i, pr := range params {
		tname := "i64"
		if nt, ok := pr.Type.(*ast.NamedType); ok && len(nt.Path) > 0 {
			tname = nt.Path[len(nt.Path)-1]
		}
		switch tname {
		case "bool":
			args[i] = &vm.Value{Kind: vm.ValBool, Bool: rng.Intn(2) == 1}
		case "u8":
			args[i] = &vm.Value{Kind: vm.ValInt, Int: int64(rng.Intn(256))}
		case "usize", "u64", "u32":
			if caseIdx < 4 {
				args[i] = &vm.Value{Kind: vm.ValInt, Int: int64(caseIdx)}
			} else {
				args[i] = &vm.Value{Kind: vm.ValInt, Int: int64(rng.Intn(10000))}
			}
		case "str":
			n := rng.Intn(12)
			b := make([]byte, n)
			for j := range b {
				b[j] = byte('a' + rng.Intn(26))
			}
			args[i] = &vm.Value{Kind: vm.ValStr, Str: string(b)}
		default:
			if caseIdx < len(edgeInts) {
				args[i] = &vm.Value{Kind: vm.ValInt, Int: edgeInts[caseIdx]}
			} else {
				args[i] = &vm.Value{Kind: vm.ValInt, Int: int64(rng.Intn(20001) - 10000)}
			}
		}
	}
	return args
}

func shrinkProperty(prog *module.Program, chk *checker.Result, pd *ast.PropertyDecl, args []*vm.Value) ([]*vm.Value, int) {
	best := make([]*vm.Value, len(args))
	for i, a := range args {
		cp := *a
		best[i] = &cp
	}
	steps := 0
	for iter := 0; iter < 64; iter++ {
		improved := false
		for i := range best {
			if best[i].Kind == vm.ValInt && best[i].Int != 0 {
				orig := best[i].Int
				cands := []int64{0, orig / 2}
				if orig > 0 {
					cands = append(cands, orig-1)
				} else {
					cands = append(cands, orig+1)
				}
				for _, cand := range cands {
					if cand == orig {
						continue
					}
					best[i].Int = cand
					m := vm.New(prog, chk)
					if err := m.RunProperty(pd, best); err != nil {
						steps++
						improved = true
						break
					}
					best[i].Int = orig
				}
			} else if best[i].Kind == vm.ValStr && len(best[i].Str) > 0 {
				orig := best[i].Str
				best[i].Str = orig[:len(orig)/2]
				m := vm.New(prog, chk)
				if err := m.RunProperty(pd, best); err != nil {
					steps++
					improved = true
				} else {
					best[i].Str = orig
				}
			}
		}
		if !improved {
			break
		}
	}
	return best, steps
}
