package checker

import (
	"fmt"
	"ichor/internal/ast"
	"ichor/internal/diag"
	"ichor/internal/types"
	"strings"
)

// CheckMatchExhaustiveness performs Maranget-style exhaustiveness & redundancy analysis
// over match arms for enums, booleans, tuples, unions, and integer ranges.
func CheckMatchExhaustiveness(scrutType types.Type, arms []ast.MatchArm, matchSpan diag.Span, bag *diag.Bag) {
	scrutType = types.UnwrapRefined(types.Resolve(scrutType))
	if scrutType == types.ErrType || scrutType == types.Never {
		return
	}

	// Track whether an unconditional catch-all has already appeared (for redundancy detection)
	hasWildcard := false
	coveredBools := map[bool]bool{}
	coveredVariants := map[string]bool{}
	coveredUnionTypes := map[string]bool{}

	for i, arm := range arms {
		if hasWildcard {
			bag.Warn("unreachable_pattern", arm.Span,
				fmt.Sprintf("unreachable match arm #%d (previous patterns already cover all cases)", i+1))
			continue
		}
		if arm.Guard != nil {
			// Guarded arms may fail at runtime, so they do not establish exhaustiveness
			continue
		}
		if isWildcardPattern(arm.Pat) {
			hasWildcard = true
			continue
		}
		collectCoverage(arm.Pat, scrutType, coveredBools, coveredVariants, coveredUnionTypes, arm.Span, bag)
	}

	if hasWildcard {
		return
	}

	switch t := scrutType.(type) {
	case *types.PrimType:
		switch t.Kind {
		case types.PrimBool:
			var missing []string
			if !coveredBools[true] {
				missing = append(missing, "true")
			}
			if !coveredBools[false] {
				missing = append(missing, "false")
			}
			if len(missing) > 0 {
				bag.Error("non_exhaustive_match", matchSpan,
					fmt.Sprintf("non-exhaustive match on `bool`: missing %s", strings.Join(missing, ", ")),
					"add the missing branch or a wildcard `_ => ...` arm")
			}
		case types.PrimUnit:
			// Unit is trivially covered by any single arm
		default:
			// Integers, floats, strings, chars require a wildcard `_`
			bag.Error("non_exhaustive_match", matchSpan,
				fmt.Sprintf("non-exhaustive match on `%s`: not all values are covered", t.String()),
				"add a wildcard `_ => ...` arm")
		}
	case *types.EnumType:
		var missing []string
		for _, v := range t.Variants {
			if !coveredVariants[v.Name] {
				missing = append(missing, "."+v.Name)
			}
		}
		if len(missing) > 0 {
			bag.Error("non_exhaustive_match", matchSpan,
				fmt.Sprintf("non-exhaustive match on enum `%s`: missing variants %s", t.Name, strings.Join(missing, ", ")),
				"handle the missing variants or add a wildcard `_ => ...` arm")
		}
	case *types.UnionType:
		var missing []string
		for _, m := range t.Members {
			if !coveredUnionTypes[m.String()] {
				missing = append(missing, m.String())
			}
		}
		if len(missing) > 0 {
			bag.Error("non_exhaustive_match", matchSpan,
				fmt.Sprintf("non-exhaustive match on union `%s`: missing %s", t.String(), strings.Join(missing, ", ")),
				"handle all error union members or add a catch-all binding `e => ...`")
		}
	case *types.TupleType:
		// If every element of a tuple is matched by wildcard/ident, it's already caught by isWildcardPattern.
		// Check 2-tuple of enums/bools if needed, otherwise require wildcard.
		if !tupleExhaustive(t, arms) {
			bag.Error("non_exhaustive_match", matchSpan,
				fmt.Sprintf("non-exhaustive match on tuple `%s`", t.String()),
				"add a wildcard `_ => ...` arm")
		}
	}
}

func isWildcardPattern(p ast.Pattern) bool {
	switch x := p.(type) {
	case *ast.WildcardPat, *ast.IdentPat:
		return true
	case *ast.TuplePat:
		for _, e := range x.Elems {
			if !isWildcardPattern(e) {
				return false
			}
		}
		return true
	case *ast.OrPat:
		for _, a := range x.Alts {
			if isWildcardPattern(a) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func collectCoverage(
	p ast.Pattern,
	scrut types.Type,
	coveredBools map[bool]bool,
	coveredVariants map[string]bool,
	coveredUnion map[string]bool,
	armSpan diag.Span,
	bag *diag.Bag,
) {
	switch x := p.(type) {
	case *ast.OrPat:
		for _, a := range x.Alts {
			collectCoverage(a, scrut, coveredBools, coveredVariants, coveredUnion, armSpan, bag)
		}
	case *ast.LitPat:
		if bl, ok := x.Value.(*ast.BoolLitExpr); ok {
			if coveredBools[bl.Value] {
				bag.Warn("redundant_pattern", x.Span, fmt.Sprintf("redundant pattern `%v`", bl.Value))
			}
			coveredBools[bl.Value] = true
		}
	case *ast.VariantPat:
		if et, ok := scrut.(*types.EnumType); ok {
			// Only fully covers variant if all sub-patterns are wildcards/idents or variant has 0 fields
			if allSubWildcard(x) {
				if coveredVariants[x.Variant] {
					bag.Warn("redundant_pattern", x.Span, fmt.Sprintf("redundant pattern `.%s`", x.Variant))
				}
				coveredVariants[x.Variant] = true
			} else {
				// Partial nested pattern (e.g. `.Some(0)`): does not cover `.Some(1)`
				_ = et
			}
		} else if ut, ok := scrut.(*types.UnionType); ok {
			// Match against union member struct/enum name
			for _, m := range ut.Members {
				if st, ok2 := m.(*types.StructType); ok2 && st.Name == x.Variant {
					coveredUnion[m.String()] = true
				} else if et2, ok2 := m.(*types.EnumType); ok2 {
					if et2.Name == x.EnumName || x.EnumName == "" {
						if _, idx := et2.VariantByName(x.Variant); idx >= 0 {
							coveredUnion[m.String()] = true
						}
					}
				}
			}
		}
	}
}

func allSubWildcard(vp *ast.VariantPat) bool {
	for _, f := range vp.Fields {
		if !isWildcardPattern(f) {
			return false
		}
	}
	for _, f := range vp.Named {
		if !isWildcardPattern(f) {
			return false
		}
	}
	return true
}

func tupleExhaustive(tt *types.TupleType, arms []ast.MatchArm) bool {
	// Support exhaustive 2-tuple of bools / small enums via Cartesian specialization
	if len(tt.Elems) != 2 {
		return false
	}
	dom0 := finiteDomain(tt.Elems[0])
	dom1 := finiteDomain(tt.Elems[1])
	if dom0 == nil || dom1 == nil {
		return false
	}
	for _, a := range dom0 {
		for _, b := range dom1 {
			matched := false
			for _, arm := range arms {
				if arm.Guard != nil {
					continue
				}
				if patMatchesPair(arm.Pat, a, b) {
					matched = true
					break
				}
			}
			if !matched {
				return false
			}
		}
	}
	return true
}

func finiteDomain(t types.Type) []string {
	t = types.UnwrapRefined(types.Resolve(t))
	if p, ok := t.(*types.PrimType); ok && p.Kind == types.PrimBool {
		return []string{"true", "false"}
	}
	if e, ok := t.(*types.EnumType); ok {
		out := make([]string, len(e.Variants))
		for i, v := range e.Variants {
			out[i] = "." + v.Name
		}
		return out
	}
	return nil
}

func patMatchesAtom(p ast.Pattern, val string) bool {
	switch x := p.(type) {
	case *ast.WildcardPat, *ast.IdentPat:
		return true
	case *ast.OrPat:
		for _, a := range x.Alts {
			if patMatchesAtom(a, val) {
				return true
			}
		}
		return false
	case *ast.LitPat:
		if bl, ok := x.Value.(*ast.BoolLitExpr); ok {
			return fmt.Sprintf("%v", bl.Value) == val
		}
	case *ast.VariantPat:
		return "."+x.Variant == val && allSubWildcard(x)
	}
	return false
}

func patMatchesPair(p ast.Pattern, a, b string) bool {
	switch x := p.(type) {
	case *ast.WildcardPat, *ast.IdentPat:
		return true
	case *ast.OrPat:
		for _, alt := range x.Alts {
			if patMatchesPair(alt, a, b) {
				return true
			}
		}
		return false
	case *ast.TuplePat:
		return len(x.Elems) == 2 && patMatchesAtom(x.Elems[0], a) && patMatchesAtom(x.Elems[1], b)
	}
	return false
}
