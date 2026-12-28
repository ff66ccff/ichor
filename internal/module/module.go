package module

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"ichor/internal/ast"
	"ichor/internal/diag"
	"ichor/internal/parser"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Manifest represents a project's `ichor.toml` package manifest.
type Manifest struct {
	Name    string
	Version string
	Caps    []string          // Explicit least-privilege capabilities granted to package
	Deps    map[string]string // Local alias -> path
}

// ParseManifest parses a simple `ichor.toml` file without external dependencies.
func ParseManifest(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	m := &Manifest{
		Version: "0.1.0",
		Deps:    map[string]string{},
	}
	section := ""
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(line[1 : len(line)-1])
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		switch section {
		case "", "package":
			switch k {
			case "name":
				m.Name = strings.Trim(v, `"`)
			case "version":
				m.Version = strings.Trim(v, `"`)
			case "caps":
				m.Caps = parseStringArray(v)
			}
		case "capabilities":
			if k == "allow" || k == "caps" {
				m.Caps = append(m.Caps, parseStringArray(v)...)
			}
		case "dependencies", "deps":
			m.Deps[k] = strings.Trim(v, `"`)
		}
	}
	return m, nil
}

func parseStringArray(v string) []string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "[")
	v = strings.TrimSuffix(v, "]")
	if strings.TrimSpace(v) == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		s := strings.Trim(strings.TrimSpace(p), `"'`)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// LoadedModule holds a parsed module, its source text, and its content-addressed hashes.
type LoadedModule struct {
	Key           string
	Path          string
	Source        string
	File          *ast.File
	SourceHash    string // SHA-256 of full source
	InterfaceHash string // SHA-256 of ONLY exported signatures (early-cutoff firewall!)
	Imports       []string
}

// Program is a complete loaded multi-module Ichor program.
type Program struct {
	RootDir  string
	Manifest *Manifest
	EntryKey string
	Modules  map[string]*LoadedModule
	Order    []string // topological dependency order (dependencies first)
	Sources  map[string]string
}

// ComputeInterfaceHash hashes ONLY public signatures (types, field layouts, provenance,
// effect rows, throws, and requires/ensures contracts) — completely ignoring private bodies!
// Editing a function body without changing its public signature keeps InterfaceHash IDENTICAL,
// giving true early-cutoff incremental compilation.
func ComputeInterfaceHash(f *ast.File) string {
	var sb strings.Builder
	for _, it := range f.Items {
		switch d := it.(type) {
		case *ast.FnDecl:
			if d.Vis != ast.VisPub {
				continue
			}
			fmt.Fprintf(&sb, "fn %s[%d](", d.Name, len(d.Generics))
			for _, pr := range d.Params {
				fmt.Fprintf(&sb, "%d:%s:", pr.Mode, pr.Name)
				for _, pj := range pr.Projections {
					fmt.Fprintf(&sb, ".{%v:%s}", pj.Mut, pj.Name)
				}
				if pr.Type != nil {
					sb.WriteString(typeSig(pr.Type))
				}
				sb.WriteByte(',')
			}
			sb.WriteString(")->")
			if d.RetType != nil {
				sb.WriteString(typeSig(d.RetType))
			}
			for _, e := range d.Effects {
				sb.WriteString("+")
				sb.WriteString(strings.Join(e.Path, "."))
			}
			for _, th := range d.Throws {
				sb.WriteString("!")
				sb.WriteString(typeSig(th))
			}
			for _, c := range d.Contracts {
				fmt.Fprintf(&sb, "C(%v:%s)", c.IsEnsures, c.RetBinder)
			}
			sb.WriteByte('\n')
		case *ast.StructDecl:
			if d.Vis != ast.VisPub {
				continue
			}
			fmt.Fprintf(&sb, "struct(%d) %s[%d]{", d.Tier, d.Name, len(d.Generics))
			for _, fl := range d.Fields {
				fmt.Fprintf(&sb, "%d:%s:%s;", fl.Vis, fl.Name, typeSig(fl.Type))
			}
			sb.WriteString("}\n")
		case *ast.EnumDecl:
			if d.Vis != ast.VisPub {
				continue
			}
			fmt.Fprintf(&sb, "enum(%d) %s[%d]{", d.Tier, d.Name, len(d.Generics))
			for _, v := range d.Variants {
				fmt.Fprintf(&sb, "%s(", v.Name)
				for _, fl := range v.Fields {
					fmt.Fprintf(&sb, "%s:%s,", fl.Name, typeSig(fl.Type))
				}
				sb.WriteString(");")
			}
			sb.WriteString("}\n")
		case *ast.TraitDecl:
			if d.Vis != ast.VisPub {
				continue
			}
			fmt.Fprintf(&sb, "trait %s[%d]{", d.Name, len(d.Generics))
			for _, m := range d.Methods {
				fmt.Fprintf(&sb, "fn %s(%d);", m.Name, len(m.Params))
			}
			sb.WriteString("}\n")
		case *ast.EffectDecl:
			if d.Vis != ast.VisPub {
				continue
			}
			fmt.Fprintf(&sb, "effect %s{", d.Name)
			for _, op := range d.Ops {
				fmt.Fprintf(&sb, "%d:%s(%d);", op.Discipline, op.Name, len(op.Params))
			}
			sb.WriteString("}\n")
		case *ast.TypeAliasDecl:
			if d.Vis != ast.VisPub {
				continue
			}
			fmt.Fprintf(&sb, "type %s=%s\n", d.Name, typeSig(d.Target))
		case *ast.ConstDecl:
			if d.Vis != ast.VisPub {
				continue
			}
			fmt.Fprintf(&sb, "const %s:%s\n", d.Name, typeSig(d.Type))
		}
	}
	h := sha256.Sum256([]byte(sb.String()))
	return hex.EncodeToString(h[:16])
}

func typeSig(t ast.TypeExpr) string {
	if t == nil {
		return "_"
	}
	switch x := t.(type) {
	case *ast.NamedType:
		var args []string
		for _, a := range x.TypeArgs {
			args = append(args, typeSig(a))
		}
		s := strings.Join(x.Path, ".")
		if len(args) > 0 {
			s += "[" + strings.Join(args, ",") + "]"
		}
		if len(x.Provenance) > 0 {
			s += "of(" + strings.Join(x.Provenance, ",") + ")"
		}
		return s
	case *ast.RefType:
		return fmt.Sprintf("ref(%v,%s,of(%s))", x.Mut, typeSig(x.Inner), strings.Join(x.Provenance, ","))
	case *ast.SliceType:
		return fmt.Sprintf("slice(%v,%s)", x.Mut, typeSig(x.Elem))
	case *ast.ArrayType:
		return fmt.Sprintf("arr(%s)", typeSig(x.Elem))
	case *ast.TupleType:
		var es []string
		for _, e := range x.Elems {
			es = append(es, typeSig(e))
		}
		return "(" + strings.Join(es, ",") + ")"
	case *ast.DynType:
		return "dyn:" + typeSig(x.Trait)
	case *ast.UnionType:
		var ms []string
		for _, m := range x.Members {
			ms = append(ms, typeSig(m))
		}
		return strings.Join(ms, "|")
	case *ast.RefinedType:
		return "refn:" + x.Binder + ":" + typeSig(x.Base)
	case *ast.FnType:
		return fmt.Sprintf("fn(%d)->%s", len(x.Params), typeSig(x.Ret))
	default:
		return "?"
	}
}

// StdlibProvider resolves `std.*` module source code (embedded directly in the compiler binary).
type StdlibProvider func(modKey string) (string, bool)

// LoadProgram parses an entry file (or inline source) and transitively resolves all `use` imports,
// detecting circular imports and building a topological compilation order.
func LoadProgram(entryPath string, entrySrc string, stdProvider StdlibProvider, bag *diag.Bag) *Program {
	rootDir := "."
	if entryPath != "" && entryPath != "<memory>" && entryPath != "<repl>" {
		abs, err := filepath.Abs(entryPath)
		if err == nil {
			entryPath = abs
			rootDir = filepath.Dir(abs)
		}
	}

	var manifest *Manifest
	// Walk upward to find ichor.toml if present
	dir := rootDir
	for i := 0; i < 6; i++ {
		cand := filepath.Join(dir, "ichor.toml")
		if _, err := os.Stat(cand); err == nil {
			if m, err2 := ParseManifest(cand); err2 == nil {
				manifest = m
				rootDir = dir
			}
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	prog := &Program{
		RootDir:  rootDir,
		Manifest: manifest,
		EntryKey: "main",
		Modules:  map[string]*LoadedModule{},
		Sources:  map[string]string{},
	}

	visiting := map[string]bool{}
	visited := map[string]bool{}

	var load func(modKey, path, src string, importSpan diag.Span)
	load = func(modKey, path, src string, importSpan diag.Span) {
		if visited[modKey] {
			return
		}
		if visiting[modKey] {
			bag.Error("cyclic_import", importSpan, fmt.Sprintf("circular module import detected involving `%s`", modKey))
			return
		}
		visiting[modKey] = true

		file := parser.Parse(path, src, bag)
		file.Module = modKey
		srcH := sha256.Sum256([]byte(src))
		lm := &LoadedModule{
			Key:           modKey,
			Path:          path,
			Source:        src,
			File:          file,
			SourceHash:    hex.EncodeToString(srcH[:16]),
			InterfaceHash: ComputeInterfaceHash(file),
		}
		prog.Modules[modKey] = lm
		prog.Sources[path] = src

		for _, it := range file.Items {
			u, ok := it.(*ast.UseDecl)
			if !ok {
				continue
			}
			depKey := strings.Join(u.Path, ".")
			lm.Imports = append(lm.Imports, depKey)

			// Check stdlib provider first
			if strings.HasPrefix(depKey, "std.") && stdProvider != nil {
				if stdSrc, ok := stdProvider(depKey); ok {
					load(depKey, depKey+".ichor", stdSrc, u.Span)
					continue
				}
			}

			// Resolve local file relative to entry dir or root/src
			depPath, ok := resolveLocalModule(rootDir, filepath.Dir(path), u.Path, manifest)
			if !ok {
				if !strings.HasPrefix(depKey, "std.") {
					bag.Error("module_not_found", u.Span, fmt.Sprintf("cannot locate module `%s`", depKey))
				}
				continue
			}
			data, err := os.ReadFile(depPath)
			if err != nil {
				bag.Error("module_read_error", u.Span, fmt.Sprintf("cannot read module `%s`: %v", depPath, err))
				continue
			}
			load(depKey, depPath, string(data), u.Span)
		}

		visiting[modKey] = false
		visited[modKey] = true
		prog.Order = append(prog.Order, modKey)
	}

	// Always preload std.prelude if available
	if stdProvider != nil {
		if preludeSrc, ok := stdProvider("std.prelude"); ok {
			load("std.prelude", "std.prelude.ichor", preludeSrc, diag.Span{})
		}
		if effSrc, ok := stdProvider("std.effects"); ok {
			load("std.effects", "std.effects.ichor", effSrc, diag.Span{})
		}
	}

	load("main", entryPath, entrySrc, diag.Span{})
	return prog
}

func resolveLocalModule(rootDir, curDir string, pathSegs []string, m *Manifest) (string, bool) {
	if len(pathSegs) == 0 {
		return "", false
	}
	// Check manifest dependency alias
	if m != nil {
		if depRoot, ok := m.Deps[pathSegs[0]]; ok {
			base := depRoot
			if !filepath.IsAbs(base) {
				base = filepath.Join(rootDir, base)
			}
			rest := pathSegs[1:]
			if len(rest) == 0 {
				cand := filepath.Join(base, "src", "lib.ichor")
				if _, err := os.Stat(cand); err == nil {
					return cand, true
				}
			} else {
				cand := filepath.Join(append([]string{base, "src"}, rest...)...) + ".ichor"
				if _, err := os.Stat(cand); err == nil {
					return cand, true
				}
			}
		}
	}

	rel := filepath.Join(pathSegs...)
	candidates := []string{
		filepath.Join(curDir, rel+".ichor"),
		filepath.Join(curDir, rel, "mod.ichor"),
		filepath.Join(rootDir, rel+".ichor"),
		filepath.Join(rootDir, "src", rel+".ichor"),
		filepath.Join(rootDir, "src", rel, "mod.ichor"),
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c, true
		}
	}
	return "", false
}

// CacheKey combines all transitive dependency interface hashes with the module's source hash.
func (p *Program) ModuleCacheKey(modKey string) string {
	lm, ok := p.Modules[modKey]
	if !ok {
		return ""
	}
	deps := append([]string(nil), lm.Imports...)
	sort.Strings(deps)
	var sb strings.Builder
	sb.WriteString(lm.SourceHash)
	for _, d := range deps {
		if dm, ok := p.Modules[d]; ok {
			sb.WriteByte(':')
			sb.WriteString(d)
			sb.WriteByte('=')
			sb.WriteString(dm.InterfaceHash)
		}
	}
	h := sha256.Sum256([]byte(sb.String()))
	return hex.EncodeToString(h[:16])
}
