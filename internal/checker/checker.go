package checker

import (
	"fmt"
	"ichor/internal/ast"
	"ichor/internal/diag"
	"ichor/internal/lexer"
	"ichor/internal/module"
	"ichor/internal/types"
	"strings"
)

// SymbolKind classifies declarations for semantic resolution, LSP hover, and go-to-definition.
type SymbolKind int

const (
	SymVar SymbolKind = iota
	SymParam
	SymFn
	SymStruct
	SymEnum
	SymTrait
	SymEffect
	SymHandler
	SymTypeAlias
	SymConst
	SymStatic
	SymModule
	SymVariant
)

// Symbol holds full resolved metadata for any identifier or declaration.
type Symbol struct {
	Name       string
	Module     string
	Kind       SymbolKind
	Vis        ast.Visibility
	Type       types.Type
	IsMut      bool
	IsRef      bool
	IsMust     bool
	DefSpan    diag.Span
	Decl       ast.Item
	EffectDecl *ast.EffectDecl
	FnDecl     *ast.FnDecl
	StructDecl *ast.StructDecl
	EnumDecl   *ast.EnumDecl
	TraitDecl  *ast.TraitDecl
	AliasDecl  *ast.TypeAliasDecl
	Projs      []ast.FieldProjection // split-borrow parameter projections
}

// TraitImpl records an `impl [Generics] Trait for Target` (supporting concrete AND blanket impls!).
type TraitImpl struct {
	Module     string
	TraitName  string
	TargetName string // "" for blanket impl `impl[T: Display] ToString for T`
	IsBlanket  bool
	Bounds     []string // required trait bounds for blanket impl
	Methods    map[string]*ast.FnDecl
	Decl       *ast.ImplDecl
}

// Result holds the complete output of semantic analysis for downstream IR, borrow, Octagon, and LSP passes.
type Result struct {
	Program     *module.Program
	ExprTypes   map[ast.Expr]types.Type
	ExprEffects map[ast.Expr]*types.EffectRow
	IdentSyms   map[ast.Expr]*Symbol // for LSP go-to-definition & hover!
	Symbols     map[string]map[string]*Symbol
	Methods     map[string]map[string]*ast.FnDecl // TypeName -> MethodName -> FnDecl
	MethodSigs  map[string]map[string]*types.FnType
	Traits      map[string]*ast.TraitDecl
	TraitImpls  []*TraitImpl
	Effects     map[string]*ast.EffectDecl
	Handlers    map[string]*ast.HandlerDecl
	Structs     map[string]*types.StructType
	Enums       map[string]*types.EnumType
	Refined     map[string]*types.RefinedType
	CallGraph   map[string]map[string]bool // caller -> set of callees (for `ichor audit`!)
	FnEffects   map[string]*types.EffectRow
	ExternFns   map[string]string // fn name -> sandbox ("wasm" / "native")
}

// Checker runs full static type checking, trait/blanket-impl resolution, effect row checking,
// match exhaustiveness, tagged-literal validation, and view DSL checking.
type Checker struct {
	prog *module.Program
	bag  *diag.Bag
	res  *Result

	nextTVar int
	curMod   string
	curFn    *ast.FnDecl
	curFnKey string
	curRet   types.Type
	curEffs  *types.EffectRow
	curThrow []types.Type
	inPure   bool // true inside `comptime`
	inMain   bool // true in `main` / `test` / `property` (top-level ambient runtime available)
	inHandle bool // true inside `handle` arm (permits `resume`)

	// Lexical scope stack of local variables
	scopes []map[string]*Symbol
	// Active effect handlers in lexical `with`/`handle` blocks
	activeHandled []map[string]bool
	// Per-module import bindings: modKey -> localAlias -> targetModKey
	modAliases map[string]map[string]string
	// Per-module selective symbol imports: modKey -> localName -> *Symbol
	modImports map[string]map[string]*Symbol
	// Per-module glob imports: modKey -> []targetModKey
	modGlobs map[string][]string
	// Active type parameters in scope (for generic fns/structs/impls)
	typeParams   map[string]*types.TypeParam
	effectParams map[string]bool
	selfType     types.Type
}

// Check runs full semantic verification across an entire multi-module program.
func Check(prog *module.Program, bag *diag.Bag) *Result {
	c := &Checker{
		prog: prog,
		bag:  bag,
		res: &Result{
			Program:     prog,
			ExprTypes:   map[ast.Expr]types.Type{},
			ExprEffects: map[ast.Expr]*types.EffectRow{},
			IdentSyms:   map[ast.Expr]*Symbol{},
			Symbols:     map[string]map[string]*Symbol{},
			Methods:     map[string]map[string]*ast.FnDecl{},
			MethodSigs:  map[string]map[string]*types.FnType{},
			Traits:      map[string]*ast.TraitDecl{},
			Effects:     map[string]*ast.EffectDecl{},
			Handlers:    map[string]*ast.HandlerDecl{},
			Structs:     map[string]*types.StructType{},
			Enums:       map[string]*types.EnumType{},
			Refined:     map[string]*types.RefinedType{},
			CallGraph:   map[string]map[string]bool{},
			FnEffects:   map[string]*types.EffectRow{},
			ExternFns:   map[string]string{},
		},
		modAliases:   map[string]map[string]string{},
		modImports:   map[string]map[string]*Symbol{},
		modGlobs:     map[string][]string{},
		typeParams:   map[string]*types.TypeParam{},
		effectParams: map[string]bool{},
	}

	c.registerBuiltins()
	// Pass 1: collect all top-level type, trait, effect, handler, and function declarations
	for _, mk := range prog.Order {
		c.collectDeclarations(mk, prog.Modules[mk].File)
	}
	// Pass 2: resolve imports across modules
	for _, mk := range prog.Order {
		c.resolveImports(mk, prog.Modules[mk].File)
	}
	// Pass 3: populate struct fields, enum variants, refined aliases, fn & method signatures
	for _, mk := range prog.Order {
		c.resolveSignatures(mk, prog.Modules[mk].File)
	}
	// Pass 4: verify trait impl completeness and method contracts
	c.verifyTraitImpls()
	// Pass 5: typecheck & effect-check all bodies, tests, properties, consts, statics
	for _, mk := range prog.Order {
		c.checkModuleBodies(mk, prog.Modules[mk].File)
	}

	return c.res
}

func (c *Checker) freshTVar() *types.TypeVar {
	c.nextTVar++
	return &types.TypeVar{ID: c.nextTVar}
}

func (c *Checker) pushScope() {
	c.scopes = append(c.scopes, map[string]*Symbol{})
}

func (c *Checker) popScope() {
	c.scopes = c.scopes[:len(c.scopes)-1]
}

func (c *Checker) declareLocal(sym *Symbol) {
	c.scopes[len(c.scopes)-1][sym.Name] = sym
}

func (c *Checker) lookupLocal(name string) *Symbol {
	for i := len(c.scopes) - 1; i >= 0; i-- {
		if s, ok := c.scopes[i][name]; ok {
			return s
		}
	}
	return nil
}

func (c *Checker) registerBuiltins() {
	c.res.Symbols["<builtin>"] = map[string]*Symbol{}
	regStruct := func(name string, tier ast.ResourceTier, tparams ...string) {
		st := &types.StructType{
			Module:     "<builtin>",
			Name:       name,
			Tier:       tier,
			TypeParams: tparams,
			Builtin:    true,
		}
		c.res.Structs[name] = st
		c.res.Symbols["<builtin>"][name] = &Symbol{Name: name, Module: "<builtin>", Kind: SymStruct, Vis: ast.VisPub, Type: st}
	}
	// Generic zero-GC collections (ONE Vec[T], ONE Map[K, V], ONE Set[T] — zero duplication!)
	regStruct("Vec", ast.TierAffine, "T")
	regStruct("Map", ast.TierAffine, "K", "V")
	regStruct("HashMap", ast.TierAffine, "K", "V")
	regStruct("StrVec", ast.TierAffine)
	regStruct("StrMap", ast.TierAffine)
	regStruct("Set", ast.TierAffine, "T")
	regStruct("Deque", ast.TierAffine, "T")
	regStruct("BinaryHeap", ast.TierAffine, "T")
	regStruct("Iter", ast.TierAffine, "T")
	regStruct("Box", ast.TierAffine, "T")
	regStruct("Shared", ast.TierAffine, "T")
	regStruct("Mutex", ast.TierAffine, "T")
	regStruct("Channel", ast.TierAffine, "T")
	regStruct("Bytes", ast.TierAffine)
	regStruct("StringBuilder", ast.TierAffine)
	regStruct("BitSet", ast.TierAffine)
	regStruct("Arena", ast.TierAffine)
	regStruct("JsonDoc", ast.TierAffine)
	regStruct("JsonBuilder", ast.TierAffine)
	regStruct("Regex", ast.TierAffine)
	regStruct("Cli", ast.TierAffine)
	regStruct("HttpServer", ast.TierAffine)
	regStruct("Request", ast.TierAffine)
	regStruct("Response", ast.TierAffine)
	regStruct("HttpResp", ast.TierAffine)
	regStruct("UiNode", ast.TierAffine)
	regStruct("Rng", ast.TierAffine)
	regStruct("AtomicI64", ast.TierAffine)
	regStruct("Type", ast.TierCopy)
	regStruct("FieldMeta", ast.TierCopy)
	// Built-in `must` linear obligations (must be closed/committed/joined!)
	regStruct("File", ast.TierMust)
	regStruct("Tx", ast.TierMust)
	regStruct("Task", ast.TierMust, "T")

	// Core Option[T] and Result[T, E] generic enums
	tParam := &types.TypeParam{Name: "T"}
	eParam := &types.TypeParam{Name: "E"}
	optEnum := &types.EnumType{
		Module:     "<builtin>",
		Name:       "Option",
		TypeParams: []string{"T"},
		Variants: []types.VariantInfo{
			{Name: "None", Tag: 0},
			{Name: "Some", Tag: 1, Fields: []types.FieldInfo{{Name: "_0", Type: tParam}}},
		},
	}
	resEnum := &types.EnumType{
		Module:     "<builtin>",
		Name:       "Result",
		TypeParams: []string{"T", "E"},
		Variants: []types.VariantInfo{
			{Name: "Ok", Tag: 0, Fields: []types.FieldInfo{{Name: "_0", Type: tParam}}},
			{Name: "Err", Tag: 1, Fields: []types.FieldInfo{{Name: "_0", Type: eParam}}},
		},
	}
	c.res.Enums["Option"] = optEnum
	c.res.Enums["Result"] = resEnum
	c.res.Symbols["<builtin>"]["Option"] = &Symbol{Name: "Option", Module: "<builtin>", Kind: SymEnum, Vis: ast.VisPub, Type: optEnum}
	c.res.Symbols["<builtin>"]["Result"] = &Symbol{Name: "Result", Module: "<builtin>", Kind: SymEnum, Vis: ast.VisPub, Type: resEnum}

	// Built-in print/println/eprint/eprintln/panic/format
	regFn := func(name string, sig *types.FnType) {
		c.res.Symbols["<builtin>"][name] = &Symbol{Name: name, Module: "<builtin>", Kind: SymFn, Vis: ast.VisPub, Type: sig}
	}
	regFn("println", &types.FnType{Params: []types.Type{c.freshTVar()}, Ret: types.Unit, Effects: types.NewEffectRow("io.Stdout")})
	regFn("print", &types.FnType{Params: []types.Type{c.freshTVar()}, Ret: types.Unit, Effects: types.NewEffectRow("io.Stdout")})
	regFn("eprintln", &types.FnType{Params: []types.Type{c.freshTVar()}, Ret: types.Unit, Effects: types.NewEffectRow("io.Stderr")})
	regFn("eprint", &types.FnType{Params: []types.Type{c.freshTVar()}, Ret: types.Unit, Effects: types.NewEffectRow("io.Stderr")})
	regFn("to_str", &types.FnType{Params: []types.Type{c.freshTVar()}, Ret: types.Str, Effects: types.PureRow()})
	regFn("panic", &types.FnType{Params: []types.Type{types.Str}, Ret: types.Never, Effects: types.PureRow()})

	// Built-in effect names so `with fs.Read + Clock` works even without importing std.effects
	for _, eff := range []string{
		"io.Stdout", "io.Stderr", "io.Stdin",
		"fs.Read", "fs.Write", "net.Http", "net.Listen",
		"Clock", "Random", "Env", "Log", "Async", "Yield", "Fail", "State", "Trace",
		"task.Async", "task.Clock",
	} {
		if _, exists := c.res.Effects[eff]; !exists {
			c.res.Effects[eff] = &ast.EffectDecl{Name: eff}
		}
	}
}

func (c *Checker) collectDeclarations(modKey string, f *ast.File) {
	if _, ok := c.res.Symbols[modKey]; !ok {
		c.res.Symbols[modKey] = map[string]*Symbol{}
	}
	syms := c.res.Symbols[modKey]

	for _, it := range f.Items {
		switch d := it.(type) {
		case *ast.FnDecl:
			syms[d.Name] = &Symbol{
				Name: d.Name, Module: modKey, Kind: SymFn, Vis: d.Vis,
				IsMust: d.IsMust, DefSpan: d.Span, Decl: d, FnDecl: d,
			}
		case *ast.StructDecl:
			tparams := make([]string, 0, len(d.Generics))
			var origins []string
			for _, g := range d.Generics {
				if g.IsOrigin {
					origins = append(origins, g.Name)
				} else if !g.IsEffect {
					tparams = append(tparams, g.Name)
				}
			}
			st := &types.StructType{
				Module:     modKey,
				Name:       d.Name,
				Tier:       d.Tier,
				TypeParams: tparams,
				Origins:    origins,
			}
			c.res.Structs[d.Name] = st
			syms[d.Name] = &Symbol{
				Name: d.Name, Module: modKey, Kind: SymStruct, Vis: d.Vis,
				IsMust: d.Tier == ast.TierMust, Type: st, DefSpan: d.Span, Decl: d, StructDecl: d,
			}
		case *ast.EnumDecl:
			tparams := make([]string, 0, len(d.Generics))
			for _, g := range d.Generics {
				if !g.IsEffect && !g.IsOrigin {
					tparams = append(tparams, g.Name)
				}
			}
			et := &types.EnumType{
				Module:     modKey,
				Name:       d.Name,
				Tier:       d.Tier,
				TypeParams: tparams,
			}
			c.res.Enums[d.Name] = et
			syms[d.Name] = &Symbol{
				Name: d.Name, Module: modKey, Kind: SymEnum, Vis: d.Vis,
				IsMust: d.Tier == ast.TierMust, Type: et, DefSpan: d.Span, Decl: d, EnumDecl: d,
			}
		case *ast.TypeAliasDecl:
			syms[d.Name] = &Symbol{
				Name: d.Name, Module: modKey, Kind: SymTypeAlias, Vis: d.Vis,
				DefSpan: d.Span, Decl: d, AliasDecl: d,
			}
		case *ast.TraitDecl:
			c.res.Traits[d.Name] = d
			syms[d.Name] = &Symbol{
				Name: d.Name, Module: modKey, Kind: SymTrait, Vis: d.Vis,
				DefSpan: d.Span, Decl: d, TraitDecl: d,
			}
		case *ast.EffectDecl:
			c.res.Effects[d.Name] = d
			syms[d.Name] = &Symbol{
				Name: d.Name, Module: modKey, Kind: SymEffect, Vis: d.Vis,
				DefSpan: d.Span, Decl: d, EffectDecl: d,
			}
		case *ast.HandlerDecl:
			c.res.Handlers[d.Name] = d
			syms[d.Name] = &Symbol{
				Name: d.Name, Module: modKey, Kind: SymHandler, Vis: d.Vis,
				DefSpan: d.Span, Decl: d,
			}
		case *ast.ConstDecl:
			syms[d.Name] = &Symbol{
				Name: d.Name, Module: modKey, Kind: SymConst, Vis: d.Vis,
				DefSpan: d.Span, Decl: d,
			}
		case *ast.StaticDecl:
			syms[d.Name] = &Symbol{
				Name: d.Name, Module: modKey, Kind: SymStatic, Vis: d.Vis,
				IsMut: d.IsMut, DefSpan: d.Span, Decl: d,
			}
		case *ast.ExternDecl:
			for _, fn := range d.Fns {
				c.res.ExternFns[fn.Name] = d.Sandbox
				syms[fn.Name] = &Symbol{
					Name: fn.Name, Module: modKey, Kind: SymFn, Vis: fn.Vis,
					DefSpan: fn.Span, Decl: fn, FnDecl: fn,
				}
			}
		}
	}
}

func (c *Checker) resolveImports(modKey string, f *ast.File) {
	c.modAliases[modKey] = map[string]string{}
	c.modImports[modKey] = map[string]*Symbol{}

	// Auto-import std.prelude public items
	if preludeSyms, ok := c.res.Symbols["std.prelude"]; ok {
		for name, sym := range preludeSyms {
			if sym.Vis == ast.VisPub {
				c.modImports[modKey][name] = sym
			}
		}
	}

	for _, it := range f.Items {
		u, ok := it.(*ast.UseDecl)
		if !ok {
			continue
		}
		targetKey := strings.Join(u.Path, ".")
		targetSyms, ok := c.res.Symbols[targetKey]
		if !ok {
			continue
		}
		if u.Glob {
			c.modGlobs[modKey] = append(c.modGlobs[modKey], targetKey)
			for name, sym := range targetSyms {
				if sym.Vis == ast.VisPub {
					c.modImports[modKey][name] = sym
				}
			}
			continue
		}
		if len(u.Items) > 0 {
			for _, spec := range u.Items {
				sym, found := targetSyms[spec.Name]
				if !found {
					c.bag.Error("unknown_module_item", spec.Span,
						fmt.Sprintf("module `%s` has no item `%s`", targetKey, spec.Name))
					continue
				}
				if targetKey != modKey && sym.Vis != ast.VisPub {
					c.bag.Error("private_item", spec.Span,
						fmt.Sprintf("item `%s` in module `%s` is private", spec.Name, targetKey),
						"mark it `pub` to export from its module")
					continue
				}
				localName := spec.Name
				if spec.Alias != "" {
					localName = spec.Alias
				}
				c.modImports[modKey][localName] = sym
			}
			continue
		}
		alias := u.Path[len(u.Path)-1]
		if u.Alias != "" {
			alias = u.Alias
		}
		c.modAliases[modKey][alias] = targetKey
	}
}

func (c *Checker) resolveSignatures(modKey string, f *ast.File) {
	c.curMod = modKey
	syms := c.res.Symbols[modKey]

	// First pass: resolve type aliases & refined types
	for _, it := range f.Items {
		if td, ok := it.(*ast.TypeAliasDecl); ok {
			c.pushGenerics(td.Generics)
			base := c.resolveTypeExpr(td.Target)
			c.popGenerics()
			var resolved types.Type = base
			if td.Predicate != nil {
				rt := &types.RefinedType{
					Name:   td.Name,
					Binder: "self",
					Base:   base,
					Pred:   td.Predicate,
				}
				c.res.Refined[td.Name] = rt
				resolved = rt
			}
			syms[td.Name].Type = resolved
		}
	}

	// Second pass: struct fields & enum variants
	for _, it := range f.Items {
		switch d := it.(type) {
		case *ast.StructDecl:
			c.pushGenerics(d.Generics)
			st := c.res.Structs[d.Name]
			st.Fields = make([]types.FieldInfo, 0, len(d.Fields))
			for _, fl := range d.Fields {
				st.Fields = append(st.Fields, types.FieldInfo{
					Name: fl.Name,
					Vis:  fl.Vis,
					Type: c.resolveTypeExpr(fl.Type),
				})
			}
			c.popGenerics()
		case *ast.EnumDecl:
			c.pushGenerics(d.Generics)
			et := c.res.Enums[d.Name]
			et.Variants = make([]types.VariantInfo, 0, len(d.Variants))
			for idx, v := range d.Variants {
				vi := types.VariantInfo{Name: v.Name, Tag: idx, Named: v.Named}
				for _, fl := range v.Fields {
					vi.Fields = append(vi.Fields, types.FieldInfo{
						Name: fl.Name,
						Vis:  ast.VisPub,
						Type: c.resolveTypeExpr(fl.Type),
					})
				}
				et.Variants = append(et.Variants, vi)
			}
			c.popGenerics()
		}
	}

	// Third pass: function, extern, const, static, and impl signatures
	for _, it := range f.Items {
		switch d := it.(type) {
		case *ast.FnDecl:
			sig := c.resolveFnSig(d, nil)
			syms[d.Name].Type = sig
			c.res.FnEffects[modKey+"."+d.Name] = sig.Effects
		case *ast.ExternDecl:
			for _, fn := range d.Fns {
				sig := c.resolveFnSig(fn, nil)
				syms[fn.Name].Type = sig
			}
		case *ast.ConstDecl:
			if d.Type != nil {
				syms[d.Name].Type = c.resolveTypeExpr(d.Type)
			}
		case *ast.StaticDecl:
			if d.Type != nil {
				syms[d.Name].Type = c.resolveTypeExpr(d.Type)
			}
		case *ast.ImplDecl:
			c.pushGenerics(d.Generics)
			targetTy := c.resolveTypeExpr(d.Target)
			c.selfType = targetTy
			targetName := typeHeadName(targetTy)
			isBlanket := false
			var blanketBounds []string
			if tp, ok := types.Resolve(targetTy).(*types.TypeParam); ok {
				isBlanket = true
				targetName = ""
				blanketBounds = tp.Bounds
			}
			if d.Trait != nil {
				trTy := c.resolveTypeExpr(d.Trait)
				trName := typeHeadName(trTy)
				ti := &TraitImpl{
					Module:     modKey,
					TraitName:  trName,
					TargetName: targetName,
					IsBlanket:  isBlanket,
					Bounds:     blanketBounds,
					Methods:    map[string]*ast.FnDecl{},
					Decl:       d,
				}
				for _, m := range d.Methods {
					ti.Methods[m.Name] = m
					msig := c.resolveFnSig(m, targetTy)
					if targetName != "" {
						c.registerMethod(targetName, m, msig)
					}
					c.res.FnEffects[targetName+"."+m.Name] = msig.Effects
				}
				c.res.TraitImpls = append(c.res.TraitImpls, ti)
			} else if targetName != "" {
				for _, m := range d.Methods {
					msig := c.resolveFnSig(m, targetTy)
					c.registerMethod(targetName, m, msig)
					c.res.FnEffects[targetName+"."+m.Name] = msig.Effects
				}
			}
			c.selfType = nil
			c.popGenerics()
		}
	}
}

func (c *Checker) registerMethod(typeName string, m *ast.FnDecl, sig *types.FnType) {
	if _, ok := c.res.Methods[typeName]; !ok {
		c.res.Methods[typeName] = map[string]*ast.FnDecl{}
		c.res.MethodSigs[typeName] = map[string]*types.FnType{}
	}
	c.res.Methods[typeName][m.Name] = m
	c.res.MethodSigs[typeName][m.Name] = sig
}

func (c *Checker) pushGenerics(gs []ast.GenericParam) {
	c.typeParams = map[string]*types.TypeParam{}
	c.effectParams = map[string]bool{}
	for _, g := range gs {
		if g.IsEffect {
			c.effectParams[g.Name] = true
			continue
		}
		if g.IsOrigin {
			continue
		}
		var bounds []string
		for _, b := range g.Bounds {
			if nt, ok := b.(*ast.NamedType); ok && len(nt.Path) > 0 {
				bounds = append(bounds, nt.Path[len(nt.Path)-1])
			}
		}
		c.typeParams[g.Name] = &types.TypeParam{Name: g.Name, Bounds: bounds}
	}
}

func (c *Checker) popGenerics() {
	c.typeParams = map[string]*types.TypeParam{}
	c.effectParams = map[string]bool{}
}

func (c *Checker) resolveFnSig(d *ast.FnDecl, selfTy types.Type) *types.FnType {
	prevTP := c.typeParams
	prevEP := c.effectParams
	// Merge method generics on top of impl generics
	mergedTP := map[string]*types.TypeParam{}
	for k, v := range prevTP {
		mergedTP[k] = v
	}
	mergedEP := map[string]bool{}
	for k, v := range prevEP {
		mergedEP[k] = v
	}
	var tnames []string
	var enames []string
	for _, g := range d.Generics {
		if g.IsEffect {
			mergedEP[g.Name] = true
			enames = append(enames, g.Name)
		} else if !g.IsOrigin {
			var bounds []string
			for _, b := range g.Bounds {
				if nt, ok := b.(*ast.NamedType); ok && len(nt.Path) > 0 {
					bounds = append(bounds, nt.Path[len(nt.Path)-1])
				}
			}
			mergedTP[g.Name] = &types.TypeParam{Name: g.Name, Bounds: bounds}
			tnames = append(tnames, g.Name)
		}
	}
	c.typeParams = mergedTP
	c.effectParams = mergedEP
	defer func() {
		c.typeParams = prevTP
		c.effectParams = prevEP
	}()

	sig := &types.FnType{
		TypeParams: tnames,
		EffectVars: enames,
		Ret:        types.Unit,
		Effects:    types.PureRow(),
		IsMust:     d.IsMust,
	}
	for _, pr := range d.Params {
		var pt types.Type
		if pr.IsSelf && pr.Type == nil && selfTy != nil {
			pt = selfTy
		} else if pr.Type != nil {
			pt = c.resolveTypeExpr(pr.Type)
		} else {
			pt = c.freshTVar()
		}
		sig.Params = append(sig.Params, pt)
		sig.ParamModes = append(sig.ParamModes, pr.Mode)
	}
	if d.RetType != nil {
		sig.Ret = c.resolveTypeExpr(d.RetType)
	}
	for _, eff := range d.Effects {
		name := strings.Join(eff.Path, ".")
		if c.effectParams[name] {
			sig.Effects.RowVar = name
		} else {
			sig.Effects.Effects[name] = true
		}
	}
	for _, th := range d.Throws {
		sig.Throws = append(sig.Throws, c.resolveTypeExpr(th))
	}
	return sig
}

func (c *Checker) resolveTypeExpr(te ast.TypeExpr) types.Type {
	if te == nil {
		return types.Unit
	}
	switch x := te.(type) {
	case *ast.NamedType:
		name := strings.Join(x.Path, ".")
		if name == "Self" && c.selfType != nil {
			return c.selfType
		}
		if tp, ok := c.typeParams[name]; ok {
			return tp
		}
		if pt, ok := types.PrimByName[name]; ok {
			return pt
		}
		// Resolve local/imported/builtin symbol
		sym := c.lookupTypeSym(x.Path)
		if sym != nil {
			switch sym.Kind {
			case SymTypeAlias:
				if sym.Type != nil {
					return sym.Type
				}
			case SymStruct:
				st := sym.Type.(*types.StructType)
				if len(x.TypeArgs) > 0 {
					args := make([]types.Type, len(x.TypeArgs))
					mapping := map[string]types.Type{}
					for i, a := range x.TypeArgs {
						args[i] = c.resolveTypeExpr(a)
						if i < len(st.TypeParams) {
							mapping[st.TypeParams[i]] = args[i]
						}
					}
					inst := types.Subst(st, mapping).(*types.StructType)
					inst.TypeArgs = args
					if len(x.Provenance) > 0 {
						inst.Origins = x.Provenance
					}
					return inst
				}
				if len(st.TypeParams) > 0 {
					// Default generic args to fresh type vars (or i64 for bare Vec in shorthand)
					cp := *st
					cp.TypeArgs = make([]types.Type, len(st.TypeParams))
					for i := range st.TypeParams {
						cp.TypeArgs[i] = c.freshTVar()
					}
					return &cp
				}
				return st
			case SymEnum:
				et := sym.Type.(*types.EnumType)
				if len(x.TypeArgs) > 0 {
					args := make([]types.Type, len(x.TypeArgs))
					mapping := map[string]types.Type{}
					for i, a := range x.TypeArgs {
						args[i] = c.resolveTypeExpr(a)
						if i < len(et.TypeParams) {
							mapping[et.TypeParams[i]] = args[i]
						}
					}
					inst := types.Subst(et, mapping).(*types.EnumType)
					inst.TypeArgs = args
					return inst
				}
				if len(et.TypeParams) > 0 {
					cp := *et
					cp.TypeArgs = make([]types.Type, len(et.TypeParams))
					for i := range et.TypeParams {
						cp.TypeArgs[i] = c.freshTVar()
					}
					return &cp
				}
				return et
			case SymTrait:
				return &types.DynTraitType{TraitName: sym.Name}
			}
		}
		if st, ok := c.res.Structs[name]; ok {
			return st
		}
		if et, ok := c.res.Enums[name]; ok {
			return et
		}
		if rt, ok := c.res.Refined[name]; ok {
			return rt
		}
		c.bag.Error("unknown_type", x.Span, fmt.Sprintf("unknown type `%s`", name))
		return types.ErrType
	case *ast.RefType:
		return &types.RefType{Mut: x.Mut, Inner: c.resolveTypeExpr(x.Inner), Provenance: x.Provenance}
	case *ast.SliceType:
		return &types.SliceType{Mut: x.Mut, Elem: c.resolveTypeExpr(x.Elem), Provenance: x.Provenance}
	case *ast.ArrayType:
		n := int64(0)
		if il, ok := x.Len.(*ast.IntLitExpr); ok {
			n = il.Value
		}
		return &types.ArrayType{Elem: c.resolveTypeExpr(x.Elem), Len: n}
	case *ast.TupleType:
		if len(x.Elems) == 0 {
			return types.Unit
		}
		elems := make([]types.Type, len(x.Elems))
		for i, e := range x.Elems {
			elems[i] = c.resolveTypeExpr(e)
		}
		return &types.TupleType{Elems: elems}
	case *ast.DynType:
		tr := c.resolveTypeExpr(x.Trait)
		tname := typeHeadName(tr)
		if _, ok := c.res.Traits[tname]; !ok {
			if nt, ok2 := x.Trait.(*ast.NamedType); ok2 && len(nt.Path) > 0 {
				tname = nt.Path[len(nt.Path)-1]
			}
		}
		return &types.DynTraitType{TraitName: tname}
	case *ast.UnionType:
		mems := make([]types.Type, len(x.Members))
		for i, m := range x.Members {
			mems[i] = c.resolveTypeExpr(m)
		}
		return types.MakeUnion(mems...)
	case *ast.RefinedType:
		return &types.RefinedType{
			Binder: x.Binder,
			Base:   c.resolveTypeExpr(x.Base),
			Pred:   x.Pred,
		}
	case *ast.FnType:
		ft := &types.FnType{
			IsOwn:   x.IsOwn,
			IsOnce:  x.IsOnce,
			IsMut:   x.IsMut,
			Ret:     types.Unit,
			Effects: types.PureRow(),
		}
		for _, pt := range x.Params {
			ft.Params = append(ft.Params, c.resolveTypeExpr(pt))
		}
		if x.Ret != nil {
			ft.Ret = c.resolveTypeExpr(x.Ret)
		}
		for _, eff := range x.Effects {
			name := strings.Join(eff.Path, ".")
			if c.effectParams[name] {
				ft.Effects.RowVar = name
			} else {
				ft.Effects.Effects[name] = true
			}
		}
		return ft
	default:
		return types.ErrType
	}
}

func (c *Checker) lookupTypeSym(path []string) *Symbol {
	if len(path) == 1 {
		name := path[0]
		if s, ok := c.res.Symbols[c.curMod][name]; ok {
			return s
		}
		if s, ok := c.modImports[c.curMod][name]; ok {
			return s
		}
		if s, ok := c.res.Symbols["<builtin>"][name]; ok {
			return s
		}
		return nil
	}
	if len(path) == 2 {
		if targetMod, ok := c.modAliases[c.curMod][path[0]]; ok {
			return c.res.Symbols[targetMod][path[1]]
		}
	}
	return nil
}

func (c *Checker) verifyTraitImpls() {
	for _, ti := range c.res.TraitImpls {
		tr, ok := c.res.Traits[ti.TraitName]
		if !ok {
			c.bag.Error("unknown_trait", ti.Decl.Span, fmt.Sprintf("unknown trait `%s`", ti.TraitName))
			continue
		}
		for _, req := range tr.Methods {
			if req.Body != nil || req.ExprBody != nil {
				// Default trait method: inherit if not overridden!
				if _, ok := ti.Methods[req.Name]; !ok && ti.TargetName != "" {
					c.registerMethod(ti.TargetName, req, c.resolveFnSig(req, c.res.Structs[ti.TargetName]))
				}
				continue
			}
			if _, ok := ti.Methods[req.Name]; !ok {
				c.bag.Error("missing_trait_method", ti.Decl.Span,
					fmt.Sprintf("impl of trait `%s` for `%s` is missing required method `%s`",
						ti.TraitName, ti.TargetName, req.Name))
			}
		}
	}
}

// Implements checks whether `ty` satisfies `traitName` (via direct impl OR blanket impl!).
func (c *Checker) Implements(ty types.Type, traitName string) bool {
	ty = types.UnwrapRefined(types.Resolve(ty))
	if ty == types.ErrType || ty == types.Never {
		return true
	}
	if tp, ok := ty.(*types.TypeParam); ok {
		for _, b := range tp.Bounds {
			if b == traitName {
				return true
			}
		}
	}
	if dt, ok := ty.(*types.DynTraitType); ok && dt.TraitName == traitName {
		return true
	}
	// Built-in traits for primitives & structural unions
	if _, ok := ty.(*types.PrimType); ok {
		switch traitName {
		case "Eq", "Ord", "Hash", "Display", "Show", "Clone", "Copy", "Drop":
			return true
		}
	}
	if ut, ok := ty.(*types.UnionType); ok && (traitName == "Display" || traitName == "Show") {
		// Structural error union automatically implements Display iff every member does!
		for _, m := range ut.Members {
			if !c.Implements(m, traitName) {
				return false
			}
		}
		return true
	}
	tname := typeHeadName(ty)
	for _, ti := range c.res.TraitImpls {
		if ti.TraitName != traitName {
			continue
		}
		if !ti.IsBlanket && ti.TargetName == tname {
			return true
		}
		if ti.IsBlanket {
			allOk := true
			for _, b := range ti.Bounds {
				if !c.Implements(ty, b) {
					allOk = false
					break
				}
			}
			if allOk {
				return true
			}
		}
	}
	return false
}

func typeHeadName(t types.Type) string {
	t = types.UnwrapRef(types.UnwrapRefined(types.Resolve(t)))
	switch x := t.(type) {
	case *types.StructType:
		return x.Name
	case *types.EnumType:
		return x.Name
	case *types.PrimType:
		return x.String()
	case *types.DynTraitType:
		return x.TraitName
	case *types.TypeParam:
		return x.Name
	default:
		return t.String()
	}
}

// ---------------------------------------------------------------------------
// Pass 5: Checking Function, Impl, Test, and Property Bodies
// ---------------------------------------------------------------------------

func (c *Checker) checkModuleBodies(modKey string, f *ast.File) {
	c.curMod = modKey
	for _, it := range f.Items {
		switch d := it.(type) {
		case *ast.ConstDecl:
			c.pushScope()
			c.inPure = true
			vt := c.checkExpr(d.Value, c.res.Symbols[modKey][d.Name].Type)
			c.inPure = false
			if d.Type != nil {
				c.unifyCheck(vt, c.res.Symbols[modKey][d.Name].Type, d.Value.GetSpan())
			} else {
				c.res.Symbols[modKey][d.Name].Type = vt
			}
			c.popScope()
		case *ast.StaticDecl:
			c.pushScope()
			vt := c.checkExpr(d.Value, c.res.Symbols[modKey][d.Name].Type)
			if d.Type != nil {
				// Allow `= 0` as static BSS zero-initializer for opaque container handles.
				if il, ok := d.Value.(*ast.IntLitExpr); !(ok && il.Value == 0) {
					c.unifyCheck(vt, c.res.Symbols[modKey][d.Name].Type, d.Value.GetSpan())
				}
			} else {
				c.res.Symbols[modKey][d.Name].Type = vt
			}
			c.popScope()
		case *ast.FnDecl:
			if d.Body != nil || d.ExprBody != nil {
				sig := c.res.Symbols[modKey][d.Name].Type.(*types.FnType)
				c.checkFnBody(d, sig, nil, modKey+"."+d.Name)
			}
		case *ast.ImplDecl:
			c.pushGenerics(d.Generics)
			targetTy := c.resolveTypeExpr(d.Target)
			c.selfType = targetTy
			tname := typeHeadName(targetTy)
			for _, m := range d.Methods {
				if m.Body != nil || m.ExprBody != nil {
					msig := c.resolveFnSig(m, targetTy)
					c.checkFnBody(m, msig, targetTy, tname+"."+m.Name)
				}
			}
			c.selfType = nil
			c.popGenerics()
		case *ast.TestDecl:
			c.curFn = nil
			c.curFnKey = "test:" + d.Name
			c.curRet = types.Unit
			c.curEffs = types.NewEffectRow("IO")
			c.inMain = true
			c.pushScope()
			c.checkBlock(d.Body, nil)
			c.popScope()
			c.inMain = false
		case *ast.PropertyDecl:
			c.curFn = nil
			c.curFnKey = "property:" + d.Name
			c.curRet = types.Unit
			c.curEffs = types.NewEffectRow("IO")
			c.inMain = true
			c.pushScope()
			for _, pr := range d.Params {
				pt := c.resolveTypeExpr(pr.Type)
				c.declareLocal(&Symbol{Name: pr.Name, Kind: SymParam, Type: pt, DefSpan: pr.Span})
			}
			c.checkBlock(d.Body, nil)
			c.popScope()
			c.inMain = false
		}
	}
}

func (c *Checker) checkFnBody(d *ast.FnDecl, sig *types.FnType, selfTy types.Type, fnKey string) {
	prevTP := c.typeParams
	prevEP := c.effectParams
	mergedTP := map[string]*types.TypeParam{}
	for k, v := range prevTP {
		mergedTP[k] = v
	}
	mergedEP := map[string]bool{}
	for k, v := range prevEP {
		mergedEP[k] = v
	}
	for _, g := range d.Generics {
		if g.IsEffect {
			mergedEP[g.Name] = true
		} else if !g.IsOrigin {
			mergedTP[g.Name] = &types.TypeParam{Name: g.Name}
		}
	}
	c.typeParams = mergedTP
	c.effectParams = mergedEP
	defer func() {
		c.typeParams = prevTP
		c.effectParams = prevEP
	}()

	c.curFn = d
	c.curFnKey = fnKey
	c.curRet = sig.Ret
	c.curEffs = sig.Effects.Clone()
	c.curThrow = sig.Throws
	c.inPure = d.IsComptime
	c.inMain = (c.curMod == "main" && d.Name == "main")
	c.pushScope()
	defer func() {
		c.popScope()
		c.curFn = nil
		c.inMain = false
		c.inPure = false
	}()

	for i, pr := range d.Params {
		pt := sig.Params[i]
		isMut := pr.Mode == ast.ModeMut || pr.Mode == ast.ModeTake
		for _, pj := range pr.Projections {
			if pj.Mut {
				isMut = true
			}
		}
		c.declareLocal(&Symbol{
			Name:    pr.Name,
			Kind:    SymParam,
			Type:    pt,
			IsMut:   isMut,
			IsMust:  types.IsMust(pt),
			DefSpan: pr.Span,
			Projs:   pr.Projections,
		})
	}

	// Check contracts `requires` / `ensures` are well-typed booleans
	for _, ct := range d.Contracts {
		c.pushScope()
		if ct.IsEnsures && ct.RetBinder != "" {
			c.declareLocal(&Symbol{Name: ct.RetBinder, Kind: SymVar, Type: sig.Ret, DefSpan: ct.Span})
		}
		bt := c.checkExpr(ct.Cond, types.Bool)
		c.unifyCheck(bt, types.Bool, ct.Cond.GetSpan())
		c.popScope()
	}

	if d.ExprBody != nil {
		bt := c.checkExpr(d.ExprBody, sig.Ret)
		if sig.Ret != types.Unit {
			c.unifyCheck(bt, sig.Ret, d.ExprBody.GetSpan())
		}
	} else if d.Body != nil {
		bt := c.checkBlock(d.Body, sig.Ret)
		if sig.Ret != types.Unit && d.Body.Tail != nil {
			c.unifyCheck(bt, sig.Ret, d.Body.Tail.GetSpan())
		}
	}
}

func (c *Checker) recordCall(callee string) {
	if c.curFnKey == "" || callee == "" {
		return
	}
	if _, ok := c.res.CallGraph[c.curFnKey]; !ok {
		c.res.CallGraph[c.curFnKey] = map[string]bool{}
	}
	c.res.CallGraph[c.curFnKey][callee] = true
}

func (c *Checker) requireEffect(eff string, who string, sp diag.Span) {
	if eff == "" {
		return
	}
	if c.inPure {
		c.bag.Error("effect_in_comptime", sp,
			fmt.Sprintf("cannot perform effect `%s` (via `%s`) inside pure `comptime` code", eff, who))
		return
	}
	if c.inMain {
		// Check manifest capabilities if present (zero ambient authority!)
		if c.prog.Manifest != nil && len(c.prog.Manifest.Caps) > 0 {
			allowed := false
			for _, capName := range c.prog.Manifest.Caps {
				if capName == eff || capName == "All" || capName == "IO" || strings.HasPrefix(eff, capName+".") {
					allowed = true
					break
				}
			}
			if !allowed && !c.isHandled(eff) {
				c.bag.Error("capability_denied", sp,
					fmt.Sprintf("package manifest `ichor.toml` does not grant capability `%s` required by `%s`", eff, who),
					fmt.Sprintf("add %q to `caps` in `ichor.toml` or install a local handler with `with ...`", eff))
			}
		}
		return
	}
	if c.isHandled(eff) || c.curEffs.Has(eff) {
		return
	}
	// Check polymorphic row var? Concrete effect still must be declared or handled
	c.bag.Error("unhandled_effect", sp,
		fmt.Sprintf("calling `%s` requires effect `%s`, which is not in scope", who, eff),
		fmt.Sprintf("add `with %s` to this function signature or handle it with `with`/`handle`", eff))
}

func (c *Checker) isHandled(eff string) bool {
	for i := len(c.activeHandled) - 1; i >= 0; i-- {
		if c.activeHandled[i][eff] || c.activeHandled[i]["*"] {
			return true
		}
	}
	return false
}

func (c *Checker) unifyCheck(actual, expected types.Type, sp diag.Span) {
	if expected == nil || actual == nil {
		return
	}
	actual = types.Resolve(actual)
	expected = types.Resolve(expected)
	if actual == types.ErrType || expected == types.ErrType || actual == types.Never || expected == types.Never {
		return
	}
	// Allow trait object coercion `Concrete -> dyn Trait` when `Concrete` implements `Trait`!
	if dt, ok := expected.(*types.DynTraitType); ok {
		if c.Implements(actual, dt.TraitName) {
			return
		}
		c.bag.Error("trait_not_implemented", sp,
			fmt.Sprintf("type `%s` does not implement trait `%s` required for `dyn %s`", actual.String(), dt.TraitName, dt.TraitName))
		return
	}
	// Allow integer literal flexibility (default i64 -> u8/i32/usize/etc. when literal checked)
	if err := types.Unify(actual, expected); err != nil {
		c.bag.Error("type_mismatch", sp, err.Error())
	}
}

// ---------------------------------------------------------------------------
// Statement & Expression Typechecking
// ---------------------------------------------------------------------------

func (c *Checker) checkBlock(blk *ast.BlockExpr, expected types.Type) types.Type {
	c.pushScope()
	defer c.popScope()
	for _, st := range blk.Stmts {
		c.checkStmt(st)
	}
	if blk.Tail != nil {
		t := c.checkExpr(blk.Tail, expected)
		c.res.ExprTypes[blk] = t
		return t
	}
	c.res.ExprTypes[blk] = types.Unit
	return types.Unit
}

func (c *Checker) checkStmt(st ast.Stmt) {
	switch s := st.(type) {
	case *ast.LetStmt:
		var declTy types.Type
		if s.Type != nil {
			declTy = c.resolveTypeExpr(s.Type)
		}
		var valTy types.Type = types.Unit
		if s.Value != nil {
			valTy = c.checkExpr(s.Value, declTy)
		}
		finalTy := valTy
		if declTy != nil {
			// Integer literals coerce smoothly to annotated integer type (e.g. `let p: u8 = 42`)
			if s.Value != nil && isIntLiteralExpr(s.Value) && types.IsInt(declTy) {
				finalTy = declTy
				c.res.ExprTypes[s.Value] = declTy
			} else if s.Value != nil {
				c.unifyCheck(valTy, declTy, s.Value.GetSpan())
				finalTy = declTy
			} else {
				finalTy = declTy
			}
		}
		if s.IsRef {
			finalTy = &types.RefType{Mut: s.IsVar, Inner: types.UnwrapRef(finalTy)}
		}
		c.bindPattern(s.Pat, finalTy, s.IsVar, s.IsRef)
	case *ast.ExprStmt:
		c.checkExpr(s.Expr, nil)
		// Warn/error if discarding a `must` return value!
		if et, ok := c.res.ExprTypes[s.Expr]; ok && types.IsMust(et) {
			c.bag.Error("unused_must", s.Span,
				fmt.Sprintf("unused `must` obligation of type `%s` cannot be silently discarded", et.String()),
				"bind it to a variable or consume it explicitly")
		} else if call, ok := s.Expr.(*ast.CallExpr); ok {
			if id, ok2 := call.Callee.(*ast.IdentExpr); ok2 {
				if sym := c.lookupValue(id.Name); sym != nil && sym.IsMust {
					c.bag.Error("unused_must", s.Span,
						fmt.Sprintf("unused `must` return value from `%s`", id.Name),
						"bind, return, or handle the returned value")
				}
			}
		}
	case *ast.DeferStmt:
		c.checkExpr(s.Expr, nil)
	case *ast.CheckStmt:
		ct := c.checkExpr(s.Cond, types.Bool)
		c.unifyCheck(ct, types.Bool, s.Cond.GetSpan())
		c.checkExpr(s.Else, nil)
	case *ast.AssertStmt:
		ct := c.checkExpr(s.Cond, types.Bool)
		c.unifyCheck(ct, types.Bool, s.Cond.GetSpan())
		if s.Msg != nil {
			c.checkExpr(s.Msg, types.Str)
		}
	}
}

func isIntLiteralExpr(e ast.Expr) bool {
	if _, ok := e.(*ast.IntLitExpr); ok {
		return true
	}
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == lexer.Minus {
		_, isI := u.Expr.(*ast.IntLitExpr)
		return isI
	}
	return false
}

func (c *Checker) bindPattern(p ast.Pattern, ty types.Type, isMut, isRef bool) {
	ty = types.Resolve(ty)
	switch x := p.(type) {
	case *ast.WildcardPat:
		return
	case *ast.IdentPat:
		m := isMut || x.Mut
		c.declareLocal(&Symbol{
			Name: x.Name, Kind: SymVar, Type: ty, IsMut: m, IsRef: isRef,
			IsMust: types.IsMust(ty), DefSpan: x.Span,
		})
	case *ast.TuplePat:
		if tt, ok := ty.(*types.TupleType); ok && len(tt.Elems) == len(x.Elems) {
			for i, ep := range x.Elems {
				c.bindPattern(ep, tt.Elems[i], isMut, isRef)
			}
			return
		}
		for _, ep := range x.Elems {
			c.bindPattern(ep, c.freshTVar(), isMut, isRef)
		}
	case *ast.VariantPat:
		var et *types.EnumType
		if e, ok := types.UnwrapRef(ty).(*types.EnumType); ok {
			et = e
		} else if x.EnumName != "" {
			if e, ok := c.res.Enums[x.EnumName]; ok {
				et = e
			}
		} else if ut, ok := ty.(*types.UnionType); ok {
			// Match struct or enum member in structural error union!
			for _, m := range ut.Members {
				if st, ok2 := m.(*types.StructType); ok2 && st.Name == x.Variant {
					for fn, fp := range x.Named {
						if fi, idx := st.FieldByName(fn); idx >= 0 {
							c.bindPattern(fp, fi.Type, isMut, isRef)
						}
					}
					return
				}
				if e2, ok2 := m.(*types.EnumType); ok2 {
					if _, idx := e2.VariantByName(x.Variant); idx >= 0 {
						et = e2
						break
					}
				}
			}
		}
		if et != nil {
			if vi, idx := et.VariantByName(x.Variant); idx >= 0 {
				for i, fp := range x.Fields {
					var ft types.Type = c.freshTVar()
					if i < len(vi.Fields) {
						ft = vi.Fields[i].Type
					}
					c.bindPattern(fp, ft, isMut, isRef)
				}
				for fn, fp := range x.Named {
					var ft types.Type = c.freshTVar()
					for _, vf := range vi.Fields {
						if vf.Name == fn {
							ft = vf.Type
							break
						}
					}
					c.bindPattern(fp, ft, isMut, isRef)
				}
				return
			}
		}
		for _, fp := range x.Fields {
			c.bindPattern(fp, c.freshTVar(), isMut, isRef)
		}
		for _, fp := range x.Named {
			c.bindPattern(fp, c.freshTVar(), isMut, isRef)
		}
	case *ast.OrPat:
		for _, a := range x.Alts {
			c.bindPattern(a, ty, isMut, isRef)
		}
	}
}

func (c *Checker) lookupValue(name string) *Symbol {
	if s := c.lookupLocal(name); s != nil {
		return s
	}
	if s, ok := c.res.Symbols[c.curMod][name]; ok {
		return s
	}
	if s, ok := c.modImports[c.curMod][name]; ok {
		return s
	}
	if s, ok := c.res.Symbols["<builtin>"][name]; ok {
		return s
	}
	return nil
}

func (c *Checker) checkExpr(e ast.Expr, expected types.Type) types.Type {
	if e == nil {
		return types.Unit
	}
	t := c.checkExprInner(e, expected)
	c.res.ExprTypes[e] = t
	return t
}

func (c *Checker) checkExprInner(e ast.Expr, expected types.Type) types.Type {
	switch x := e.(type) {
	case *ast.IntLitExpr:
		if expected != nil && types.IsInt(expected) {
			return types.UnwrapRefined(types.Resolve(expected))
		}
		return types.I64
	case *ast.FloatLitExpr:
		if expected != nil && types.IsFloat(expected) {
			return types.UnwrapRefined(types.Resolve(expected))
		}
		return types.F64
	case *ast.DurationLitExpr:
		return types.Duration
	case *ast.BoolLitExpr:
		return types.Bool
	case *ast.CharLitExpr:
		if x.IsByte {
			return types.U8
		}
		return types.Char
	case *ast.ByteStrLitExpr:
		return &types.SliceType{Elem: types.U8}
	case *ast.StrLitExpr:
		return types.Str
	case *ast.InterpStrExpr:
		for _, part := range x.Parts {
			if part.Expr != nil {
				c.checkExpr(part.Expr, nil)
			}
		}
		return types.Str
	case *ast.TagStrExpr:
		for _, part := range x.Parts {
			if part.Expr != nil {
				c.checkExpr(part.Expr, nil)
			}
		}
		switch x.Tag {
		case "re":
			ValidateRegexLiteral(x.Value, x.Span, c.bag)
		case "sql":
			ValidateSQLLiteral(x.Value, x.HasInterp, x.Span, c.bag)
		case "json":
			ValidateJSONLiteral(x.Value, x.Span, c.bag)
		case "route":
			ValidateRouteLiteral(x.Value, x.Span, c.bag)
		}
		return types.Str
	case *ast.IdentExpr:
		if x.Name == "_" {
			return c.freshTVar()
		}
		if sym := c.lookupValue(x.Name); sym != nil {
			c.res.IdentSyms[x] = sym
			if sym.Type != nil {
				return sym.Type
			}
			return c.freshTVar()
		}
		// Module alias?
		if _, ok := c.modAliases[c.curMod][x.Name]; ok {
			return types.Unit
		}
		// Known builtin namespaces (`task`, `sim`, `wasm`, `dom`, `canvas`, `fs`, `Clock`)
		if isBuiltinNamespace(x.Name) {
			return types.Unit
		}
		// Known effect name?
		if _, ok := c.res.Effects[x.Name]; ok {
			return types.Unit
		}
		c.bag.Error("undefined_name", x.Span, fmt.Sprintf("undefined identifier `%s`", x.Name),
			"declare it locally or import it with `use`")
		return types.ErrType

	case *ast.LeadingDotExpr:
		// Infer enum type from `expected`!
		et := findEnumForVariant(expected, x.Name, c.res.Enums)
		if et == nil {
			c.bag.Error("ambiguous_variant", x.Span,
				fmt.Sprintf("cannot infer enum type for leading-dot variant `.%s`", x.Name),
				"provide a type annotation or qualify with `EnumName."+x.Name+"`")
			return types.ErrType
		}
		vi, idx := et.VariantByName(x.Name)
		if idx < 0 {
			c.bag.Error("unknown_variant", x.Span, fmt.Sprintf("enum `%s` has no variant `.%s`", et.Name, x.Name))
			return types.ErrType
		}
		inst := c.instantiateEnum(et, expected)
		vi, _ = inst.VariantByName(x.Name)
		if len(x.Args) != len(vi.Fields) {
			c.bag.Error("arity_mismatch", x.Span,
				fmt.Sprintf("variant `%s.%s` expects %d field(s), got %d", inst.Name, x.Name, len(vi.Fields), len(x.Args)))
		}
		for i, a := range x.Args {
			var ft types.Type
			if i < len(vi.Fields) {
				ft = vi.Fields[i].Type
			}
			at := c.checkExpr(a.Val, ft)
			if ft != nil {
				c.unifyCheck(at, ft, a.Span)
			}
		}
		return inst

	case *ast.UnaryExpr:
		switch x.Op {
		case lexer.Bang:
			it := c.checkExpr(x.Expr, types.Bool)
			c.unifyCheck(it, types.Bool, x.Span)
			return types.Bool
		case lexer.Minus:
			it := c.checkExpr(x.Expr, expected)
			if !types.IsNumeric(it) && types.Resolve(it) != types.ErrType {
				c.bag.Error("type_mismatch", x.Span, fmt.Sprintf("cannot negate value of type `%s`", it.String()))
			}
			return it
		case lexer.Tilde:
			it := c.checkExpr(x.Expr, expected)
			if !types.IsInt(it) && types.Resolve(it) != types.ErrType {
				c.bag.Error("type_mismatch", x.Span, fmt.Sprintf("cannot apply bitwise `~` to `%s`", it.String()))
			}
			return it
		case lexer.KwMut, lexer.KwTake, lexer.Amp:
			it := c.checkExpr(x.Expr, expected)
			if x.Op == lexer.Amp {
				return &types.RefType{Inner: it}
			}
			return it
		}
		return c.checkExpr(x.Expr, expected)

	case *ast.BinaryExpr:
		lt := c.checkExpr(x.Left, nil)
		// Propagate left type as hint to right literal (e.g. `u8_val + 1`)
		var rHint types.Type
		if types.IsInt(lt) || types.IsFloat(lt) {
			rHint = lt
		}
		rt := c.checkExpr(x.Right, rHint)
		switch x.Op {
		case lexer.AmpAmp, lexer.PipePipe:
			c.unifyCheck(lt, types.Bool, x.Left.GetSpan())
			c.unifyCheck(rt, types.Bool, x.Right.GetSpan())
			return types.Bool
		case lexer.EqEq, lexer.BangEq, lexer.Lt, lexer.LtEq, lexer.Gt, lexer.GtEq:
			if !isIntLiteralExpr(x.Right) && !isIntLiteralExpr(x.Left) {
				c.unifyCheck(rt, lt, x.Span)
			}
			return types.Bool
		case lexer.Coalesce:
			// Option[T] ?? T -> T
			if et, ok := types.Resolve(lt).(*types.EnumType); ok && et.Name == "Option" && len(et.TypeArgs) == 1 {
				c.unifyCheck(rt, et.TypeArgs[0], x.Right.GetSpan())
				return et.TypeArgs[0]
			}
			return lt
		case lexer.DotDot, lexer.DotDotEq:
			return &types.StructType{Name: "Range", TypeArgs: []types.Type{lt}, Builtin: true}
		case lexer.Plus:
			if types.Resolve(lt) == types.Str && types.Resolve(rt) == types.Str {
				return types.Str
			}
			if !types.IsNumeric(lt) && !c.Implements(lt, "Add") && types.Resolve(lt) != types.ErrType {
				if _, isTV := types.Resolve(lt).(*types.TypeVar); !isTV {
					c.bag.Error("type_mismatch", x.Span,
						fmt.Sprintf("cannot apply `+` to `%s` and `%s`", lt.String(), rt.String()))
					return types.ErrType
				}
			}
			if !isIntLiteralExpr(x.Right) {
				c.unifyCheck(rt, lt, x.Span)
			}
			return lt
		case lexer.Minus, lexer.Star, lexer.Slash, lexer.Percent:
			if !types.IsNumeric(lt) && types.Resolve(lt) != types.ErrType {
				if _, isTV := types.Resolve(lt).(*types.TypeVar); !isTV {
					c.bag.Error("type_mismatch", x.Span,
						fmt.Sprintf("arithmetic operator requires numeric operands, found `%s` and `%s`", lt.String(), rt.String()))
					return types.ErrType
				}
			}
			if !isIntLiteralExpr(x.Right) {
				c.unifyCheck(rt, lt, x.Span)
			}
			return lt
		case lexer.Amp, lexer.Pipe, lexer.Caret, lexer.Shl, lexer.Shr:
			return lt
		}
		return lt

	case *ast.AssignExpr:
		tt := c.checkExpr(x.Target, nil)
		vt := c.checkExpr(x.Value, tt)
		if !isIntLiteralExpr(x.Value) || !types.IsInt(tt) {
			c.unifyCheck(vt, tt, x.Span)
		}
		// Enforce immutability of target binding/ref
		c.checkTargetMutable(x.Target, x.Span)
		return types.Unit

	case *ast.CallExpr:
		return c.checkCallExpr(x, expected)

	case *ast.MethodCallExpr:
		return c.checkMethodCallExpr(x, expected)

	case *ast.FieldAccessExpr:
		return c.checkFieldAccess(x)

	case *ast.IndexExpr:
		objTy := types.UnwrapRef(types.UnwrapRefined(types.Resolve(c.checkExpr(x.Object, nil))))
		idxTy := c.checkExpr(x.Index, nil)
		// Slicing `a[lo..hi]` returns borrowed slice `[T]` or `ref str` (Zero-Silent-Clone Law!)
		if st, ok := types.Resolve(idxTy).(*types.StructType); ok && st.Name == "Range" {
			if objTy == types.Str {
				return &types.RefType{Inner: types.Str}
			}
			if vec, ok2 := objTy.(*types.StructType); ok2 && vec.Name == "Vec" && len(vec.TypeArgs) == 1 {
				return &types.SliceType{Elem: vec.TypeArgs[0]}
			}
			if sl, ok2 := objTy.(*types.SliceType); ok2 {
				return sl
			}
			if ar, ok2 := objTy.(*types.ArrayType); ok2 {
				return &types.SliceType{Elem: ar.Elem}
			}
		}
		switch o := objTy.(type) {
		case *types.SliceType:
			return o.Elem
		case *types.ArrayType:
			return o.Elem
		case *types.StructType:
			if o.Name == "Vec" && len(o.TypeArgs) == 1 {
				return o.TypeArgs[0]
			}
			if o.Name == "Bytes" {
				return types.U8
			}
			if o.Name == "Map" && len(o.TypeArgs) == 2 {
				return o.TypeArgs[1]
			}
		case *types.PrimType:
			if o.Kind == types.PrimStr {
				return types.U8
			}
		}
		return c.freshTVar()

	case *ast.StructLitExpr:
		return c.checkStructLit(x, expected)

	case *ast.ArrayLitExpr:
		var elemHint types.Type
		if ar, ok := types.Resolve(expected).(*types.ArrayType); ok {
			elemHint = ar.Elem
		} else if sl, ok := types.Resolve(expected).(*types.SliceType); ok {
			elemHint = sl.Elem
		}
		var elemTy types.Type
		if len(x.Elems) > 0 {
			elemTy = c.checkExpr(x.Elems[0], elemHint)
			for _, el := range x.Elems[1:] {
				et := c.checkExpr(el, elemTy)
				c.unifyCheck(et, elemTy, el.GetSpan())
			}
		} else if elemHint != nil {
			elemTy = elemHint
		} else {
			elemTy = c.freshTVar()
		}
		n := int64(len(x.Elems))
		if x.Repeat != nil {
			c.checkExpr(x.Repeat, types.I64)
			if il, ok := x.Repeat.(*ast.IntLitExpr); ok {
				n = il.Value
			}
		}
		return &types.ArrayType{Elem: elemTy, Len: n}

	case *ast.TupleLitExpr:
		if len(x.Elems) == 0 {
			return types.Unit
		}
		elems := make([]types.Type, len(x.Elems))
		for i, el := range x.Elems {
			elems[i] = c.checkExpr(el, nil)
		}
		return &types.TupleType{Elems: elems}

	case *ast.MapLitExpr:
		var kt, vt types.Type
		for i, ent := range x.Entries {
			k := c.checkExpr(ent.Key, kt)
			v := c.checkExpr(ent.Val, vt)
			if i == 0 {
				kt, vt = k, v
			} else {
				c.unifyCheck(k, kt, ent.Key.GetSpan())
				c.unifyCheck(v, vt, ent.Val.GetSpan())
			}
		}
		if kt == nil {
			kt = c.freshTVar()
			vt = c.freshTVar()
		}
		return &types.StructType{Name: "Map", TypeArgs: []types.Type{kt, vt}, Builtin: true}

	case *ast.BlockExpr:
		return c.checkBlock(x, expected)

	case *ast.IfExpr:
		c.pushScope()
		ct := c.checkExpr(x.Cond, types.Bool)
		c.unifyCheck(ct, types.Bool, x.Cond.GetSpan())
		// Bind pattern vars if `if expr is .Some(v)`
		if isE, ok := x.Cond.(*ast.IsExpr); ok {
			if st, ok2 := c.res.ExprTypes[isE.Expr]; ok2 {
				c.bindPattern(isE.Pat, st, false, false)
			}
		}
		tt := c.checkBlock(x.Then, expected)
		c.popScope()
		if x.Else != nil {
			et := c.checkExpr(x.Else, tt)
			if tt != types.Unit && et != types.Unit && tt != types.Never && et != types.Never {
				c.unifyCheck(et, tt, x.Else.GetSpan())
			}
			if tt == types.Never {
				return et
			}
			return tt
		}
		return types.Unit

	case *ast.WhileExpr:
		ct := c.checkExpr(x.Cond, types.Bool)
		c.unifyCheck(ct, types.Bool, x.Cond.GetSpan())
		c.checkBlock(x.Body, nil)
		return types.Unit

	case *ast.LoopExpr:
		c.checkBlock(x.Body, nil)
		return types.Unit

	case *ast.ForExpr:
		iterTy := types.UnwrapRef(types.Resolve(c.checkExpr(x.Iter, nil)))
		var elemTy types.Type = types.I64
		switch it := iterTy.(type) {
		case *types.StructType:
			if (it.Name == "Range" || it.Name == "Vec" || it.Name == "Iter" || it.Name == "Set" || it.Name == "Deque") && len(it.TypeArgs) >= 1 {
				elemTy = it.TypeArgs[0]
			} else if it.Name == "Map" && len(it.TypeArgs) == 2 {
				elemTy = &types.TupleType{Elems: []types.Type{it.TypeArgs[0], it.TypeArgs[1]}}
			} else if it.Name == "Bytes" {
				elemTy = types.U8
			}
		case *types.SliceType:
			elemTy = it.Elem
		case *types.ArrayType:
			elemTy = it.Elem
		case *types.PrimType:
			if it.Kind == types.PrimStr {
				elemTy = types.Char
			}
		}
		if x.IsComptime {
			elemTy = c.res.Structs["FieldMeta"]
		}
		c.pushScope()
		if x.IndexVar != "" {
			c.declareLocal(&Symbol{Name: x.IndexVar, Kind: SymVar, Type: types.I64, DefSpan: x.Span})
		}
		c.declareLocal(&Symbol{
			Name: x.Var, Kind: SymVar, Type: elemTy,
			IsMut: x.Mode == ast.ModeMut || x.Mode == ast.ModeTake, DefSpan: x.Span,
		})
		c.checkBlock(x.Body, nil)
		c.popScope()
		return types.Unit

	case *ast.MatchExpr:
		st := c.checkExpr(x.Scrutinee, nil)
		CheckMatchExhaustiveness(st, x.Arms, x.Span, c.bag)
		var resTy types.Type
		for _, arm := range x.Arms {
			c.pushScope()
			c.bindPattern(arm.Pat, st, false, false)
			if arm.Guard != nil {
				gt := c.checkExpr(arm.Guard, types.Bool)
				c.unifyCheck(gt, types.Bool, arm.Guard.GetSpan())
			}
			bt := c.checkExpr(arm.Body, expected)
			c.popScope()
			if resTy == nil || resTy == types.Never {
				resTy = bt
			} else if bt != types.Never {
				c.unifyCheck(bt, resTy, arm.Body.GetSpan())
			}
		}
		if resTy == nil {
			return types.Unit
		}
		return resTy

	case *ast.ReturnExpr:
		if x.Value != nil {
			rt := c.checkExpr(x.Value, c.curRet)
			if c.curRet != nil && c.curRet != types.Unit {
				if isIntLiteralExpr(x.Value) && types.IsInt(c.curRet) {
					c.res.ExprTypes[x.Value] = c.curRet
				} else {
					c.unifyCheck(rt, c.curRet, x.Span)
				}
			}
		}
		return types.Never

	case *ast.BreakExpr:
		if x.Value != nil {
			c.checkExpr(x.Value, nil)
		}
		return types.Never

	case *ast.ContinueExpr:
		return types.Never

	case *ast.BecomeExpr:
		ct := c.checkExpr(x.Call, c.curRet)
		if c.curRet != nil && c.curRet != types.Unit {
			c.unifyCheck(ct, c.curRet, x.Span)
		}
		return types.Never

	case *ast.ThrowExpr:
		var hint types.Type
		if len(c.curThrow) == 1 {
			hint = c.curThrow[0]
		} else if len(c.curThrow) > 1 {
			hint = types.MakeUnion(c.curThrow...)
		}
		et := c.checkExpr(x.Value, hint)
		if len(c.curThrow) == 0 && !c.inMain {
			c.bag.Error("unhandled_throw", x.Span,
				fmt.Sprintf("cannot `throw` error of type `%s` in a function without a `throws` clause", et.String()),
				fmt.Sprintf("add `throws %s` to this function signature", et.String()))
		}
		return types.Never

	case *ast.TryExpr:
		if x.Question {
			// `expr?`: works on throws, Result[T, E], and Option[T]!
			it := types.Resolve(c.checkExpr(x.Expr, nil))
			if et, ok := it.(*types.EnumType); ok {
				if et.Name == "Result" && len(et.TypeArgs) == 2 {
					return et.TypeArgs[0]
				}
				if et.Name == "Option" && len(et.TypeArgs) == 1 {
					return et.TypeArgs[0]
				}
			}
			return it
		}
		// `try expr` reifies thrown errors into Result[T, E1 | E2]!
		prevThrow := c.curThrow
		c.curThrow = append(c.curThrow, types.ErrType)
		valTy := c.checkExpr(x.Expr, nil)
		c.curThrow = prevThrow
		return valTy

	case *ast.CatchExpr:
		prevThrow := c.curThrow
		c.curThrow = append(c.curThrow, types.ErrType)
		valTy := c.checkExpr(x.Expr, expected)
		c.curThrow = prevThrow
		if x.Body != nil {
			c.pushScope()
			if x.Binder != "" {
				c.declareLocal(&Symbol{Name: x.Binder, Kind: SymVar, Type: c.freshTVar(), DefSpan: x.Span})
			}
			bt := c.checkExpr(x.Body, valTy)
			c.popScope()
			if valTy == types.Never {
				return bt
			}
			return valTy
		}
		for _, arm := range x.Arms {
			c.pushScope()
			c.bindPattern(arm.Pat, c.freshTVar(), false, false)
			c.checkExpr(arm.Body, valTy)
			c.popScope()
		}
		return valTy

	case *ast.WithExpr:
		handled := map[string]bool{}
		for _, h := range x.Handlers {
			c.checkExpr(h, nil)
			for _, eff := range extractHandledEffects(h, c.res.Handlers) {
				handled[eff] = true
			}
		}
		c.activeHandled = append(c.activeHandled, handled)
		bt := c.checkBlock(x.Body, expected)
		c.activeHandled = c.activeHandled[:len(c.activeHandled)-1]
		return bt

	case *ast.HandleExpr:
		handled := map[string]bool{}
		for _, arm := range x.Arms {
			if arm.EffectName != "" {
				handled[arm.EffectName] = true
			}
		}
		c.activeHandled = append(c.activeHandled, handled)
		bodyTy := c.checkExpr(x.Body, expected)
		c.activeHandled = c.activeHandled[:len(c.activeHandled)-1]

		prevHandle := c.inHandle
		c.inHandle = true
		for _, arm := range x.Arms {
			c.pushScope()
			var opDecl *ast.EffectOp
			if ed, ok := c.res.Effects[arm.EffectName]; ok {
				for i := range ed.Ops {
					if ed.Ops[i].Name == arm.OpName {
						opDecl = &ed.Ops[i]
						break
					}
				}
			}
			for i, pname := range arm.Params {
				var pt types.Type = c.freshTVar()
				if opDecl != nil && i < len(opDecl.Params) {
					pt = c.resolveTypeExpr(opDecl.Params[i].Type)
				}
				c.declareLocal(&Symbol{Name: pname, Kind: SymParam, Type: pt, DefSpan: arm.Span})
			}
			c.checkExpr(arm.Body, bodyTy)
			c.popScope()
		}
		c.inHandle = prevHandle
		if x.ReturnFn != nil {
			c.pushScope()
			for _, pname := range x.ReturnFn.Params {
				c.declareLocal(&Symbol{Name: pname, Kind: SymParam, Type: bodyTy, DefSpan: x.ReturnFn.Span})
			}
			rt := c.checkExpr(x.ReturnFn.Body, expected)
			c.popScope()
			return rt
		}
		return bodyTy

	case *ast.ResumeExpr:
		if !c.inHandle {
			c.bag.Error("resume_outside_handler", x.Span, "`resume` can only be used inside an algebraic effect `handle` arm")
		}
		if x.Value != nil {
			c.checkExpr(x.Value, nil)
		}
		return c.freshTVar()

	case *ast.ClosureExpr:
		c.pushScope()
		ft := &types.FnType{
			IsOwn:   x.IsOwn,
			IsOnce:  x.IsOnce,
			Effects: types.PureRow(),
		}
		var expFn *types.FnType
		if ef, ok := types.Resolve(expected).(*types.FnType); ok {
			expFn = ef
		}
		for i, pr := range x.Params {
			var pt types.Type
			if pr.Type != nil {
				pt = c.resolveTypeExpr(pr.Type)
			} else if expFn != nil && i < len(expFn.Params) {
				pt = expFn.Params[i]
			} else {
				pt = c.freshTVar()
			}
			ft.Params = append(ft.Params, pt)
			ft.ParamModes = append(ft.ParamModes, pr.Mode)
			c.declareLocal(&Symbol{
				Name: pr.Name, Kind: SymParam, Type: pt,
				IsMut: pr.Mode == ast.ModeMut, DefSpan: pr.Span,
			})
		}
		var retHint types.Type
		if x.Ret != nil {
			retHint = c.resolveTypeExpr(x.Ret)
		} else if expFn != nil {
			retHint = expFn.Ret
		}
		ft.Ret = c.checkExpr(x.Body, retHint)
		c.popScope()
		return ft

	case *ast.CastExpr:
		c.checkExpr(x.Expr, nil)
		return c.resolveTypeExpr(x.Type)

	case *ast.IsExpr:
		c.checkExpr(x.Expr, nil)
		return types.Bool

	case *ast.ComptimeExpr:
		prevPure := c.inPure
		c.inPure = true
		t := c.checkExpr(x.Expr, expected)
		c.inPure = prevPure
		return t

	case *ast.ViewExpr:
		for _, ch := range x.Children {
			c.checkViewNode(ch, !x.IsUI)
		}
		if x.IsUI {
			return c.res.Structs["UiNode"]
		}
		return types.Str
	}
	return types.Unit
}

var voidHTMLTags = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true,
	"hr": true, "img": true, "input": true, "link": true, "meta": true,
	"param": true, "source": true, "track": true, "wbr": true,
}

func (c *Checker) checkViewNode(vn ast.ViewNode, isHTML bool) {
	switch vn.Kind {
	case ast.ViewElem:
		if isHTML && voidHTMLTags[vn.Tag] && len(vn.Children) > 0 {
			c.bag.Error("void_html_children", vn.Span,
				fmt.Sprintf("HTML void element `<%s>` cannot have child nodes", vn.Tag),
				"remove the `{ ... }` body on void elements")
		}
		for _, a := range vn.Attrs {
			if a.Value != nil {
				c.checkExpr(a.Value, nil)
			}
		}
		for _, ch := range vn.Children {
			c.checkViewNode(ch, isHTML)
		}
	case ast.ViewText, ast.ViewExprNode:
		c.checkExpr(vn.Expr, nil)
	case ast.ViewIf:
		ct := c.checkExpr(vn.Expr, types.Bool)
		c.unifyCheck(ct, types.Bool, vn.Expr.GetSpan())
		for _, ch := range vn.Children {
			c.checkViewNode(ch, isHTML)
		}
		for _, ch := range vn.ElseBody {
			c.checkViewNode(ch, isHTML)
		}
	case ast.ViewFor:
		c.checkExpr(vn.Expr, nil)
		c.pushScope()
		c.declareLocal(&Symbol{Name: vn.LoopVar, Kind: SymVar, Type: c.freshTVar(), DefSpan: vn.Span})
		for _, ch := range vn.Children {
			c.checkViewNode(ch, isHTML)
		}
		c.popScope()
	}
}

func (c *Checker) checkCallExpr(x *ast.CallExpr, expected types.Type) types.Type {
	// Refined type constructor call: e.g. `Percent(42)`!
	if id, ok := x.Callee.(*ast.IdentExpr); ok {
		if rt, ok2 := c.res.Refined[id.Name]; ok2 {
			if len(x.Args) != 1 {
				c.bag.Error("arity_mismatch", x.Span,
					fmt.Sprintf("refined type `%s` expects 1 argument, got %d", id.Name, len(x.Args)))
				return rt
			}
			at := c.checkExpr(x.Args[0].Val, rt.Base)
			if !isIntLiteralExpr(x.Args[0].Val) || !types.IsInt(rt.Base) {
				c.unifyCheck(at, rt.Base, x.Args[0].Span)
			}
			return rt
		}
		// Check callee symbol
		if sym := c.lookupValue(id.Name); sym != nil {
			c.res.IdentSyms[id] = sym
			c.recordCall(sym.Module + "." + sym.Name)
			if ft, ok2 := types.Resolve(sym.Type).(*types.FnType); ok2 {
				return c.checkFnInvocation(id.Name, ft, x.TypeArgs, x.Args, x.Span, expected)
			}
		} else {
			c.bag.Error("undefined_function", x.Span, fmt.Sprintf("undefined function `%s`", id.Name),
				"define it or import it with `use`")
			for _, a := range x.Args {
				c.checkExpr(a.Val, nil)
			}
			return types.ErrType
		}
	}

	calleeTy := types.Resolve(c.checkExpr(x.Callee, nil))
	if ft, ok := calleeTy.(*types.FnType); ok {
		return c.checkFnInvocation("<closure>", ft, x.TypeArgs, x.Args, x.Span, expected)
	}
	for _, a := range x.Args {
		c.checkExpr(a.Val, nil)
	}
	return c.freshTVar()
}

func (c *Checker) checkFnInvocation(
	name string,
	ft *types.FnType,
	typeArgs []ast.TypeExpr,
	args []ast.CallArg,
	sp diag.Span,
	expected types.Type,
) types.Type {
	// Instantiate generic type parameters cleanly!
	mapping := map[string]types.Type{}
	for i, tp := range ft.TypeParams {
		if i < len(typeArgs) {
			mapping[tp] = c.resolveTypeExpr(typeArgs[i])
		} else {
			mapping[tp] = c.freshTVar()
		}
	}
	inst := types.Subst(ft, mapping).(*types.FnType)

	if len(args) != len(inst.Params) && name != "println" && name != "print" && name != "eprintln" && name != "eprint" {
		c.bag.Error("arity_mismatch", sp,
			fmt.Sprintf("function `%s` expects %d argument(s), got %d", name, len(inst.Params), len(args)))
	}

	// Track polymorphic effect row binding from closure arguments!
	polyEffs := types.PureRow()
	for i, a := range args {
		var pt types.Type
		if i < len(inst.Params) {
			pt = inst.Params[i]
		}
		at := c.checkExpr(a.Val, pt)
		if pt != nil {
			if isIntLiteralExpr(a.Val) && types.IsInt(pt) {
				c.res.ExprTypes[a.Val] = types.UnwrapRefined(types.Resolve(pt))
			} else {
				c.unifyCheck(at, pt, a.Span)
			}
		}
		if cf, ok := types.Resolve(at).(*types.FnType); ok && cf.Effects != nil {
			polyEffs = polyEffs.Union(cf.Effects)
		}
		// Check mut mode on argument
		if i < len(inst.ParamModes) && inst.ParamModes[i] == ast.ModeMut {
			c.checkTargetMutable(a.Val, a.Span)
		}
	}

	// Check required algebraic effects
	if inst.Effects != nil {
		for eff := range inst.Effects.Effects {
			c.requireEffect(eff, name, sp)
		}
		if inst.Effects.RowVar != "" {
			for eff := range polyEffs.Effects {
				c.requireEffect(eff, name, sp)
			}
		}
	}
	if expected != nil {
		_ = types.Unify(inst.Ret, expected)
	}
	return types.Resolve(inst.Ret)
}

func (c *Checker) checkMethodCallExpr(x *ast.MethodCallExpr, expected types.Type) types.Type {
	// 1. Module-qualified function call `mod.func(...)` or Enum variant constructor `Option.Some(1)` or Effect call `Yield.yield(x)`!
	if id, ok := x.Receiver.(*ast.IdentExpr); ok && c.lookupLocal(id.Name) == nil {
		// Module alias call
		if targetMod, ok2 := c.modAliases[c.curMod][id.Name]; ok2 {
			sym, found := c.res.Symbols[targetMod][x.Method]
			if !found {
				c.bag.Error("unknown_module_item", x.Span,
					fmt.Sprintf("module `%s` has no item `%s`", targetMod, x.Method))
				return types.ErrType
			}
			if targetMod != c.curMod && sym.Vis != ast.VisPub {
				c.bag.Error("private_item", x.Span,
					fmt.Sprintf("item `%s` in module `%s` is private", x.Method, targetMod),
					"mark it `pub` to export from its module")
				return types.ErrType
			}
			c.res.IdentSyms[x] = sym
			c.recordCall(targetMod + "." + x.Method)
			if ft, ok3 := types.Resolve(sym.Type).(*types.FnType); ok3 {
				return c.checkFnInvocation(id.Name+"."+x.Method, ft, x.TypeArgs, x.Args, x.Span, expected)
			}
		}
		// Algebraic Effect operation call: `Yield.yield(v)`, `Clock.now()`, `Log.info(msg)`, `State.get()`!
		if ed, ok2 := c.res.Effects[id.Name]; ok2 && len(ed.Ops) > 0 {
			c.requireEffect(id.Name, id.Name+"."+x.Method, x.Span)
			c.recordCall("effect:" + id.Name + "." + x.Method)
			for _, op := range ed.Ops {
				if op.Name == x.Method {
					for i, a := range x.Args {
						var pt types.Type
						if i < len(op.Params) {
							pt = c.resolveTypeExpr(op.Params[i].Type)
						}
						at := c.checkExpr(a.Val, pt)
						if pt != nil {
							c.unifyCheck(at, pt, a.Span)
						}
					}
					if op.RetType != nil {
						return c.resolveTypeExpr(op.RetType)
					}
					return types.Unit
				}
			}
			c.bag.Error("unknown_effect_op", x.Span, fmt.Sprintf("effect `%s` has no operation `%s`", id.Name, x.Method))
			return types.ErrType
		}
		// Enum variant constructor `Option.Some(42)`, `Tree.Node(l, r)`
		if et, ok2 := c.res.Enums[id.Name]; ok2 {
			inst := c.instantiateEnum(et, expected)
			vi, idx := inst.VariantByName(x.Method)
			if idx < 0 {
				c.bag.Error("unknown_variant", x.Span, fmt.Sprintf("enum `%s` has no variant `%s`", et.Name, x.Method))
				return types.ErrType
			}
			if len(x.Args) != len(vi.Fields) {
				c.bag.Error("arity_mismatch", x.Span,
					fmt.Sprintf("variant `%s.%s` expects %d argument(s), got %d", et.Name, x.Method, len(vi.Fields), len(x.Args)))
			}
			for i, a := range x.Args {
				var ft types.Type
				if i < len(vi.Fields) {
					ft = vi.Fields[i].Type
				}
				at := c.checkExpr(a.Val, ft)
				if ft != nil && (!isIntLiteralExpr(a.Val) || !types.IsInt(ft)) {
					c.unifyCheck(at, ft, a.Span)
				}
			}
			return inst
		}
		// Type reflection & static container constructors (`Vec.new()`, `Map.new()`, `Type.fields(T)`, `task.race(...)`, `Arena.new()`)
		if ret, handled := c.checkStaticBuiltinCall(id.Name, x.Method, x.TypeArgs, x.Args, x.Span, expected); handled {
			return ret
		}
	}

	// 2. Instance method call
	recvTy := types.Resolve(c.checkExpr(x.Receiver, nil))
	baseTy := types.UnwrapRef(types.UnwrapRefined(recvTy))
	tname := typeHeadName(baseTy)

	// Look up user-defined impl / trait method
	if msigs, ok := c.res.MethodSigs[tname]; ok {
		if sig, ok2 := msigs[x.Method]; ok2 {
			mdecl := c.res.Methods[tname][x.Method]
			c.recordCall(tname + "." + x.Method)
			// Check mut self requirement!
			if len(sig.ParamModes) > 0 && sig.ParamModes[0] == ast.ModeMut {
				c.checkTargetMutable(x.Receiver, x.Receiver.GetSpan())
			}
			// Substitute struct/enum type params + method generics
			mapping := map[string]types.Type{}
			if st, ok3 := baseTy.(*types.StructType); ok3 {
				for i, tp := range st.TypeParams {
					if i < len(st.TypeArgs) {
						mapping[tp] = st.TypeArgs[i]
					}
				}
			}
			inst := types.Subst(sig, mapping).(*types.FnType)
			// Build synthetic call args without self
			if len(inst.Params) > 0 {
				sub := *inst
				sub.Params = inst.Params[1:]
				sub.ParamModes = inst.ParamModes[1:]
				_ = mdecl
				return c.checkFnInvocation(tname+"."+x.Method, &sub, x.TypeArgs, x.Args, x.Span, expected)
			}
			return c.checkFnInvocation(tname+"."+x.Method, inst, x.TypeArgs, x.Args, x.Span, expected)
		}
	}

	// Dynamic dispatch on `dyn Trait`!
	if dt, ok := baseTy.(*types.DynTraitType); ok {
		if tr, ok2 := c.res.Traits[dt.TraitName]; ok2 {
			for _, m := range tr.Methods {
				if m.Name == x.Method {
					sig := c.resolveFnSig(m, baseTy)
					sub := *sig
					if len(sub.Params) > 0 {
						sub.Params = sub.Params[1:]
						sub.ParamModes = sub.ParamModes[1:]
					}
					return c.checkFnInvocation("dyn "+dt.TraitName+"."+x.Method, &sub, x.TypeArgs, x.Args, x.Span, expected)
				}
			}
		}
		c.bag.Error("unknown_method", x.Span, fmt.Sprintf("trait `%s` has no method `%s`", dt.TraitName, x.Method))
		return types.ErrType
	}

	// Blanket impl method lookup (e.g. `impl[T: Display] ToString for T` -> `x.to_string()`!)
	for _, ti := range c.res.TraitImpls {
		if !ti.IsBlanket {
			continue
		}
		if m, ok := ti.Methods[x.Method]; ok {
			allOk := true
			for _, b := range ti.Bounds {
				if !c.Implements(baseTy, b) {
					allOk = false
					break
				}
			}
			if allOk {
				c.recordCall("blanket:" + ti.TraitName + "." + x.Method)
				for _, a := range x.Args {
					c.checkExpr(a.Val, nil)
				}
				if m.RetType != nil {
					return c.resolveTypeExpr(m.RetType)
				}
				return types.Unit
			}
		}
	}

	// Built-in generic container / str / slice / Iter / Arena / File methods
	return c.checkBuiltinInstanceMethod(baseTy, x.Receiver, x.Method, x.Args, x.Span, expected)
}

func (c *Checker) checkStaticBuiltinCall(ns, method string, targs []ast.TypeExpr, args []ast.CallArg, sp diag.Span, expected types.Type) (types.Type, bool) {
	// Built-in effect checks on namespaces like `fs.read_text`, `Clock.now`, `net.get`
	full := ns + "." + method
	switch full {
	case "fs.read_text", "fs.read_bytes", "fs.read_lines", "fs.exists", "fs.list_dir":
		c.requireEffect("fs.Read", full, sp)
	case "fs.write_text", "fs.write_bytes", "fs.remove", "fs.mkdir_all":
		c.requireEffect("fs.Write", full, sp)
	case "Clock.now", "time.now_ns", "time.unix_ms":
		c.requireEffect("Clock", full, sp)
	case "http.get", "http.post", "net.get":
		c.requireEffect("net.Http", full, sp)
	case "task.sleep", "task.race", "task.all", "task.scope", "task.spawn":
		c.requireEffect("Async", full, sp)
	}
	for _, a := range args {
		c.checkExpr(a.Val, nil)
	}

	switch ns {
	case "Vec":
		var elemTy types.Type = c.freshTVar()
		if len(targs) == 1 {
			elemTy = c.resolveTypeExpr(targs[0])
		} else if st, ok := types.Resolve(expected).(*types.StructType); ok && st.Name == "Vec" && len(st.TypeArgs) == 1 {
			elemTy = st.TypeArgs[0]
		}
		if method == "new" || method == "with_capacity" || method == "from_array" {
			return &types.StructType{Name: "Vec", TypeArgs: []types.Type{elemTy}, Builtin: true}, true
		}
	case "Map", "HashMap":
		var kt, vt types.Type = c.freshTVar(), c.freshTVar()
		if len(targs) == 2 {
			kt = c.resolveTypeExpr(targs[0])
			vt = c.resolveTypeExpr(targs[1])
		} else if st, ok := types.Resolve(expected).(*types.StructType); ok && (st.Name == "Map" || st.Name == "HashMap") && len(st.TypeArgs) == 2 {
			kt, vt = st.TypeArgs[0], st.TypeArgs[1]
		}
		if method == "new" || method == "with_capacity" {
			return &types.StructType{Name: "Map", TypeArgs: []types.Type{kt, vt}, Builtin: true}, true
		}
	case "StrVec":
		if method == "new" || method == "with_capacity" {
			return c.res.Structs["StrVec"], true
		}
	case "StrMap":
		if method == "new" || method == "with_capacity" {
			return c.res.Structs["StrMap"], true
		}
	case "Set":
		var et types.Type = c.freshTVar()
		if len(targs) == 1 {
			et = c.resolveTypeExpr(targs[0])
		}
		if method == "new" || method == "with_capacity" {
			return &types.StructType{Name: "Set", TypeArgs: []types.Type{et}, Builtin: true}, true
		}
	case "Deque":
		var et types.Type = c.freshTVar()
		if len(targs) == 1 {
			et = c.resolveTypeExpr(targs[0])
		}
		if method == "new" || method == "with_capacity" {
			return &types.StructType{Name: "Deque", TypeArgs: []types.Type{et}, Builtin: true}, true
		}
	case "BinaryHeap":
		var et types.Type = c.freshTVar()
		if len(targs) == 1 {
			et = c.resolveTypeExpr(targs[0])
		}
		if method == "new" || method == "with_capacity" {
			return &types.StructType{Name: "BinaryHeap", TypeArgs: []types.Type{et}, Builtin: true}, true
		}
	case "Bytes":
		if method == "new" || method == "with_capacity" || method == "zeroed" || method == "from_str" {
			return c.res.Structs["Bytes"], true
		}
	case "StringBuilder":
		if method == "new" || method == "with_capacity" {
			return c.res.Structs["StringBuilder"], true
		}
	case "Arena":
		if method == "new" {
			return c.res.Structs["Arena"], true
		}
	case "File":
		if method == "open" || method == "create" {
			if method == "open" {
				c.requireEffect("fs.Read", full, sp)
			} else {
				c.requireEffect("fs.Write", full, sp)
			}
			return c.res.Structs["File"], true
		}
	case "Tx":
		if method == "begin" {
			return c.res.Structs["Tx"], true
		}
	case "JsonDoc":
		if method == "parse" {
			return c.res.Structs["JsonDoc"], true
		}
	case "JsonBuilder":
		if method == "new" {
			return c.res.Structs["JsonBuilder"], true
		}
	case "Regex":
		if method == "compile" {
			return c.res.Structs["Regex"], true
		}
	case "Cli":
		if method == "new" {
			return c.res.Structs["Cli"], true
		}
	case "HttpServer":
		if method == "new" {
			return c.res.Structs["HttpServer"], true
		}
	case "Rng":
		if method == "seeded" {
			return c.res.Structs["Rng"], true
		}
	case "AtomicI64":
		if method == "new" {
			return c.res.Structs["AtomicI64"], true
		}
	case "Type":
		switch method {
		case "name":
			return types.Str, true
		case "size", "field_count":
			return types.I64, true
		case "fields":
			return &types.StructType{Name: "Vec", TypeArgs: []types.Type{c.res.Structs["FieldMeta"]}, Builtin: true}, true
		}
	case "task":
		switch method {
		case "deterministic":
			return types.Unit, true
		case "race":
			if len(args) > 0 {
				if ft, ok := types.Resolve(c.res.ExprTypes[args[0].Val]).(*types.FnType); ok {
					return ft.Ret, true
				}
			}
			return types.I64, true
		case "sleep":
			return types.Unit, true
		case "all":
			if len(args) == 2 {
				var t0, t1 types.Type = types.I64, types.I64
				if ft, ok := types.Resolve(c.res.ExprTypes[args[0].Val]).(*types.FnType); ok {
					t0 = ft.Ret
				}
				if ft, ok := types.Resolve(c.res.ExprTypes[args[1].Val]).(*types.FnType); ok {
					t1 = ft.Ret
				}
				return &types.TupleType{Elems: []types.Type{t0, t1}}, true
			}
			return types.Unit, true
		}
	case "Clock":
		if method == "now" {
			return types.Duration, true
		}
		if method == "fixed" {
			return types.Unit, true
		}
	case "fs":
		switch method {
		case "read_text":
			return types.Str, true
		case "write_text", "remove", "exists":
			return types.Bool, true
		case "scoped_dir", "memory":
			return types.Unit, true
		}
	case "sys":
		switch method {
		case "argc", "exec":
			return types.I64, true
		case "arg":
			return types.Str, true
		case "exit":
			return types.Never, true
		}
	case "str":
		switch method {
		case "len", "byte_at", "find", "parse_i64":
			return types.I64, true
		case "eq", "contains", "starts_with", "ends_with":
			return types.Bool, true
		case "slice", "concat", "from_i64":
			return types.Str, true
		}
	case "hash":
		return types.I64, true
	case "crypto":
		return types.Str, true
	case "enc":
		if method == "base64_decode" {
			return c.res.Structs["Bytes"], true
		}
		return types.Str, true
	case "json":
		if method == "parse" {
			return c.res.Structs["JsonDoc"], true
		}
		return types.Bool, true
	case "sort":
		if method == "is_sorted" {
			return types.Bool, true
		}
		return types.Unit, true
	case "wasm", "dom", "canvas", "mem":
		return types.I64, true
	}
	return nil, false
}

func (c *Checker) checkBuiltinInstanceMethod(baseTy types.Type, recv ast.Expr, method string, args []ast.CallArg, sp diag.Span, expected types.Type) types.Type {
	// Check mutating builtin methods enforce mutable receiver
	switch method {
	case "push", "pop", "set", "insert", "remove", "clear", "sort", "reverse",
		"push_str", "push_byte", "push_i64", "push_f64", "push_back", "push_front",
		"pop_back", "pop_front", "append", "alloc":
		c.checkTargetMutable(recv, recv.GetSpan())
	}

	switch t := baseTy.(type) {
	case *types.StructType:
		switch t.Name {
		case "Vec":
			elem := types.Type(types.I64)
			if len(t.TypeArgs) == 1 {
				elem = t.TypeArgs[0]
			}
			for i, a := range args {
				var hint types.Type
				if method == "push" && i == 0 {
					hint = elem
				} else if method == "set" && i == 1 {
					hint = elem
				}
				at := c.checkExpr(a.Val, hint)
				if hint != nil && (!isIntLiteralExpr(a.Val) || !types.IsInt(hint)) {
					c.unifyCheck(at, hint, a.Span)
				}
			}
			switch method {
			case "len", "cap":
				return types.I64
			case "is_empty":
				return types.Bool
			case "push", "clear", "reverse", "set", "sort", "append":
				return types.Unit
			case "pop":
				return c.makeOption(elem)
			case "get":
				return c.makeOption(&types.RefType{Inner: elem})
			case "get_or":
				return elem
			case "iter", "into_iter":
				return &types.StructType{Name: "Iter", TypeArgs: []types.Type{elem}, Builtin: true}
			case "clone":
				return t
			}
		case "Iter":
			elem := types.Type(types.I64)
			if len(t.TypeArgs) == 1 {
				elem = t.TypeArgs[0]
			}
			for _, a := range args {
				c.checkExpr(a.Val, nil)
			}
			switch method {
			case "filter":
				return t
			case "map":
				var outElem types.Type = c.freshTVar()
				if len(args) > 0 {
					if ft, ok := types.Resolve(c.res.ExprTypes[args[0].Val]).(*types.FnType); ok {
						outElem = ft.Ret
					}
				}
				return &types.StructType{Name: "Iter", TypeArgs: []types.Type{outElem}, Builtin: true}
			case "take", "skip":
				return t
			case "collect":
				return &types.StructType{Name: "Vec", TypeArgs: []types.Type{elem}, Builtin: true}
			case "sum", "count":
				return types.I64
			case "fold":
				if len(args) > 0 {
					return c.res.ExprTypes[args[0].Val]
				}
				return types.I64
			}
		case "Map":
			kt, vt := types.Type(types.I64), types.Type(types.I64)
			if len(t.TypeArgs) == 2 {
				kt, vt = t.TypeArgs[0], t.TypeArgs[1]
			}
			for i, a := range args {
				var hint types.Type
				if (method == "insert" || method == "get" || method == "get_or" || method == "contains" || method == "remove") && i == 0 {
					hint = kt
				} else if (method == "insert" || method == "get_or") && i == 1 {
					hint = vt
				}
				at := c.checkExpr(a.Val, hint)
				if hint != nil && (!isIntLiteralExpr(a.Val) || !types.IsInt(hint)) {
					c.unifyCheck(at, hint, a.Span)
				}
			}
			switch method {
			case "len":
				return types.I64
			case "contains", "is_empty":
				return types.Bool
			case "insert", "clear":
				return types.Unit
			case "get", "remove":
				return c.makeOption(vt)
			case "get_or":
				return vt
			}
		case "Set", "Deque", "BinaryHeap":
			elem := types.Type(types.I64)
			if len(t.TypeArgs) == 1 {
				elem = t.TypeArgs[0]
			}
			for _, a := range args {
				c.checkExpr(a.Val, elem)
			}
			switch method {
			case "len":
				return types.I64
			case "contains", "is_empty":
				return types.Bool
			case "pop", "pop_front", "pop_back", "peek":
				return elem
			default:
				return types.Unit
			}
		case "Arena":
			for _, a := range args {
				c.checkExpr(a.Val, nil)
			}
			if method == "alloc" && len(args) == 1 {
				inner := c.res.ExprTypes[args[0].Val]
				var prov []string
				if id, ok := recv.(*ast.IdentExpr); ok {
					prov = []string{id.Name}
				}
				return &types.RefType{Inner: inner, Provenance: prov}
			}
			return types.I64
		case "File":
			for _, a := range args {
				c.checkExpr(a.Val, nil)
			}
			switch method {
			case "read_all":
				return types.Str
			case "write_all", "close":
				return types.Unit
			}
		case "Tx":
			for _, a := range args {
				c.checkExpr(a.Val, nil)
			}
			return types.Unit
		case "StringBuilder":
			for _, a := range args {
				c.checkExpr(a.Val, nil)
			}
			if method == "finish" || method == "to_str" {
				return types.Str
			}
			if method == "len" {
				return types.I64
			}
			return types.Unit
		case "Bytes":
			for _, a := range args {
				c.checkExpr(a.Val, nil)
			}
			if method == "len" {
				return types.I64
			}
			if method == "to_str" {
				return types.Str
			}
			return types.Unit
		case "StrVec":
			for _, a := range args {
				c.checkExpr(a.Val, nil)
			}
			switch method {
			case "len":
				return types.I64
			case "get", "pop":
				return types.Str
			default:
				return types.Unit
			}
		case "StrMap":
			for _, a := range args {
				c.checkExpr(a.Val, nil)
			}
			switch method {
			case "get_or":
				return types.I64
			case "contains":
				return types.Bool
			default:
				return types.Unit
			}
		case "JsonDoc":
			for _, a := range args {
				c.checkExpr(a.Val, nil)
			}
			switch method {
			case "is_valid", "has_key", "get_bool":
				return types.Bool
			case "len", "get_i64", "get_path_i64":
				return types.I64
			case "get_str", "get_path":
				return types.Str
			}
		case "JsonBuilder":
			for _, a := range args {
				c.checkExpr(a.Val, nil)
			}
			if method == "finish" {
				return types.Str
			}
			return types.Unit
		case "Regex":
			for _, a := range args {
				c.checkExpr(a.Val, nil)
			}
			switch method {
			case "is_valid", "is_match":
				return types.Bool
			case "find", "replace_all":
				return types.Str
			}
		case "UiNode":
			for _, a := range args {
				c.checkExpr(a.Val, nil)
			}
			if method == "diff_count" || method == "child_count" {
				return types.I64
			}
			if method == "to_html" {
				return types.Str
			}
			return types.Unit
		}
	case *types.SliceType, *types.ArrayType:
		for _, a := range args {
			c.checkExpr(a.Val, nil)
		}
		if method == "len" {
			return types.I64
		}
		if method == "is_empty" {
			return types.Bool
		}
		if method == "iter" {
			var el types.Type = types.I64
			if sl, ok := t.(*types.SliceType); ok {
				el = sl.Elem
			} else if ar, ok := t.(*types.ArrayType); ok {
				el = ar.Elem
			}
			return &types.StructType{Name: "Iter", TypeArgs: []types.Type{el}, Builtin: true}
		}
	case *types.PrimType:
		for _, a := range args {
			c.checkExpr(a.Val, nil)
		}
		if t.Kind == types.PrimStr {
			switch method {
			case "len", "byte_at", "find", "rfind", "parse_i64", "parse_i64_or":
				return types.I64
			case "parse_f64", "parse_f64_or":
				return types.F64
			case "is_empty", "contains", "starts_with", "ends_with":
				return types.Bool
			case "trim", "to_lower", "to_upper", "replace", "slice", "repeat", "strip_prefix", "strip_suffix", "to_owned":
				return types.Str
			case "split", "lines":
				return &types.StructType{Name: "Vec", TypeArgs: []types.Type{types.Str}, Builtin: true}
			}
		}
		if types.IsInt(t) {
			switch method {
			case "wrapping_add", "wrapping_sub", "wrapping_mul", "saturating_add", "saturating_sub", "abs", "min", "max", "clamp":
				return t
			case "to_str":
				return types.Str
			}
		}
	case *types.EnumType:
		for _, a := range args {
			c.checkExpr(a.Val, nil)
		}
		if t.Name == "Option" && len(t.TypeArgs) == 1 {
			switch method {
			case "is_some", "is_none":
				return types.Bool
			case "unwrap", "unwrap_or":
				return t.TypeArgs[0]
			}
		}
		if t.Name == "Result" && len(t.TypeArgs) == 2 {
			switch method {
			case "is_ok", "is_err":
				return types.Bool
			case "unwrap", "unwrap_or":
				return t.TypeArgs[0]
			}
		}
	}
	for _, a := range args {
		c.checkExpr(a.Val, nil)
	}
	return c.freshTVar()
}

func (c *Checker) makeOption(inner types.Type) *types.EnumType {
	opt := c.res.Enums["Option"]
	return types.Subst(opt, map[string]types.Type{"T": inner}).(*types.EnumType)
}

func (c *Checker) instantiateEnum(et *types.EnumType, expected types.Type) *types.EnumType {
	if len(et.TypeParams) == 0 {
		return et
	}
	mapping := map[string]types.Type{}
	if expE, ok := types.Resolve(expected).(*types.EnumType); ok && expE.Name == et.Name && len(expE.TypeArgs) == len(et.TypeParams) {
		for i, tp := range et.TypeParams {
			mapping[tp] = expE.TypeArgs[i]
		}
	} else {
		for _, tp := range et.TypeParams {
			mapping[tp] = c.freshTVar()
		}
	}
	inst := types.Subst(et, mapping).(*types.EnumType)
	inst.TypeArgs = make([]types.Type, len(et.TypeParams))
	for i, tp := range et.TypeParams {
		inst.TypeArgs[i] = mapping[tp]
	}
	return inst
}

func (c *Checker) checkFieldAccess(x *ast.FieldAccessExpr) types.Type {
	// Module item access (`mod.CONST`) or unit Enum variant (`Color.Red`)
	if id, ok := x.Object.(*ast.IdentExpr); ok && c.lookupLocal(id.Name) == nil {
		if targetMod, ok2 := c.modAliases[c.curMod][id.Name]; ok2 {
			sym, found := c.res.Symbols[targetMod][x.Field]
			if !found {
				c.bag.Error("unknown_module_item", x.Span,
					fmt.Sprintf("module `%s` has no item `%s`", targetMod, x.Field))
				return types.ErrType
			}
			if targetMod != c.curMod && sym.Vis != ast.VisPub {
				c.bag.Error("private_item", x.Span,
					fmt.Sprintf("item `%s` in module `%s` is private", x.Field, targetMod),
					"mark it `pub` to export from its module")
				return types.ErrType
			}
			c.res.IdentSyms[x] = sym
			if sym.Type != nil {
				return sym.Type
			}
			return c.freshTVar()
		}
		if et, ok2 := c.res.Enums[id.Name]; ok2 {
			if _, idx := et.VariantByName(x.Field); idx >= 0 {
				return c.instantiateEnum(et, nil)
			}
			c.bag.Error("unknown_variant", x.Span, fmt.Sprintf("enum `%s` has no variant `%s`", et.Name, x.Field))
			return types.ErrType
		}
	}

	objTy := types.UnwrapRef(types.UnwrapRefined(types.Resolve(c.checkExpr(x.Object, nil))))
	if x.Dynamic != nil {
		// Comptime reflection field access `val.(field)`
		c.checkExpr(x.Dynamic, nil)
		return c.freshTVar()
	}
	if x.TupleIdx >= 0 {
		if tt, ok := objTy.(*types.TupleType); ok {
			if x.TupleIdx >= len(tt.Elems) {
				c.bag.Error("tuple_index_oob", x.Span,
					fmt.Sprintf("tuple index %d out of bounds for `%s`", x.TupleIdx, tt.String()))
				return types.ErrType
			}
			return tt.Elems[x.TupleIdx]
		}
		return c.freshTVar()
	}
	if st, ok := objTy.(*types.StructType); ok {
		if st.Name == "FieldMeta" && x.Field == "name" {
			return types.Str
		}
		if fi, idx := st.FieldByName(x.Field); idx >= 0 {
			if st.Module != "" && st.Module != "<builtin>" && st.Module != c.curMod && fi.Vis == ast.VisPrivate {
				c.bag.Error("private_field", x.Span,
					fmt.Sprintf("field `%s` of struct `%s` is private", x.Field, st.Name),
					"mark the field `pub` or `pub(read)`")
			}
			return fi.Type
		}
		if !st.Builtin {
			c.bag.Error("unknown_field", x.Span, fmt.Sprintf("struct `%s` has no field `%s`", st.Name, x.Field))
			return types.ErrType
		}
	}
	return c.freshTVar()
}

func (c *Checker) checkStructLit(x *ast.StructLitExpr, expected types.Type) types.Type {
	name := x.TypePath[len(x.TypePath)-1]
	st, ok := c.res.Structs[name]
	if !ok {
		c.bag.Error("unknown_struct", x.Span, fmt.Sprintf("unknown struct `%s`", name))
		return types.ErrType
	}
	mapping := map[string]types.Type{}
	for i, tp := range st.TypeParams {
		if i < len(x.TypeArgs) {
			mapping[tp] = c.resolveTypeExpr(x.TypeArgs[i])
		} else {
			mapping[tp] = c.freshTVar()
		}
	}
	inst := types.Subst(st, mapping).(*types.StructType)
	inst.TypeArgs = make([]types.Type, len(st.TypeParams))
	for i, tp := range st.TypeParams {
		inst.TypeArgs[i] = mapping[tp]
	}

	provided := map[string]bool{}
	for _, fi := range x.Fields {
		provided[fi.Name] = true
		fld, idx := inst.FieldByName(fi.Name)
		if idx < 0 {
			c.bag.Error("unknown_field", fi.Span, fmt.Sprintf("struct `%s` has no field `%s`", inst.Name, fi.Name))
			c.checkExpr(fi.Value, nil)
			continue
		}
		vt := c.checkExpr(fi.Value, fld.Type)
		if !isIntLiteralExpr(fi.Value) || !types.IsInt(fld.Type) {
			c.unifyCheck(vt, fld.Type, fi.Value.GetSpan())
		}
	}
	if x.Spread != nil {
		spTy := c.checkExpr(x.Spread, inst)
		c.unifyCheck(spTy, inst, x.Spread.GetSpan())
	} else {
		for _, fld := range inst.Fields {
			if !provided[fld.Name] {
				c.bag.Error("missing_field", x.Span,
					fmt.Sprintf("missing field `%s` in initializer for struct `%s`", fld.Name, inst.Name))
			}
		}
	}
	if expected != nil {
		_ = types.Unify(inst, expected)
	}
	return inst
}

func (c *Checker) checkTargetMutable(target ast.Expr, sp diag.Span) {
	// Check root variable mutability AND modular split-borrow projections!
	root, field := rootAndFirstField(target)
	if root == "" {
		return
	}
	if sym := c.lookupLocal(root); sym != nil {
		// Check modular split-borrow restriction (`fn advance(self.{mut score, level})`)!
		if len(sym.Projs) > 0 {
			if field == "" {
				c.bag.Error("split_borrow_violation", sp,
					fmt.Sprintf("cannot mutate whole parameter `%s` when signature declares split-borrow projection", root),
					"only mutate the explicitly declared `mut` projected fields")
				return
			}
			for _, pj := range sym.Projs {
				if pj.Name == field {
					if !pj.Mut {
						c.bag.Error("split_borrow_violation", sp,
							fmt.Sprintf("cannot mutate field `%s.%s`: signature only grants read access to `%s`", root, field, field),
							fmt.Sprintf("change `%s` to `mut %s` in the parameter projection", field, field))
					}
					return
				}
			}
			c.bag.Error("split_borrow_violation", sp,
				fmt.Sprintf("cannot mutate field `%s.%s`: not declared in split-borrow projection", root, field),
				fmt.Sprintf("add `mut %s` to `%s.{...}` in the signature", field, root))
			return
		}
		if rt, ok := types.Resolve(sym.Type).(*types.RefType); ok && !rt.Mut {
			c.bag.Error("cannot_mutate_ref", sp,
				fmt.Sprintf("cannot mutate through immutable reference `%s`", root),
				"bind a mutable reference (`var &r = mut place`) or mutate the owning binding")
			return
		}
		if !sym.IsMut {
			c.bag.Error("cannot_mutate_immutable", sp,
				fmt.Sprintf("cannot mutate immutable binding `%s`", root),
				fmt.Sprintf("declare `%s` with `var` or accept `mut %s`", root, root))
			return
		}
		// Check pub(read) field mutability across modules
		if fa, ok := target.(*ast.FieldAccessExpr); ok {
			if ot, ok2 := c.res.ExprTypes[fa.Object]; ok2 {
				if st, ok3 := types.UnwrapRef(types.Resolve(ot)).(*types.StructType); ok3 {
					if fi, idx := st.FieldByName(fa.Field); idx >= 0 && fi.Vis == ast.VisPubRead && st.Module != c.curMod {
						c.bag.Error("cannot_mutate_pub_read", sp,
							fmt.Sprintf("field `%s` of `%s` is `pub(read)` and cannot be mutated outside module `%s`",
								fa.Field, st.Name, st.Module))
					}
				}
			}
		}
		return
	}
	// Check global const / immutable static
	if sym, ok := c.res.Symbols[c.curMod][root]; ok {
		if sym.Kind == SymConst || (sym.Kind == SymStatic && !sym.IsMut) {
			c.bag.Error("cannot_mutate_immutable", sp,
				fmt.Sprintf("cannot mutate immutable global `%s`", root),
				"declare with `static mut`")
		}
	}
}

func rootAndFirstField(e ast.Expr) (string, string) {
	switch x := e.(type) {
	case *ast.IdentExpr:
		return x.Name, ""
	case *ast.FieldAccessExpr:
		r, f := rootAndFirstField(x.Object)
		if f == "" {
			return r, x.Field
		}
		return r, f
	case *ast.IndexExpr:
		return rootAndFirstField(x.Object)
	case *ast.UnaryExpr:
		return rootAndFirstField(x.Expr)
	default:
		return "", ""
	}
}

func findEnumForVariant(expected types.Type, variant string, allEnums map[string]*types.EnumType) *types.EnumType {
	if expected != nil {
		if et, ok := types.UnwrapRef(types.Resolve(expected)).(*types.EnumType); ok {
			if _, idx := et.VariantByName(variant); idx >= 0 {
				return et
			}
		}
		if ut, ok := types.Resolve(expected).(*types.UnionType); ok {
			for _, m := range ut.Members {
				if et, ok2 := m.(*types.EnumType); ok2 {
					if _, idx := et.VariantByName(variant); idx >= 0 {
						return et
					}
				}
			}
		}
	}
	// If unique across all enums in program, infer unambiguously
	var match *types.EnumType
	count := 0
	for _, et := range allEnums {
		if _, idx := et.VariantByName(variant); idx >= 0 {
			match = et
			count++
		}
	}
	if count == 1 {
		return match
	}
	return nil
}

func extractHandledEffects(h ast.Expr, handlers map[string]*ast.HandlerDecl) []string {
	switch x := h.(type) {
	case *ast.MethodCallExpr:
		if id, ok := x.Receiver.(*ast.IdentExpr); ok {
			full := id.Name + "." + x.Method
			if hd, ok2 := handlers[full]; ok2 {
				return []string{strings.Join(hd.Effect.Path, ".")}
			}
			switch id.Name {
			case "fs":
				return []string{"fs.Read", "fs.Write"}
			case "task":
				return []string{"Async", "task.Async", "Clock", "Random"}
			case "Clock":
				return []string{"Clock"}
			case "Arena":
				return []string{"Arena"}
			case "net":
				return []string{"net.Http", "net.Listen"}
			default:
				return []string{id.Name}
			}
		}
	case *ast.CallExpr:
		if id, ok := x.Callee.(*ast.IdentExpr); ok {
			if hd, ok2 := handlers[id.Name]; ok2 {
				return []string{strings.Join(hd.Effect.Path, ".")}
			}
		}
	case *ast.IdentExpr:
		if hd, ok := handlers[x.Name]; ok {
			return []string{strings.Join(hd.Effect.Path, ".")}
		}
	}
	return nil
}

func isBuiltinNamespace(name string) bool {
	switch name {
	case "Vec", "Map", "HashMap", "StrVec", "StrMap", "Set", "Deque", "BinaryHeap", "Iter", "Bytes", "StringBuilder",
		"BitSet", "Arena", "JsonDoc", "JsonBuilder", "Regex", "Cli", "HttpServer",
		"Request", "Response", "HttpResp", "UiNode", "Rng", "AtomicI64", "Type",
		"File", "Tx", "Task", "Clock", "task", "fs", "net", "http", "io", "sys", "str",
		"sort", "hash", "crypto", "enc", "json", "time",
		"wasm", "dom", "canvas", "mem", "sim":
		return true
	}
	return false
}
