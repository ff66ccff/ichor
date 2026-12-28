package tooling

import (
	"fmt"
	"ichor/internal/ast"
	"ichor/internal/diag"
	"ichor/internal/lexer"
	"ichor/internal/parser"
	"strings"
)

// FormatSource parses `src` into a real AST and pretty-prints canonical Ichor source code
// with proper 4-space indentation, normalized spacing, and preserved doc/line comments.
func FormatSource(path, src string) (string, error) {
	bag := &diag.Bag{}
	file := parser.Parse(path, src, bag)
	if bag.HasErrors() {
		return "", fmt.Errorf("cannot format file with syntax errors:\n%s", bag.Render(map[string]string{path: src}, false, false))
	}
	f := &formatter{src: src, comments: file.Comments}
	f.formatFile(file)
	return strings.TrimRight(f.sb.String(), "\n") + "\n", nil
}

type formatter struct {
	sb         strings.Builder
	src        string
	comments   []lexer.Comment
	commentIdx int
	indent     int
}

func (f *formatter) pad() {
	for i := 0; i < f.indent; i++ {
		f.sb.WriteString("    ")
	}
}

func (f *formatter) formatFile(file *ast.File) {
	cidx := 0
	emitCommentsBefore := func(offset int) {
		for cidx < len(file.Comments) && file.Comments[cidx].Span.Start < offset {
			f.sb.WriteString(strings.TrimSpace(file.Comments[cidx].Text))
			f.sb.WriteByte('\n')
			cidx++
		}
	}

	for i, it := range file.Items {
		emitCommentsBefore(it.GetSpan().Start)
		if i > 0 {
			_, prevUse := file.Items[i-1].(*ast.UseDecl)
			_, curUse := it.(*ast.UseDecl)
			if !(prevUse && curUse) {
				f.sb.WriteByte('\n')
			}
		}
		f.formatItem(it)
		f.sb.WriteByte('\n')
	}
	for cidx < len(file.Comments) {
		f.sb.WriteString(strings.TrimSpace(file.Comments[cidx].Text))
		f.sb.WriteByte('\n')
		cidx++
	}
}

func (f *formatter) formatVis(v ast.Visibility) {
	switch v {
	case ast.VisPub:
		f.sb.WriteString("pub ")
	case ast.VisPubRead:
		f.sb.WriteString("pub(read) ")
	}
}

func (f *formatter) formatItem(it ast.Item) {
	f.pad()
	switch d := it.(type) {
	case *ast.UseDecl:
		f.sb.WriteString("use ")
		f.sb.WriteString(strings.Join(d.Path, "."))
		if d.Glob {
			f.sb.WriteString(".*")
		} else if len(d.Items) > 0 {
			f.sb.WriteString(".{")
			for i, sp := range d.Items {
				if i > 0 {
					f.sb.WriteString(", ")
				}
				f.sb.WriteString(sp.Name)
				if sp.Alias != "" {
					f.sb.WriteString(" as " + sp.Alias)
				}
			}
			f.sb.WriteByte('}')
		} else if d.Alias != "" {
			f.sb.WriteString(" as " + d.Alias)
		}

	case *ast.ConstDecl:
		f.formatVis(d.Vis)
		f.sb.WriteString("const " + d.Name)
		if d.Type != nil {
			f.sb.WriteString(": " + formatType(d.Type))
		}
		f.sb.WriteString(" = " + f.formatExpr(d.Value))

	case *ast.StaticDecl:
		f.formatVis(d.Vis)
		f.sb.WriteString("static ")
		if d.IsMut {
			f.sb.WriteString("mut ")
		}
		f.sb.WriteString(d.Name)
		if d.Type != nil {
			f.sb.WriteString(": " + formatType(d.Type))
		}
		f.sb.WriteString(" = " + f.formatExpr(d.Value))

	case *ast.TypeAliasDecl:
		f.formatVis(d.Vis)
		f.sb.WriteString("type " + d.Name + formatGenerics(d.Generics) + " = " + formatType(d.Target))
		if d.Predicate != nil {
			f.sb.WriteString(" where " + f.formatExpr(d.Predicate))
		}

	case *ast.StructDecl:
		for _, a := range d.Attrs {
			f.formatAttr(a)
		}
		f.formatVis(d.Vis)
		if d.Tier == ast.TierCopy {
			f.sb.WriteString("copy ")
		} else if d.Tier == ast.TierMust {
			f.sb.WriteString("must ")
		}
		f.sb.WriteString("struct " + d.Name + formatGenerics(d.Generics) + " {\n")
		f.indent++
		for _, fl := range d.Fields {
			f.pad()
			f.formatVis(fl.Vis)
			f.sb.WriteString(fl.Name + ": " + formatType(fl.Type))
			if fl.Default != nil {
				f.sb.WriteString(" = " + f.formatExpr(fl.Default))
			}
			f.sb.WriteString(",\n")
		}
		f.indent--
		f.pad()
		f.sb.WriteByte('}')

	case *ast.EnumDecl:
		for _, a := range d.Attrs {
			f.formatAttr(a)
		}
		f.formatVis(d.Vis)
		if d.Tier == ast.TierCopy {
			f.sb.WriteString("copy ")
		} else if d.Tier == ast.TierMust {
			f.sb.WriteString("must ")
		}
		f.sb.WriteString("enum " + d.Name + formatGenerics(d.Generics) + " {\n")
		f.indent++
		for _, v := range d.Variants {
			f.pad()
			f.sb.WriteString(v.Name)
			if len(v.Fields) > 0 {
				if v.Named {
					f.sb.WriteString(" { ")
					for i, fl := range v.Fields {
						if i > 0 {
							f.sb.WriteString(", ")
						}
						f.sb.WriteString(fl.Name + ": " + formatType(fl.Type))
					}
					f.sb.WriteString(" }")
				} else {
					f.sb.WriteByte('(')
					for i, fl := range v.Fields {
						if i > 0 {
							f.sb.WriteString(", ")
						}
						f.sb.WriteString(formatType(fl.Type))
					}
					f.sb.WriteByte(')')
				}
			}
			f.sb.WriteString(",\n")
		}
		f.indent--
		f.pad()
		f.sb.WriteByte('}')

	case *ast.TraitDecl:
		f.formatVis(d.Vis)
		f.sb.WriteString("trait " + d.Name + formatGenerics(d.Generics) + " {\n")
		f.indent++
		for _, m := range d.Methods {
			f.formatItem(m)
			f.sb.WriteByte('\n')
		}
		f.indent--
		f.pad()
		f.sb.WriteByte('}')

	case *ast.ImplDecl:
		f.sb.WriteString("impl" + formatGenerics(d.Generics) + " ")
		if d.Trait != nil {
			f.sb.WriteString(formatType(d.Trait) + " for ")
		}
		f.sb.WriteString(formatType(d.Target) + " {\n")
		f.indent++
		for i, m := range d.Methods {
			if i > 0 {
				f.sb.WriteByte('\n')
			}
			f.formatItem(m)
			f.sb.WriteByte('\n')
		}
		f.indent--
		f.pad()
		f.sb.WriteByte('}')

	case *ast.EffectDecl:
		f.formatVis(d.Vis)
		f.sb.WriteString("effect " + d.Name + formatGenerics(d.Generics) + " {\n")
		f.indent++
		for _, op := range d.Ops {
			f.pad()
			f.sb.WriteString(op.Discipline.String() + " fn " + op.Name + "(" + formatParams(op.Params) + ")")
			if op.RetType != nil {
				f.sb.WriteString(" -> " + formatType(op.RetType))
			}
			f.sb.WriteByte('\n')
		}
		f.indent--
		f.pad()
		f.sb.WriteByte('}')

	case *ast.FnDecl:
		for _, a := range d.Attrs {
			f.formatAttr(a)
		}
		f.formatVis(d.Vis)
		if d.IsMust {
			f.sb.WriteString("must ")
		}
		if d.IsComptime {
			f.sb.WriteString("comptime ")
		}
		f.sb.WriteString("fn " + d.Name + formatGenerics(d.Generics) + "(" + formatParams(d.Params) + ")")
		if d.RetType != nil {
			f.sb.WriteString(" -> " + formatType(d.RetType))
		}
		if len(d.Effects) > 0 {
			effs := make([]string, len(d.Effects))
			for i, ef := range d.Effects {
				effs[i] = strings.Join(ef.Path, ".")
			}
			f.sb.WriteString(" with " + strings.Join(effs, " + "))
		}
		if len(d.Throws) > 0 {
			ths := make([]string, len(d.Throws))
			for i, th := range d.Throws {
				ths[i] = formatType(th)
			}
			f.sb.WriteString(" throws " + strings.Join(ths, " | "))
		}
		for _, ct := range d.Contracts {
			f.sb.WriteByte('\n')
			f.indent++
			f.pad()
			if ct.IsEnsures {
				f.sb.WriteString("ensures ")
				if ct.RetBinder != "" {
					f.sb.WriteString(ct.RetBinder + " => ")
				}
			} else {
				f.sb.WriteString("requires ")
			}
			f.sb.WriteString(f.formatExpr(ct.Cond))
			f.indent--
		}
		if d.ExprBody != nil {
			f.sb.WriteString(" = " + f.formatExpr(d.ExprBody))
		} else if d.Body != nil {
			f.sb.WriteByte(' ')
			f.formatBlock(d.Body)
		}

	case *ast.TestDecl:
		f.sb.WriteString(fmt.Sprintf("test %q ", d.Name))
		f.formatBlock(d.Body)

	case *ast.PropertyDecl:
		f.sb.WriteString(fmt.Sprintf("property %q(%s) ", d.Name, formatParams(d.Params)))
		f.formatBlock(d.Body)
	}
}

func (f *formatter) formatAttr(a ast.Attribute) {
	f.sb.WriteString("@" + a.Name)
	if len(a.Args) > 0 {
		f.sb.WriteString("(" + strings.Join(a.Args, ", ") + ")")
	}
	f.sb.WriteByte('\n')
	f.pad()
}

func (f *formatter) formatBlock(b *ast.BlockExpr) {
	if len(b.Stmts) == 0 && b.Tail == nil {
		f.sb.WriteString("{}")
		return
	}
	f.sb.WriteString("{\n")
	f.indent++
	for _, s := range b.Stmts {
		f.pad()
		f.formatStmt(s)
		f.sb.WriteByte('\n')
	}
	if b.Tail != nil {
		f.pad()
		f.sb.WriteString(f.formatExpr(b.Tail))
		f.sb.WriteByte('\n')
	}
	f.indent--
	f.pad()
	f.sb.WriteByte('}')
}

func (f *formatter) formatStmt(s ast.Stmt) {
	switch x := s.(type) {
	case *ast.LetStmt:
		if x.IsUse {
			f.sb.WriteString("use ")
			if x.IsVar {
				f.sb.WriteString("mut ")
			}
		} else if x.IsVar {
			f.sb.WriteString("var ")
		} else {
			f.sb.WriteString("let ")
		}
		if x.IsRef {
			f.sb.WriteByte('&')
		}
		f.sb.WriteString(formatPat(x.Pat))
		if x.Type != nil {
			f.sb.WriteString(": " + formatType(x.Type))
		}
		if x.Value != nil {
			f.sb.WriteString(" = " + f.formatExpr(x.Value))
		}
	case *ast.ExprStmt:
		f.sb.WriteString(f.formatExpr(x.Expr))
	case *ast.DeferStmt:
		if x.IsErrDefer {
			f.sb.WriteString("errdefer " + f.formatExpr(x.Expr))
		} else {
			f.sb.WriteString("defer " + f.formatExpr(x.Expr))
		}
	case *ast.CheckStmt:
		f.sb.WriteString("check " + f.formatExpr(x.Cond) + " else " + f.formatExpr(x.Else))
	case *ast.AssertStmt:
		f.sb.WriteString("assert " + f.formatExpr(x.Cond))
		if x.Msg != nil {
			f.sb.WriteString(", " + f.formatExpr(x.Msg))
		}
	}
}

func (f *formatter) formatExpr(e ast.Expr) string {
	if e == nil {
		return ""
	}
	switch x := e.(type) {
	case *ast.IntLitExpr:
		return x.Raw
	case *ast.FloatLitExpr:
		return x.Raw
	case *ast.DurationLitExpr:
		return x.Raw + "." + x.Unit
	case *ast.BoolLitExpr:
		if x.Value {
			return "true"
		}
		return "false"
	case *ast.StrLitExpr:
		if x.Raw {
			return fmt.Sprintf(`r"%s"`, x.Value)
		}
		return fmt.Sprintf("%q", x.Value)
	case *ast.TagStrExpr:
		return fmt.Sprintf(`%s"%s"`, x.Tag, x.Value)
	case *ast.IdentExpr:
		return x.Name
	case *ast.LeadingDotExpr:
		if x.Call {
			return "." + x.Name + "(" + f.formatCallArgs(x.Args) + ")"
		}
		return "." + x.Name
	case *ast.UnaryExpr:
		op := x.Op.String()
		if op == "mut" || op == "take" {
			return op + " " + f.formatExpr(x.Expr)
		}
		return op + f.formatExpr(x.Expr)
	case *ast.BinaryExpr:
		return fmt.Sprintf("%s %s %s", f.formatExpr(x.Left), x.Op.String(), f.formatExpr(x.Right))
	case *ast.AssignExpr:
		return fmt.Sprintf("%s %s %s", f.formatExpr(x.Target), x.Op.String(), f.formatExpr(x.Value))
	case *ast.CallExpr:
		return fmt.Sprintf("%s(%s)", f.formatExpr(x.Callee), f.formatCallArgs(x.Args))
	case *ast.MethodCallExpr:
		return fmt.Sprintf("%s.%s(%s)", f.formatExpr(x.Receiver), x.Method, f.formatCallArgs(x.Args))
	case *ast.FieldAccessExpr:
		return fmt.Sprintf("%s.%s", f.formatExpr(x.Object), x.Field)
	case *ast.IndexExpr:
		return fmt.Sprintf("%s[%s]", f.formatExpr(x.Object), f.formatExpr(x.Index))
	case *ast.ReturnExpr:
		if x.Value != nil {
			return "return " + f.formatExpr(x.Value)
		}
		return "return"
	case *ast.BecomeExpr:
		return "become " + f.formatExpr(x.Call)
	case *ast.ThrowExpr:
		return "throw " + f.formatExpr(x.Value)
	case *ast.TryExpr:
		if x.Question {
			return f.formatExpr(x.Expr) + "?"
		}
		return "try " + f.formatExpr(x.Expr)
	case *ast.ResumeExpr:
		if x.Value != nil {
			return "resume(" + f.formatExpr(x.Value) + ")"
		}
		return "resume()"
	case *ast.IfExpr:
		var sub formatter
		sub.indent = f.indent
		sub.sb.WriteString("if " + f.formatExpr(x.Cond) + " ")
		sub.formatBlock(x.Then)
		if x.Else != nil {
			sub.sb.WriteString(" else ")
			if eb, ok := x.Else.(*ast.BlockExpr); ok {
				sub.formatBlock(eb)
			} else {
				sub.sb.WriteString(f.formatExpr(x.Else))
			}
		}
		return sub.sb.String()
	case *ast.WhileExpr:
		var sub formatter
		sub.indent = f.indent
		sub.sb.WriteString("while " + f.formatExpr(x.Cond) + " ")
		sub.formatBlock(x.Body)
		return sub.sb.String()
	case *ast.ForExpr:
		var sub formatter
		sub.indent = f.indent
		sub.sb.WriteString("for " + x.Var + " in " + f.formatExpr(x.Iter) + " ")
		sub.formatBlock(x.Body)
		return sub.sb.String()
	case *ast.BlockExpr:
		var sub formatter
		sub.indent = f.indent
		sub.formatBlock(x)
		return sub.sb.String()
	case *ast.StructLitExpr:
		fields := make([]string, len(x.Fields))
		for i, fl := range x.Fields {
			fields[i] = fmt.Sprintf("%s: %s", fl.Name, f.formatExpr(fl.Value))
		}
		return fmt.Sprintf("%s { %s }", strings.Join(x.TypePath, "."), strings.Join(fields, ", "))
	case *ast.ArrayLitExpr:
		els := make([]string, len(x.Elems))
		for i, el := range x.Elems {
			els[i] = f.formatExpr(el)
		}
		return "[" + strings.Join(els, ", ") + "]"
	case *ast.TupleLitExpr:
		els := make([]string, len(x.Elems))
		for i, el := range x.Elems {
			els[i] = f.formatExpr(el)
		}
		return "(" + strings.Join(els, ", ") + ")"
	}
	return ""
}

func (f *formatter) formatCallArgs(args []ast.CallArg) string {
	parts := make([]string, len(args))
	for i, a := range args {
		s := f.formatExpr(a.Val)
		if a.Mode == ast.ModeMut {
			s = "mut " + s
		} else if a.Mode == ast.ModeTake {
			s = "take " + s
		}
		if a.Name != "" {
			s = a.Name + ": " + s
		}
		parts[i] = s
	}
	return strings.Join(parts, ", ")
}

func formatGenerics(gs []ast.GenericParam) string {
	if len(gs) == 0 {
		return ""
	}
	parts := make([]string, len(gs))
	for i, g := range gs {
		s := g.Name
		if g.IsEffect {
			s = "effect " + s
		} else if g.IsOrigin {
			s = "origin " + s
		}
		if len(g.Bounds) > 0 {
			bs := make([]string, len(g.Bounds))
			for j, b := range g.Bounds {
				bs[j] = formatType(b)
			}
			s += ": " + strings.Join(bs, " + ")
		}
		parts[i] = s
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func formatParams(ps []ast.Param) string {
	parts := make([]string, len(ps))
	for i, pr := range ps {
		s := ""
		if pr.Mode == ast.ModeMut {
			s += "mut "
		} else if pr.Mode == ast.ModeTake {
			s += "take "
		}
		s += pr.Name
		if len(pr.Projections) > 0 {
			pjs := make([]string, len(pr.Projections))
			for j, pj := range pr.Projections {
				if pj.Mut {
					pjs[j] = "mut " + pj.Name
				} else {
					pjs[j] = pj.Name
				}
			}
			s += ".{" + strings.Join(pjs, ", ") + "}"
		}
		if pr.Type != nil {
			s += ": " + formatType(pr.Type)
		}
		parts[i] = s
	}
	return strings.Join(parts, ", ")
}

func formatType(t ast.TypeExpr) string {
	if t == nil {
		return "()"
	}
	switch x := t.(type) {
	case *ast.NamedType:
		s := strings.Join(x.Path, ".")
		if len(x.TypeArgs) > 0 {
			as := make([]string, len(x.TypeArgs))
			for i, a := range x.TypeArgs {
				as[i] = formatType(a)
			}
			s += "[" + strings.Join(as, ", ") + "]"
		}
		if len(x.Provenance) > 0 {
			s += " of(" + strings.Join(x.Provenance, ", ") + ")"
		}
		return s
	case *ast.RefType:
		m := "ref "
		if x.Mut {
			m = "ref mut "
		}
		s := m + formatType(x.Inner)
		if len(x.Provenance) > 0 {
			s += " of(" + strings.Join(x.Provenance, ", ") + ")"
		}
		return s
	case *ast.SliceType:
		if x.Mut {
			return "mut [" + formatType(x.Elem) + "]"
		}
		return "[" + formatType(x.Elem) + "]"
	case *ast.DynType:
		return "dyn " + formatType(x.Trait)
	case *ast.TupleType:
		es := make([]string, len(x.Elems))
		for i, e := range x.Elems {
			es[i] = formatType(e)
		}
		return "(" + strings.Join(es, ", ") + ")"
	case *ast.UnionType:
		ms := make([]string, len(x.Members))
		for i, m := range x.Members {
			ms[i] = formatType(m)
		}
		return strings.Join(ms, " | ")
	default:
		return "_"
	}
}

func formatPat(p ast.Pattern) string {
	switch x := p.(type) {
	case *ast.WildcardPat:
		return "_"
	case *ast.IdentPat:
		if x.Mut {
			return "mut " + x.Name
		}
		return x.Name
	case *ast.TuplePat:
		es := make([]string, len(x.Elems))
		for i, e := range x.Elems {
			es[i] = formatPat(e)
		}
		return "(" + strings.Join(es, ", ") + ")"
	default:
		return "_"
	}
}
