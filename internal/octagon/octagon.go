package octagon

import (
	"fmt"
	"math"
	"strings"
)

// Inf represents +∞ in the Octagon difference-bound matrix.
// Kept safely below math.MaxInt64/4 so `a + b` never overflows during Floyd-Warshall closure.
const Inf int64 = math.MaxInt64 / 4

// Octagon implements Antoine Miné's exact integer Octagon Abstract Domain.
//
// For N tracked variables v_0, ..., v_{N-1}, the domain maintains a 2N x 2N matrix M
// over signed variables X_{2k} = +v_k and X_{2k+1} = -v_k, where M[i][j] = c encodes:
//
//	X_j - X_i <= c
//
// Thus ALL relational constraints of the form:
//   - v_a - v_b <= c   (difference bounds: i < len, at + 4 <= len, lo < hi)
//   - v_a + v_b <= c   (sum upper bounds: x + y <= 100)
//   - -v_a - v_b <= c  (sum lower bounds: x + y >= 0)
//   - v_a <= c         (unary upper bound: M[2a+1][2a] <= 2c)
//   - v_a >= c         (unary lower bound: M[2a][2a+1] <= -2c)
//
// are closed transitively in O(N^3) with integer tightening (M[i][i^1] = 2*floor(M[i][i^1]/2))
// and strengthening (M[i][j] = min(M[i][j], (M[i][i^1] + M[j^1][j])/2)).
type Octagon struct {
	vars   map[string]int
	names  []string
	m      []int64 // flat (2n) x (2n) row-major matrix
	bottom bool
	// Tracked exact disequalities: `v != const` and `v1 != v2` (crucial for division-by-zero!)
	neqConst map[int]map[int64]bool
	neqVar   map[[2]int]bool
}

func New() *Octagon {
	return &Octagon{
		vars:     map[string]int{},
		neqConst: map[int]map[int64]bool{},
		neqVar:   map[[2]int]bool{},
	}
}

func (o *Octagon) IsBottom() bool {
	return o.bottom
}

func (o *Octagon) dim() int {
	return len(o.names) * 2
}

func (o *Octagon) at(i, j int) int64 {
	return o.m[i*o.dim()+j]
}

func (o *Octagon) set(i, j int, v int64) {
	o.m[i*o.dim()+j] = v
}

func (o *Octagon) Clone() *Octagon {
	cp := &Octagon{
		vars:     make(map[string]int, len(o.vars)),
		names:    append([]string(nil), o.names...),
		m:        append([]int64(nil), o.m...),
		bottom:   o.bottom,
		neqConst: make(map[int]map[int64]bool, len(o.neqConst)),
		neqVar:   make(map[[2]int]bool, len(o.neqVar)),
	}
	for k, v := range o.vars {
		cp.vars[k] = v
	}
	for k, s := range o.neqConst {
		ns := make(map[int64]bool, len(s))
		for c := range s {
			ns[c] = true
		}
		cp.neqConst[k] = ns
	}
	for k := range o.neqVar {
		cp.neqVar[k] = true
	}
	return cp
}

// Var returns the variable index for `name`, allocating a fresh unconstrained dimension if needed.
func (o *Octagon) Var(name string) int {
	if idx, ok := o.vars[name]; ok {
		return idx
	}
	oldN := len(o.names)
	oldD := oldN * 2
	newN := oldN + 1
	newD := newN * 2
	nm := make([]int64, newD*newD)
	for i := range nm {
		nm[i] = Inf
	}
	for i := 0; i < oldD; i++ {
		copy(nm[i*newD:i*newD+oldD], o.m[i*oldD:i*oldD+oldD])
	}
	nm[(newD-2)*newD+(newD-2)] = 0
	nm[(newD-1)*newD+(newD-1)] = 0

	o.vars[name] = oldN
	o.names = append(o.names, name)
	o.m = nm
	return oldN
}

func (o *Octagon) HasVar(name string) (int, bool) {
	id, ok := o.vars[name]
	return id, ok
}

func addSat(a, b int64) int64 {
	if a >= Inf || b >= Inf {
		return Inf
	}
	s := a + b
	if s > Inf {
		return Inf
	}
	if s < -Inf {
		return -Inf
	}
	return s
}

func floorDiv2(x int64) int64 {
	if x >= 0 {
		return x / 2
	}
	return -((-x + 1) / 2)
}

func (o *Octagon) tighten(i, j int, c int64) {
	if o.bottom {
		return
	}
	d := o.dim()
	if c < o.m[i*d+j] {
		o.m[i*d+j] = c
	}
	// Coherence: X_j - X_i <= c  <=>  X_{i^1} - X_{j^1} <= c
	ci, cj := j^1, i^1
	if c < o.m[ci*d+cj] {
		o.m[ci*d+cj] = c
	}
}

// Close computes the exact strong tight closure of the integer Octagon matrix.
func (o *Octagon) Close() {
	if o.bottom {
		return
	}
	d := o.dim()
	if d == 0 {
		return
	}
	// 1. Floyd-Warshall shortest paths
	for k := 0; k < d; k++ {
		kd := k * d
		for i := 0; i < d; i++ {
			id := i * d
			mik := o.m[id+k]
			if mik >= Inf {
				continue
			}
			for j := 0; j < d; j++ {
				mkj := o.m[kd+j]
				if mkj >= Inf {
					continue
				}
				cand := addSat(mik, mkj)
				if cand < o.m[id+j] {
					o.m[id+j] = cand
				}
			}
		}
	}
	// 2. Check negative cycles on diagonal (inconsistency -> Bottom!)
	for i := 0; i < d; i++ {
		if o.m[i*d+i] < 0 {
			o.bottom = true
			return
		}
		o.m[i*d+i] = 0
	}
	// 3. Integer tightening: M[i][i^1] must be even (`2*x <= c => 2*x <= 2*floor(c/2)`)
	for i := 0; i < d; i++ {
		opp := i ^ 1
		v := o.m[i*d+opp]
		if v < Inf {
			t := 2 * floorDiv2(v)
			if t < v {
				o.m[i*d+opp] = t
			}
		}
	}
	// Check tight consistency: M[i][i^1] + M[i^1][i] < 0 => bottom
	for i := 0; i < d; i += 2 {
		u := o.m[(i+1)*d+i] // 2 * v <= u
		l := o.m[i*d+(i+1)] // -2 * v <= l
		if u < Inf && l < Inf && addSat(u, l) < 0 {
			o.bottom = true
			return
		}
	}
	// 4. Strengthening: M[i][j] = min(M[i][j], (M[i][i^1] + M[j^1][j]) / 2)
	for i := 0; i < d; i++ {
		mi := o.m[i*d+(i^1)]
		if mi >= Inf {
			continue
		}
		for j := 0; j < d; j++ {
			mj := o.m[(j^1)*d+j]
			if mj >= Inf {
				continue
			}
			cand := floorDiv2(addSat(mi, mj))
			if cand < o.m[i*d+j] {
				o.m[i*d+j] = cand
			}
		}
	}
	// 5. Check contradiction with exact disequalities (e.g. `x == c` and `x != c`)
	for v, cs := range o.neqConst {
		lo, hi, hasLo, hasHi := o.BoundsIdx(v)
		if hasLo && hasHi && lo == hi && cs[lo] {
			o.bottom = true
			return
		}
	}
	for pair := range o.neqVar {
		a, b := pair[0], pair[1]
		if o.at(2*b, 2*a) <= 0 && o.at(2*a, 2*b) <= 0 {
			// a == b AND a != b -> contradiction!
			o.bottom = true
			return
		}
	}
}

// ---------------------------------------------------------------------------
// Primitive Constraints (all maintain strong tight closure!)
// ---------------------------------------------------------------------------

// AddUpperBound enforces `v <= c`.
func (o *Octagon) AddUpperBound(name string, c int64) {
	if o.bottom {
		return
	}
	v := o.Var(name)
	o.tighten(2*v+1, 2*v, addSat(c, c))
	o.Close()
}

// AddLowerBound enforces `v >= c`.
func (o *Octagon) AddLowerBound(name string, c int64) {
	if o.bottom {
		return
	}
	v := o.Var(name)
	o.tighten(2*v, 2*v+1, addSat(-c, -c))
	o.Close()
}

// AddEqConst enforces `v == c`.
func (o *Octagon) AddEqConst(name string, c int64) {
	if o.bottom {
		return
	}
	v := o.Var(name)
	o.tighten(2*v+1, 2*v, addSat(c, c))
	o.tighten(2*v, 2*v+1, addSat(-c, -c))
	o.Close()
}

// AddDiff enforces `a - b <= c`.
func (o *Octagon) AddDiff(a, b string, c int64) {
	if o.bottom {
		return
	}
	ia := o.Var(a)
	ib := o.Var(b)
	o.tighten(2*ib, 2*ia, c)
	o.Close()
}

// AddSumUpper enforces `a + b <= c`.
func (o *Octagon) AddSumUpper(a, b string, c int64) {
	if o.bottom {
		return
	}
	ia := o.Var(a)
	ib := o.Var(b)
	o.tighten(2*ib+1, 2*ia, c)
	o.Close()
}

// AddSumLower enforces `a + b >= c` (i.e. `-a - b <= -c`).
func (o *Octagon) AddSumLower(a, b string, c int64) {
	if o.bottom {
		return
	}
	ia := o.Var(a)
	ib := o.Var(b)
	o.tighten(2*ib, 2*ia+1, -c)
	o.Close()
}

// AddEq enforces `a == b + c`.
func (o *Octagon) AddEq(a, b string, c int64) {
	if o.bottom {
		return
	}
	ia := o.Var(a)
	ib := o.Var(b)
	o.tighten(2*ib, 2*ia, c)   // a - b <= c
	o.tighten(2*ia, 2*ib, -c)  // b - a <= -c
	o.Close()
}

// AddNeqConst enforces `v != c`.
func (o *Octagon) AddNeqConst(name string, c int64) {
	if o.bottom {
		return
	}
	v := o.Var(name)
	if o.neqConst[v] == nil {
		o.neqConst[v] = map[int64]bool{}
	}
	o.neqConst[v][c] = true
	// Tighten interval endpoints if exact match!
	lo, hi, hasLo, hasHi := o.BoundsIdx(v)
	if hasLo && lo == c {
		o.tighten(2*v, 2*v+1, addSat(-(c+1), -(c+1)))
	}
	if hasHi && hi == c {
		o.tighten(2*v+1, 2*v, addSat(c-1, c-1))
	}
	o.Close()
}

// AddNeqVar enforces `a != b`.
func (o *Octagon) AddNeqVar(a, b string) {
	if o.bottom {
		return
	}
	ia := o.Var(a)
	ib := o.Var(b)
	if ia == ib {
		o.bottom = true
		return
	}
	if ia > ib {
		ia, ib = ib, ia
	}
	o.neqVar[[2]int{ia, ib}] = true
	o.Close()
}

// ---------------------------------------------------------------------------
// Assignment Transfer Functions (Exact Relational Updates!)
// ---------------------------------------------------------------------------

// Forget removes all constraints mentioning `name` (exact projection on a closed Octagon).
func (o *Octagon) Forget(name string) {
	if o.bottom {
		return
	}
	v, ok := o.vars[name]
	if !ok {
		return
	}
	d := o.dim()
	p, n := 2*v, 2*v+1
	for i := 0; i < d; i++ {
		if i != p {
			o.m[i*d+p] = Inf
			o.m[p*d+i] = Inf
		}
		if i != n {
			o.m[i*d+n] = Inf
			o.m[n*d+i] = Inf
		}
	}
	o.m[p*d+p] = 0
	o.m[n*d+n] = 0
	delete(o.neqConst, v)
	for pair := range o.neqVar {
		if pair[0] == v || pair[1] == v {
			delete(o.neqVar, pair)
		}
	}
}

// AssignConst performs `x = c`.
func (o *Octagon) AssignConst(x string, c int64) {
	if o.bottom {
		return
	}
	o.Var(x)
	o.Forget(x)
	o.AddEqConst(x, c)
}

// AssignIncrement performs `x = x + delta` EXACTLY without losing relational facts!
// E.g. if `i < n` and we execute `i = i + 1`, we immediately know `i <= n`!
func (o *Octagon) AssignIncrement(x string, delta int64) {
	if o.bottom || delta == 0 {
		return
	}
	v := o.Var(x)
	d := o.dim()
	p, n := 2*v, 2*v+1
	for i := 0; i < d; i++ {
		if i == p || i == n {
			continue
		}
		// X_p - X_i <= c  =>  (X_p + delta) - X_i <= c + delta
		if o.m[i*d+p] < Inf {
			o.m[i*d+p] = addSat(o.m[i*d+p], delta)
		}
		// X_i - X_p <= c  =>  X_i - (X_p + delta) <= c - delta
		if o.m[p*d+i] < Inf {
			o.m[p*d+i] = addSat(o.m[p*d+i], -delta)
		}
		// X_n - X_i <= c  =>  (-x - delta) - X_i <= c - delta
		if o.m[i*d+n] < Inf {
			o.m[i*d+n] = addSat(o.m[i*d+n], -delta)
		}
		// X_i - X_n <= c  =>  X_i - (-x - delta) <= c + delta
		if o.m[n*d+i] < Inf {
			o.m[n*d+i] = addSat(o.m[n*d+i], delta)
		}
	}
	// Unary bounds: 2(x + delta) <= u + 2*delta, -2(x + delta) <= l - 2*delta
	if o.m[n*d+p] < Inf {
		o.m[n*d+p] = addSat(o.m[n*d+p], 2*delta)
	}
	if o.m[p*d+n] < Inf {
		o.m[p*d+n] = addSat(o.m[p*d+n], -2*delta)
	}
	// Shift neqConst
	if cs, ok := o.neqConst[v]; ok {
		nc := make(map[int64]bool, len(cs))
		for c := range cs {
			nc[c+delta] = true
		}
		o.neqConst[v] = nc
	}
	for pair := range o.neqVar {
		if pair[0] == v || pair[1] == v {
			delete(o.neqVar, pair)
		}
	}
	o.Close()
}

// AssignVarPlusConst performs `x = y + c`.
func (o *Octagon) AssignVarPlusConst(x, y string, c int64) {
	if o.bottom {
		return
	}
	if x == y {
		o.AssignIncrement(x, c)
		return
	}
	o.Var(x)
	o.Var(y)
	o.Forget(x)
	o.AddEq(x, y, c)
}

// AssignNeg performs `x = -y + c`.
func (o *Octagon) AssignNeg(x, y string, c int64) {
	if o.bottom {
		return
	}
	if x == y {
		v := o.Var(x)
		lo, hi, hasLo, hasHi := o.BoundsIdx(v)
		o.Forget(x)
		if hasLo {
			o.AddUpperBound(x, -lo+c)
		}
		if hasHi {
			o.AddLowerBound(x, -hi+c)
		}
		return
	}
	o.Var(x)
	o.Var(y)
	o.Forget(x)
	// x + y == c
	o.AddSumUpper(x, y, c)
	o.AddSumLower(x, y, c)
}

// AssignSum performs `x = a + b` preserving interval AND relational bounds!
func (o *Octagon) AssignSum(x, a, b string) {
	if o.bottom {
		return
	}
	ia := o.Var(a)
	ib := o.Var(b)
	alo, ahi, aHasLo, aHasHi := o.BoundsIdx(ia)
	blo, bhi, bHasLo, bHasHi := o.BoundsIdx(ib)
	// Also query exact sum bounds from the Octagon directly: `a + b <= M[2b+1][2a]` and `-a - b <= M[2b][2a+1]`!
	sumHi := o.at(2*ib+1, 2*ia)
	sumLoNeg := o.at(2*ib, 2*ia+1)

	o.Forget(x)
	if sumHi < Inf {
		o.AddUpperBound(x, sumHi)
	} else if aHasHi && bHasHi {
		o.AddUpperBound(x, addSat(ahi, bhi))
	}
	if sumLoNeg < Inf {
		o.AddLowerBound(x, -sumLoNeg)
	} else if aHasLo && bHasLo {
		o.AddLowerBound(x, addSat(alo, blo))
	}
	// Relational: if b >= 0 then x >= a (`a - x <= 0`); if b <= k then x - a <= k
	if x != a {
		if bHasLo {
			o.AddDiff(a, x, -blo) // a - x <= -blo  <=> x >= a + blo
		}
		if bHasHi {
			o.AddDiff(x, a, bhi) // x - a <= bhi
		}
	}
	if x != b {
		if aHasLo {
			o.AddDiff(b, x, -alo)
		}
		if aHasHi {
			o.AddDiff(x, b, ahi)
		}
	}
}

// AssignSub performs `x = a - b` preserving exact difference bounds!
func (o *Octagon) AssignSub(x, a, b string) {
	if o.bottom {
		return
	}
	ia := o.Var(a)
	ib := o.Var(b)
	diffHi := o.at(2*ib, 2*ia) // a - b <= diffHi
	diffLo := o.at(2*ia, 2*ib) // b - a <= diffLo => a - b >= -diffLo
	_, bhi, _, bHasHi := o.BoundsIdx(ib)
	blo, _, bHasLo, _ := o.BoundsIdx(ib)
	neqAB := o.IsNeqVarIdx(ia, ib)

	o.Forget(x)
	if diffHi < Inf {
		o.AddUpperBound(x, diffHi)
	}
	if diffLo < Inf {
		o.AddLowerBound(x, -diffLo)
	}
	if neqAB {
		o.AddNeqConst(x, 0)
	}
	if x != a {
		if bHasLo {
			o.AddDiff(x, a, -blo) // x - a <= -blo <=> x <= a - blo
		}
		if bHasHi {
			o.AddDiff(a, x, bhi) // a - x <= bhi <=> x >= a - bhi
		}
	}
}

// ---------------------------------------------------------------------------
// Lattice Operations: Join (LUB), Widen, Narrow, Subsumption
// ---------------------------------------------------------------------------

func alignDims(a, b *Octagon) (*Octagon, *Octagon) {
	ca := a.Clone()
	cb := b.Clone()
	for _, name := range cb.names {
		ca.Var(name)
	}
	for _, name := range ca.names {
		cb.Var(name)
	}
	return ca, cb
}

// Join computes the sound least upper bound (convex hull in Octagon lattice) of two states.
func Join(a, b *Octagon) *Octagon {
	if a.bottom {
		return b.Clone()
	}
	if b.bottom {
		return a.Clone()
	}
	ca, cb := alignDims(a, b)
	out := ca.Clone()
	d := out.dim()
	for i := 0; i < d; i++ {
		for j := 0; j < d; j++ {
			va := ca.m[i*d+j]
			// Map b's variable order!
			vi := cb.vars[ca.names[i/2]]*2 + (i & 1)
			vj := cb.vars[ca.names[j/2]]*2 + (j & 1)
			vb := cb.m[vi*d+vj]
			if vb > va {
				out.m[i*d+j] = vb
			} else {
				out.m[i*d+j] = va
			}
		}
	}
	// Intersect disequalities
	out.neqConst = map[int]map[int64]bool{}
	for idxA, csA := range ca.neqConst {
		idxB := cb.vars[ca.names[idxA]]
		if csB, ok := cb.neqConst[idxB]; ok {
			for c := range csA {
				if csB[c] {
					if out.neqConst[idxA] == nil {
						out.neqConst[idxA] = map[int64]bool{}
					}
					out.neqConst[idxA][c] = true
				}
			}
		}
	}
	out.neqVar = map[[2]int]bool{}
	for pairA := range ca.neqVar {
		ib0 := cb.vars[ca.names[pairA[0]]]
		ib1 := cb.vars[ca.names[pairA[1]]]
		if ib0 > ib1 {
			ib0, ib1 = ib1, ib0
		}
		if cb.neqVar[[2]int{ib0, ib1}] {
			out.neqVar[pairA] = true
		}
	}
	return out
}

// Widen applies standard Octagon widening (`prev ∇ next`) ensuring fast finite convergence on loops!
func Widen(prev, next *Octagon) *Octagon {
	if prev.bottom {
		return next.Clone()
	}
	if next.bottom {
		return prev.Clone()
	}
	cp, cn := alignDims(prev, next)
	out := cp.Clone()
	d := out.dim()
	for i := 0; i < d; i++ {
		for j := 0; j < d; j++ {
			vp := cp.m[i*d+j]
			ni := cn.vars[cp.names[i/2]]*2 + (i & 1)
			nj := cn.vars[cp.names[j/2]]*2 + (j & 1)
			vn := cn.m[ni*d+nj]
			if vn > vp {
				out.m[i*d+j] = Inf
			} else {
				out.m[i*d+j] = vp
			}
		}
	}
	out.neqConst = map[int]map[int64]bool{}
	out.neqVar = map[[2]int]bool{}
	return out
}

// Equal checks if two Octagons represent identical abstract states (for fixpoint termination).
func (o *Octagon) Equal(other *Octagon) bool {
	if o.bottom != other.bottom {
		return false
	}
	if o.bottom {
		return true
	}
	if len(o.names) != len(other.names) {
		return false
	}
	d := o.dim()
	for i := 0; i < d; i++ {
		oi, ok := other.vars[o.names[i/2]]
		if !ok {
			return false
		}
		oi = oi*2 + (i & 1)
		for j := 0; j < d; j++ {
			oj, ok2 := other.vars[o.names[j/2]]
			if !ok2 {
				return false
			}
			oj = oj*2 + (j & 1)
			if o.m[i*d+j] != other.m[oi*d+oj] {
				return false
			}
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Queries & Proof Certificates
// ---------------------------------------------------------------------------

func (o *Octagon) BoundsIdx(v int) (lo int64, hi int64, hasLo bool, hasHi bool) {
	if o.bottom {
		return 0, 0, true, true
	}
	u := o.at(2*v+1, 2*v) // 2*v <= u
	l := o.at(2*v, 2*v+1) // -2*v <= l
	if u < Inf {
		hi = floorDiv2(u)
		hasHi = true
	}
	if l < Inf {
		lo = -floorDiv2(l)
		hasLo = true
	}
	return lo, hi, hasLo, hasHi
}

func (o *Octagon) Bounds(name string) (lo int64, hi int64, hasLo bool, hasHi bool) {
	v, ok := o.vars[name]
	if !ok {
		return 0, 0, false, false
	}
	return o.BoundsIdx(v)
}

// ProvesDiff returns true iff the Octagon statically proves `a - b <= c`.
func (o *Octagon) ProvesDiff(a, b string, c int64) bool {
	if o.bottom {
		return true
	}
	ia, oka := o.vars[a]
	ib, okb := o.vars[b]
	if !oka || !okb {
		return false
	}
	return o.at(2*ib, 2*ia) <= c
}

// ProvesSumUpper returns true iff `a + b <= c`.
func (o *Octagon) ProvesSumUpper(a, b string, c int64) bool {
	if o.bottom {
		return true
	}
	ia, oka := o.vars[a]
	ib, okb := o.vars[b]
	if !oka || !okb {
		return false
	}
	return o.at(2*ib+1, 2*ia) <= c
}

// ProvesSumLower returns true iff `a + b >= c`.
func (o *Octagon) ProvesSumLower(a, b string, c int64) bool {
	if o.bottom {
		return true
	}
	ia, oka := o.vars[a]
	ib, okb := o.vars[b]
	if !oka || !okb {
		return false
	}
	return o.at(2*ib, 2*ia+1) <= -c
}

// ProvesLower returns true iff `name >= c`.
func (o *Octagon) ProvesLower(name string, c int64) bool {
	if o.bottom {
		return true
	}
	lo, _, hasLo, _ := o.Bounds(name)
	return hasLo && lo >= c
}

// ProvesUpper returns true iff `name <= c`.
func (o *Octagon) ProvesUpper(name string, c int64) bool {
	if o.bottom {
		return true
	}
	_, hi, _, hasHi := o.Bounds(name)
	return hasHi && hi <= c
}

// ProvesNonZero returns true iff `name != 0` is statically guaranteed (via `> 0`, `< 0`, or explicit `!= 0`).
func (o *Octagon) ProvesNonZero(name string) bool {
	if o.bottom {
		return true
	}
	v, ok := o.vars[name]
	if !ok {
		return false
	}
	lo, hi, hasLo, hasHi := o.BoundsIdx(v)
	if (hasLo && lo > 0) || (hasHi && hi < 0) {
		return true
	}
	if cs, ok := o.neqConst[v]; ok && cs[0] {
		return true
	}
	return false
}

func (o *Octagon) IsNeqVarIdx(a, b int) bool {
	if a == b {
		return false
	}
	// If a < b or b < a in Octagon, they are definitely unequal!
	if o.at(2*b, 2*a) <= -1 || o.at(2*a, 2*b) <= -1 {
		return true
	}
	if a > b {
		a, b = b, a
	}
	return o.neqVar[[2]int{a, b}]
}

// DescribeVar formats the strongest known Octagon bounds on `name` for diagnostics & counterexamples.
func (o *Octagon) DescribeVar(name string) string {
	v, ok := o.vars[name]
	if !ok {
		return name + " is unconstrained"
	}
	lo, hi, hasLo, hasHi := o.BoundsIdx(v)
	var parts []string
	if hasLo && hasHi {
		if lo == hi {
			parts = append(parts, fmt.Sprintf("%s == %d", name, lo))
		} else {
			parts = append(parts, fmt.Sprintf("%d <= %s <= %d", lo, name, hi))
		}
	} else if hasLo {
		parts = append(parts, fmt.Sprintf("%s >= %d", name, lo))
	} else if hasHi {
		parts = append(parts, fmt.Sprintf("%s <= %d", name, hi))
	}
	// Include relational facts against other vars (e.g. `i - len(v) <= 0`)
	for otherName, ov := range o.vars {
		if ov == v {
			continue
		}
		if c := o.at(2*ov, 2*v); c < Inf && c >= -1000 && c <= 1000 {
			if c == 0 {
				parts = append(parts, fmt.Sprintf("%s <= %s", name, otherName))
			} else if c == -1 {
				parts = append(parts, fmt.Sprintf("%s < %s", name, otherName))
			} else if c > 0 {
				parts = append(parts, fmt.Sprintf("%s <= %s + %d", name, otherName, c))
			} else {
				parts = append(parts, fmt.Sprintf("%s + %d <= %s", name, -c, otherName))
			}
		}
	}
	if len(parts) == 0 {
		return name + " is unconstrained"
	}
	return strings.Join(parts, ", ")
}
