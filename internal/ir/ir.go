package ir

import (
	"fmt"
	"ichor/internal/types"
	"strings"
)

// OpKind identifies typed SSA instructions in Ichor IR (IIR).
type OpKind int

const (
	OpConstInt OpKind = iota
	OpConstFloat
	OpConstBool
	OpConstStr
	OpAdd
	OpSub
	OpMul
	OpDiv
	OpMod
	OpNeg
	OpNot
	OpBitAnd
	OpBitOr
	OpBitXor
	OpShl
	OpShr
	OpEq
	OpNe
	OpLt
	OpLe
	OpGt
	OpGe
	OpAlloca
	OpLoad
	OpStore
	OpCall
	OpMethodCall
	OpIndexGet
	OpIndexSet
	OpFieldGet
	OpFieldSet
	OpStructMake
	OpEnumMake
	OpPerform // Algebraic effect operation
	OpDrop    // NLL deterministic early drop
	OpPhi
)

func (o OpKind) String() string {
	names := [...]string{
		"const.i64", "const.f64", "const.bool", "const.str",
		"add", "sub", "mul", "div", "mod", "neg", "not",
		"and", "or", "xor", "shl", "shr",
		"cmp.eq", "cmp.ne", "cmp.lt", "cmp.le", "cmp.gt", "cmp.ge",
		"alloca", "load", "store", "call", "mcall",
		"index.get", "index.set", "field.get", "field.set",
		"struct.make", "enum.make", "perform", "drop", "phi",
	}
	if int(o) < len(names) {
		return names[o]
	}
	return "op"
}

// ValueID names a typed SSA register `%0`, `%1`, ...
type ValueID int

// ProofFlags attach Octagon DBM verification certificates directly to IR instructions
// so backends (LLVM / C / Wasm) can safely elide runtime checks!
type ProofFlags struct {
	BoundsProved     bool
	DivNonZeroProved bool
	NoOverflowProved bool
}

// Instr is a single typed SSA instruction inside a BasicBlock.
type Instr struct {
	ID         ValueID
	Op         OpKind
	Type       types.Type
	Args       []ValueID
	IntVal     int64
	FloatVal   float64
	BoolVal    bool
	StrVal     string
	SymName    string // function, field, struct, or effect op name
	Proofs     ProofFlags
	Dead       bool
}

type TermKind int

const (
	TermRet TermKind = iota
	TermJump
	TermBranch
	TermTailCall // Guaranteed O(1)-stack `become` (`musttail` / `return_call`)
	TermThrow
	TermUnreachable
)

type Terminator struct {
	Kind      TermKind
	Val       ValueID
	Cond      ValueID
	Target    string
	ElseTgt   string
	Callee    string
	CallArgs  []ValueID
}

type Block struct {
	Label  string
	Instrs []*Instr
	Term   Terminator
}

type Param struct {
	Name string
	Type types.Type
}

type Func struct {
	Name           string
	Params         []Param
	RetType        types.Type
	Blocks         []*Block
	BoundsElided   int
	DivElided      int
	OverflowElided int
	TailCalls      int
	IsExported     bool
}

type Module struct {
	Funcs          []*Func
	TotalBounds    int
	TotalDiv       int
	TotalOverflow  int
	TotalTailCalls int
}

// String renders IIR in a crisp, human-inspectable SSA format (`ichor build --emit-ir`).
func (m *Module) String() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "; Ichor Intermediate Representation (Verified SSA IIR)\n")
	fmt.Fprintf(&sb, "; Octagon DBM Elisions: %d bounds, %d div0, %d overflow | %d musttail calls\n\n",
		m.TotalBounds, m.TotalDiv, m.TotalOverflow, m.TotalTailCalls)
	for _, fn := range m.Funcs {
		fmt.Fprintf(&sb, "fn @%s(", fn.Name)
		for i, p := range fn.Params {
			if i > 0 {
				sb.WriteString(", ")
			}
			ts := "i64"
			if p.Type != nil {
				ts = p.Type.String()
			}
			fmt.Fprintf(&sb, "%%%s: %s", p.Name, ts)
		}
		rt := "()"
		if fn.RetType != nil {
			rt = fn.RetType.String()
		}
		fmt.Fprintf(&sb, ") -> %s {\n", rt)
		for _, blk := range fn.Blocks {
			fmt.Fprintf(&sb, "%s:\n", blk.Label)
			for _, ins := range blk.Instrs {
				if ins.Dead {
					continue
				}
				fmt.Fprintf(&sb, "  %%%d = %s", ins.ID, ins.Op.String())
				switch ins.Op {
				case OpConstInt:
					fmt.Fprintf(&sb, " %d", ins.IntVal)
				case OpConstFloat:
					fmt.Fprintf(&sb, " %g", ins.FloatVal)
				case OpConstBool:
					fmt.Fprintf(&sb, " %v", ins.BoolVal)
				case OpConstStr:
					fmt.Fprintf(&sb, " %q", ins.StrVal)
				case OpCall, OpMethodCall, OpStructMake, OpEnumMake, OpPerform, OpFieldGet, OpFieldSet, OpAlloca, OpDrop:
					if ins.SymName != "" {
						fmt.Fprintf(&sb, " @%s", ins.SymName)
					}
				}
				if len(ins.Args) > 0 {
					sb.WriteByte(' ')
					for i, a := range ins.Args {
						if i > 0 {
							sb.WriteString(", ")
						}
						fmt.Fprintf(&sb, "%%%d", a)
					}
				}
				if ins.Proofs.BoundsProved {
					sb.WriteString("  @proved(bounds, unchecked_gep)")
				}
				if ins.Proofs.DivNonZeroProved {
					sb.WriteString("  @proved(nonzero)")
				}
				if ins.Proofs.NoOverflowProved {
					sb.WriteString("  @proved(no_overflow, nsw)")
				}
				sb.WriteByte('\n')
			}
			switch blk.Term.Kind {
			case TermRet:
				if blk.Term.Val >= 0 {
					fmt.Fprintf(&sb, "  ret %%%d\n", blk.Term.Val)
				} else {
					sb.WriteString("  ret void\n")
				}
			case TermJump:
				fmt.Fprintf(&sb, "  br %s\n", blk.Term.Target)
			case TermBranch:
				fmt.Fprintf(&sb, "  br_if %%%d, %s, %s\n", blk.Term.Cond, blk.Term.Target, blk.Term.ElseTgt)
			case TermTailCall:
				fmt.Fprintf(&sb, "  musttail call @%s(", blk.Term.Callee)
				for i, a := range blk.Term.CallArgs {
					if i > 0 {
						sb.WriteString(", ")
					}
					fmt.Fprintf(&sb, "%%%d", a)
				}
				sb.WriteString(")\n")
			case TermThrow:
				fmt.Fprintf(&sb, "  throw %%%d\n", blk.Term.Val)
			case TermUnreachable:
				sb.WriteString("  unreachable\n")
			}
		}
		sb.WriteString("}\n\n")
	}
	return sb.String()
}

// Optimize performs SSA constant folding, algebraic simplification, and dead-code elimination on IIR.
func Optimize(m *Module) {
	for _, fn := range m.Funcs {
		constInt := map[ValueID]int64{}
		constBool := map[ValueID]bool{}
		for _, blk := range fn.Blocks {
			for _, ins := range blk.Instrs {
				switch ins.Op {
				case OpConstInt:
					constInt[ins.ID] = ins.IntVal
				case OpConstBool:
					constBool[ins.ID] = ins.BoolVal
				case OpAdd, OpSub, OpMul, OpDiv, OpMod:
					if len(ins.Args) == 2 {
						a, oka := constInt[ins.Args[0]]
						b, okb := constInt[ins.Args[1]]
						if oka && okb {
							var res int64
							folded := true
							switch ins.Op {
							case OpAdd:
								res = a + b
							case OpSub:
								res = a - b
							case OpMul:
								res = a * b
							case OpDiv:
								if b != 0 {
									res = a / b
								} else {
									folded = false
								}
							case OpMod:
								if b != 0 {
									res = a % b
								} else {
									folded = false
								}
							}
							if folded {
								ins.Op = OpConstInt
								ins.IntVal = res
								ins.Args = nil
								constInt[ins.ID] = res
							}
						}
					}
				}
			}
		}
		// Mark-and-sweep live SSA values
		used := map[ValueID]bool{}
		for _, blk := range fn.Blocks {
			if blk.Term.Val >= 0 {
				used[blk.Term.Val] = true
			}
			if blk.Term.Cond >= 0 {
				used[blk.Term.Cond] = true
			}
			for _, a := range blk.Term.CallArgs {
				used[a] = true
			}
			for _, ins := range blk.Instrs {
				for _, a := range ins.Args {
					used[a] = true
				}
			}
		}
		for _, blk := range fn.Blocks {
			for _, ins := range blk.Instrs {
				if isPureOp(ins.Op) && !used[ins.ID] {
					ins.Dead = true
				}
			}
		}
	}
}

func isPureOp(op OpKind) bool {
	switch op {
	case OpConstInt, OpConstFloat, OpConstBool, OpConstStr,
		OpAdd, OpSub, OpMul, OpNeg, OpNot, OpBitAnd, OpBitOr, OpBitXor, OpShl, OpShr,
		OpEq, OpNe, OpLt, OpLe, OpGt, OpGe:
		return true
	}
	return false
}
