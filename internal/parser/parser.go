package parser

import (
	"fmt"
	"ichor/internal/ast"
	"ichor/internal/diag"
	"ichor/internal/lexer"
	"strconv"
	"strings"
)

// Parser parses Ichor token streams into typed ASTs with error recovery.
type Parser struct {
	file   string
	tokens []lexer.Token
	pos    int
	bag    *diag.Bag
	// noStructLit disables `{ ... }` struct literal parsing in condition positions (if/while/for/match)
	noStructLit bool
}

func Parse(file, src string, bag *diag.Bag) *ast.File {
	lex := lexer.New(file, src, bag)
	toks := lex.LexAll()
	p := &Parser{
		file:   file,
		tokens: toks,
		bag:    bag,
	}
	f := p.parseFile()
	f.Comments = lex.Comments
	return f
}

func (p *Parser) peek(offset int) lexer.Token {
	idx := p.pos + offset
	if idx < 0 {
		idx = 0
	}
	if idx >= len(p.tokens) {
		return p.tokens[len(p.tokens)-1]
	}
	return p.tokens[idx]
}

func (p *Parser) cur() lexer.Token {
	return p.peek(0)
}

func (p *Parser) advance() lexer.Token {
	tok := p.cur()
	if p.pos < len(p.tokens)-1 {
		p.pos++
	}
	return tok
}

func (p *Parser) check(k lexer.Kind) bool {
	return p.cur().Kind == k
}

func (p *Parser) match(k lexer.Kind) bool {
	if p.cur().Kind == k {
		p.advance()
		return true
	}
	return false
}

func (p *Parser) expect(k lexer.Kind) lexer.Token {
	tok := p.cur()
	if tok.Kind == k {
		return p.advance()
	}
	p.bag.Error("unexpected_token", tok.Span, fmt.Sprintf("expected `%s`, found `%s`", k.String(), tok.Kind.String()))
	return tok
}

func (p *Parser) expectIdent() lexer.Token {
	tok := p.cur()
	if tok.Kind == lexer.Ident || tok.Kind == lexer.KwSelf || tok.Kind == lexer.KwSelfType ||
		tok.Kind == lexer.KwOf || tok.Kind == lexer.KwOrigin || tok.Kind == lexer.KwCopy ||
		tok.Kind == lexer.KwMust || tok.Kind == lexer.KwSync || tok.Kind == lexer.KwAbort ||
		tok.Kind == lexer.KwCtl || tok.Kind == lexer.KwHtml || tok.Kind == lexer.KwUi ||
		tok.Kind == lexer.KwOnce || tok.Kind == lexer.KwOwn || tok.Kind == lexer.KwTest ||
		tok.Kind == lexer.KwProperty || tok.Kind == lexer.KwHandler || tok.Kind == lexer.KwHandle ||
		tok.Kind == lexer.KwResume {
		return p.advance()
	}
	p.bag.Error("expected_ident", tok.Span, fmt.Sprintf("expected identifier, found `%s`", tok.Kind.String()))
	return tok
}

func (p *Parser) syncTopLevel() {
	for !p.check(lexer.EOF) {
		switch p.cur().Kind {
		case lexer.KwFn, lexer.KwPub, lexer.KwStruct, lexer.KwEnum, lexer.KwTrait,
			lexer.KwImpl, lexer.KwEffect, lexer.KwHandler, lexer.KwUse, lexer.KwType,
			lexer.KwConst, lexer.KwStatic, lexer.KwTest, lexer.KwProperty, lexer.KwExtern:
			return
		}
		p.advance()
	}
}

func (p *Parser) parseFile() *ast.File {
	start := p.cur().Span
	f := &ast.File{Path: p.file}
	for !p.check(lexer.EOF) {
		if p.match(lexer.Semi) {
			continue
		}
		item := p.parseItem()
		if item != nil {
			f.Items = append(f.Items, item)
		} else {
			p.syncTopLevel()
		}
	}
	f.Span = start.Merge(p.cur().Span)
	return f
}

func (p *Parser) parseAttributes() []ast.Attribute {
	var attrs []ast.Attribute
	for p.check(lexer.At) {
		start := p.advance().Span
		name := p.expectIdent().Text
		var args []string
		end := p.peek(-1).Span
		if p.match(lexer.LParen) {
			for !p.check(lexer.RParen) && !p.check(lexer.EOF) {
				var sb strings.Builder
				depth := 0
				for !p.check(lexer.EOF) {
					if depth == 0 && (p.check(lexer.Comma) || p.check(lexer.RParen)) {
						break
					}
					tok := p.advance()
					if tok.Kind == lexer.LParen || tok.Kind == lexer.LBracket || tok.Kind == lexer.LBrace {
						depth++
					} else if tok.Kind == lexer.RParen || tok.Kind == lexer.RBracket || tok.Kind == lexer.RBrace {
						depth--
					}
					sb.WriteString(tok.Text)
				}
				args = append(args, sb.String())
				if !p.match(lexer.Comma) {
					break
				}
			}
			end = p.expect(lexer.RParen).Span
		}
		attrs = append(attrs, ast.Attribute{Name: name, Args: args, Span: start.Merge(end)})
	}
	return attrs
}

func (p *Parser) parseVisibility() ast.Visibility {
	if !p.match(lexer.KwPub) {
		return ast.VisPrivate
	}
	if p.match(lexer.LParen) {
		tok := p.expectIdent()
		p.expect(lexer.RParen)
		if tok.Text == "read" {
			return ast.VisPubRead
		}
	}
	return ast.VisPub
}

func (p *Parser) parseItem() ast.Item {
	attrs := p.parseAttributes()
	if p.check(lexer.KwUse) {
		return p.parseUseDecl()
	}
	if p.check(lexer.KwTest) {
		return p.parseTestDecl()
	}
	if p.check(lexer.KwProperty) {
		return p.parsePropertyDecl()
	}
	if p.check(lexer.KwImpl) {
		return p.parseImplDecl()
	}
	if p.check(lexer.KwExtern) {
		return p.parseExternDecl()
	}

	vis := p.parseVisibility()
	switch p.cur().Kind {
	case lexer.KwFn:
		return p.parseFnDecl(attrs, vis, false, false)
	case lexer.KwMust:
		p.advance()
		if p.check(lexer.KwFn) {
			return p.parseFnDecl(attrs, vis, true, false)
		}
		if p.check(lexer.KwStruct) {
			return p.parseStructDecl(attrs, vis, ast.TierMust)
		}
		if p.check(lexer.KwEnum) {
			return p.parseEnumDecl(attrs, vis, ast.TierMust)
		}
		p.bag.Error("unexpected_token", p.cur().Span, "expected `fn`, `struct`, or `enum` after `must`")
		return nil
	case lexer.KwComptime:
		p.advance()
		if p.check(lexer.KwFn) {
			return p.parseFnDecl(attrs, vis, false, true)
		}
		p.bag.Error("unexpected_token", p.cur().Span, "expected `fn` after `comptime` at top level")
		return nil
	case lexer.KwCopy:
		p.advance()
		if p.check(lexer.KwStruct) {
			return p.parseStructDecl(attrs, vis, ast.TierCopy)
		}
		if p.check(lexer.KwEnum) {
			return p.parseEnumDecl(attrs, vis, ast.TierCopy)
		}
		p.bag.Error("unexpected_token", p.cur().Span, "expected `struct` or `enum` after `copy`")
		return nil
	case lexer.KwStruct:
		return p.parseStructDecl(attrs, vis, ast.TierAffine)
	case lexer.KwEnum:
		return p.parseEnumDecl(attrs, vis, ast.TierAffine)
	case lexer.KwType:
		return p.parseTypeAliasDecl(vis)
	case lexer.KwTrait:
		return p.parseTraitDecl(vis)
	case lexer.KwEffect:
		return p.parseEffectDecl(vis)
	case lexer.KwHandler:
		return p.parseHandlerDecl(vis)
	case lexer.KwConst:
		return p.parseConstDecl(vis)
	case lexer.KwStatic:
		return p.parseStaticDecl(vis)
	default:
		tok := p.cur()
		p.bag.Error("unexpected_item", tok.Span, fmt.Sprintf("unexpected token `%s` at top level", tok.Kind.String()))
		p.advance()
		return nil
	}
}

func (p *Parser) parseUseDecl() *ast.UseDecl {
	start := p.expect(lexer.KwUse).Span
	u := &ast.UseDecl{}
	u.Path = append(u.Path, p.expectIdent().Text)
	for p.match(lexer.Dot) {
		if p.match(lexer.Star) {
			u.Glob = true
			break
		}
		if p.match(lexer.LBrace) {
			for !p.check(lexer.RBrace) && !p.check(lexer.EOF) {
				sp := p.cur().Span
				name := p.expectIdent().Text
				alias := ""
				if p.match(lexer.KwAs) {
					alias = p.expectIdent().Text
				}
				u.Items = append(u.Items, ast.UseSpec{Name: name, Alias: alias, Span: sp.Merge(p.peek(-1).Span)})
				if !p.match(lexer.Comma) {
					break
				}
			}
			p.expect(lexer.RBrace)
			break
		}
		u.Path = append(u.Path, p.expectIdent().Text)
	}
	if p.match(lexer.KwAs) {
		u.Alias = p.expectIdent().Text
	}
	p.match(lexer.Semi)
	u.Span = start.Merge(p.peek(-1).Span)
	return u
}

func (p *Parser) parseGenericParams() []ast.GenericParam {
	if !p.match(lexer.LBracket) {
		return nil
	}
	var params []ast.GenericParam
	for !p.check(lexer.RBracket) && !p.check(lexer.EOF) {
		sp := p.cur().Span
		gp := ast.GenericParam{}
		if p.match(lexer.KwEffect) {
			gp.IsEffect = true
		} else if p.match(lexer.KwOrigin) {
			gp.IsOrigin = true
		}
		gp.Name = p.expectIdent().Text
		if p.match(lexer.Colon) {
			gp.Bounds = append(gp.Bounds, p.parseType())
			for p.match(lexer.Plus) {
				gp.Bounds = append(gp.Bounds, p.parseType())
			}
		}
		gp.Span = sp.Merge(p.peek(-1).Span)
		params = append(params, gp)
		if !p.match(lexer.Comma) {
			break
		}
	}
	p.expect(lexer.RBracket)
	return params
}

func (p *Parser) parseFieldProjections() []ast.FieldProjection {
	p.expect(lexer.LBrace)
	var projs []ast.FieldProjection
	for !p.check(lexer.RBrace) && !p.check(lexer.EOF) {
		sp := p.cur().Span
		isMut := p.match(lexer.KwMut)
		name := p.expectIdent().Text
		projs = append(projs, ast.FieldProjection{Name: name, Mut: isMut, Span: sp.Merge(p.peek(-1).Span)})
		if !p.match(lexer.Comma) {
			break
		}
	}
	p.expect(lexer.RBrace)
	return projs
}

func (p *Parser) parseParams() []ast.Param {
	p.expect(lexer.LParen)
	var params []ast.Param
	for !p.check(lexer.RParen) && !p.check(lexer.EOF) {
		sp := p.cur().Span
		mode := ast.ModeRead
		if p.match(lexer.KwMut) {
			mode = ast.ModeMut
		} else if p.match(lexer.KwTake) {
			mode = ast.ModeTake
		}
		var pr ast.Param
		pr.Mode = mode
		if p.check(lexer.KwSelf) {
			p.advance()
			pr.Name = "self"
			pr.IsSelf = true
			if p.match(lexer.Dot) {
				pr.Projections = p.parseFieldProjections()
				// If `mut self.{score}` was written, mark projections as mut too
				if mode == ast.ModeMut {
					for i := range pr.Projections {
						pr.Projections[i].Mut = true
					}
				}
			}
			if p.match(lexer.Colon) {
				pr.Type = p.parseType()
			}
		} else {
			pr.Name = p.expectIdent().Text
			if p.match(lexer.Dot) {
				pr.Projections = p.parseFieldProjections()
				if mode == ast.ModeMut {
					for i := range pr.Projections {
						pr.Projections[i].Mut = true
					}
				}
			}
			if p.match(lexer.Colon) {
				pr.Type = p.parseType()
			}
		}
		pr.Span = sp.Merge(p.peek(-1).Span)
		params = append(params, pr)
		if !p.match(lexer.Comma) {
			break
		}
	}
	p.expect(lexer.RParen)
	return params
}

func (p *Parser) parseEffectList() []ast.EffectRef {
	var effs []ast.EffectRef
	for {
		sp := p.cur().Span
		if p.check(lexer.LBrace) {
			// Empty `with {}` means explicitly pure
			p.advance()
			p.expect(lexer.RBrace)
			break
		}
		ref := ast.EffectRef{}
		ref.Path = append(ref.Path, p.expectIdent().Text)
		for p.match(lexer.Dot) {
			ref.Path = append(ref.Path, p.expectIdent().Text)
		}
		if p.match(lexer.LBracket) {
			for !p.check(lexer.RBracket) && !p.check(lexer.EOF) {
				ref.TypeArgs = append(ref.TypeArgs, p.parseType())
				if !p.match(lexer.Comma) {
					break
				}
			}
			p.expect(lexer.RBracket)
		}
		ref.Span = sp.Merge(p.peek(-1).Span)
		effs = append(effs, ref)
		if !p.match(lexer.Plus) {
			break
		}
	}
	return effs
}

func (p *Parser) parseContracts() []ast.Contract {
	var contracts []ast.Contract
	saved := p.noStructLit
	p.noStructLit = true
	defer func() { p.noStructLit = saved }()
	for p.check(lexer.KwRequires) || p.check(lexer.KwEnsures) {
		sp := p.cur().Span
		isEns := p.cur().Kind == lexer.KwEnsures
		p.advance()
		binder := ""
		if isEns && p.check(lexer.Ident) && p.peek(1).Kind == lexer.FatArrow {
			binder = p.advance().Text
			p.advance() // =>
		}
		cond := p.parseExpr()
		contracts = append(contracts, ast.Contract{
			IsEnsures: isEns,
			RetBinder: binder,
			Cond:      cond,
			Span:      sp.Merge(cond.GetSpan()),
		})
		p.match(lexer.Comma)
	}
	return contracts
}

func (p *Parser) parseFnDecl(attrs []ast.Attribute, vis ast.Visibility, isMust, isComptime bool) *ast.FnDecl {
	start := p.expect(lexer.KwFn).Span
	fn := &ast.FnDecl{
		Attrs:      attrs,
		Vis:        vis,
		IsMust:     isMust,
		IsComptime: isComptime,
		Name:       p.expectIdent().Text,
		Generics:   p.parseGenericParams(),
		Params:     p.parseParams(),
	}
	if p.match(lexer.Arrow) {
		fn.RetType = p.parseType()
	}
	// `with ...` and `throws ...` in either order
	for p.check(lexer.KwWith) || p.check(lexer.KwThrows) {
		if p.match(lexer.KwWith) {
			fn.Effects = append(fn.Effects, p.parseEffectList()...)
		}
		if p.match(lexer.KwThrows) {
			fn.Throws = append(fn.Throws, p.parseSingleType())
			for p.match(lexer.Pipe) {
				fn.Throws = append(fn.Throws, p.parseSingleType())
			}
		}
	}
	fn.Contracts = p.parseContracts()
	if p.check(lexer.LBrace) {
		fn.Body = p.parseBlock()
	} else if p.match(lexer.Eq) {
		fn.ExprBody = p.parseExpr()
		p.match(lexer.Semi)
	} else {
		p.match(lexer.Semi)
	}
	fn.Span = start.Merge(p.peek(-1).Span)
	return fn
}

func (p *Parser) parseStructDecl(attrs []ast.Attribute, vis ast.Visibility, tier ast.ResourceTier) *ast.StructDecl {
	start := p.expect(lexer.KwStruct).Span
	s := &ast.StructDecl{
		Attrs:    attrs,
		Vis:      vis,
		Tier:     tier,
		Name:     p.expectIdent().Text,
		Generics: p.parseGenericParams(),
	}
	p.expect(lexer.LBrace)
	for !p.check(lexer.RBrace) && !p.check(lexer.EOF) {
		fsp := p.cur().Span
		fvis := p.parseVisibility()
		fname := p.expectIdent().Text
		p.expect(lexer.Colon)
		ft := p.parseType()
		var def ast.Expr
		if p.match(lexer.Eq) {
			def = p.parseExpr()
		}
		s.Fields = append(s.Fields, ast.StructField{
			Vis:     fvis,
			Name:    fname,
			Type:    ft,
			Default: def,
			Span:    fsp.Merge(p.peek(-1).Span),
		})
		p.match(lexer.Comma)
		p.match(lexer.Semi)
	}
	end := p.expect(lexer.RBrace).Span
	s.Span = start.Merge(end)
	return s
}

func (p *Parser) parseEnumDecl(attrs []ast.Attribute, vis ast.Visibility, tier ast.ResourceTier) *ast.EnumDecl {
	start := p.expect(lexer.KwEnum).Span
	e := &ast.EnumDecl{
		Attrs:    attrs,
		Vis:      vis,
		Tier:     tier,
		Name:     p.expectIdent().Text,
		Generics: p.parseGenericParams(),
	}
	p.expect(lexer.LBrace)
	for !p.check(lexer.RBrace) && !p.check(lexer.EOF) {
		vsp := p.cur().Span
		v := ast.EnumVariant{Name: p.expectIdent().Text}
		if p.match(lexer.LParen) {
			idx := 0
			for !p.check(lexer.RParen) && !p.check(lexer.EOF) {
				ft := p.parseType()
				v.Fields = append(v.Fields, ast.StructField{
					Name: fmt.Sprintf("_%d", idx),
					Type: ft,
					Span: ft.GetSpan(),
				})
				idx++
				if !p.match(lexer.Comma) {
					break
				}
			}
			p.expect(lexer.RParen)
		} else if p.match(lexer.LBrace) {
			v.Named = true
			for !p.check(lexer.RBrace) && !p.check(lexer.EOF) {
				fsp := p.cur().Span
				fn := p.expectIdent().Text
				p.expect(lexer.Colon)
				ft := p.parseType()
				v.Fields = append(v.Fields, ast.StructField{Name: fn, Type: ft, Span: fsp.Merge(ft.GetSpan())})
				p.match(lexer.Comma)
			}
			p.expect(lexer.RBrace)
		}
		v.Span = vsp.Merge(p.peek(-1).Span)
		e.Variants = append(e.Variants, v)
		p.match(lexer.Comma)
	}
	end := p.expect(lexer.RBrace).Span
	e.Span = start.Merge(end)
	return e
}

func (p *Parser) parseTypeAliasDecl(vis ast.Visibility) *ast.TypeAliasDecl {
	start := p.expect(lexer.KwType).Span
	d := &ast.TypeAliasDecl{
		Vis:      vis,
		Name:     p.expectIdent().Text,
		Generics: p.parseGenericParams(),
	}
	p.expect(lexer.Eq)
	d.Target = p.parseType()
	if p.match(lexer.KwWhere) {
		saved := p.noStructLit
		p.noStructLit = true
		d.Predicate = p.parseExpr()
		p.noStructLit = saved
	}
	p.match(lexer.Semi)
	d.Span = start.Merge(p.peek(-1).Span)
	return d
}

func (p *Parser) parseTraitDecl(vis ast.Visibility) *ast.TraitDecl {
	start := p.expect(lexer.KwTrait).Span
	t := &ast.TraitDecl{
		Vis:      vis,
		Name:     p.expectIdent().Text,
		Generics: p.parseGenericParams(),
	}
	if p.match(lexer.Colon) {
		t.Supers = append(t.Supers, p.parseType())
		for p.match(lexer.Plus) {
			t.Supers = append(t.Supers, p.parseType())
		}
	}
	p.expect(lexer.LBrace)
	for !p.check(lexer.RBrace) && !p.check(lexer.EOF) {
		if p.match(lexer.Semi) {
			continue
		}
		mvis := p.parseVisibility()
		isMust := p.match(lexer.KwMust)
		t.Methods = append(t.Methods, p.parseFnDecl(nil, mvis, isMust, false))
	}
	end := p.expect(lexer.RBrace).Span
	t.Span = start.Merge(end)
	return t
}

func (p *Parser) parseImplDecl() *ast.ImplDecl {
	start := p.expect(lexer.KwImpl).Span
	d := &ast.ImplDecl{
		Generics: p.parseGenericParams(),
	}
	first := p.parseType()
	if p.match(lexer.KwFor) {
		d.Trait = first
		d.Target = p.parseType()
	} else {
		d.Target = first
	}
	p.expect(lexer.LBrace)
	for !p.check(lexer.RBrace) && !p.check(lexer.EOF) {
		if p.match(lexer.Semi) {
			continue
		}
		attrs := p.parseAttributes()
		mvis := p.parseVisibility()
		isMust := p.match(lexer.KwMust)
		isComp := p.match(lexer.KwComptime)
		d.Methods = append(d.Methods, p.parseFnDecl(attrs, mvis, isMust, isComp))
	}
	end := p.expect(lexer.RBrace).Span
	d.Span = start.Merge(end)
	return d
}

func (p *Parser) parseEffectDecl(vis ast.Visibility) *ast.EffectDecl {
	start := p.expect(lexer.KwEffect).Span
	e := &ast.EffectDecl{
		Vis:      vis,
		Name:     p.expectIdent().Text,
		Generics: p.parseGenericParams(),
	}
	p.expect(lexer.LBrace)
	for !p.check(lexer.RBrace) && !p.check(lexer.EOF) {
		if p.match(lexer.Semi) {
			continue
		}
		osp := p.cur().Span
		disc := ast.EffSync
		if p.match(lexer.KwAbort) {
			disc = ast.EffAbort
		} else if p.match(lexer.KwCtl) {
			disc = ast.EffCtl
		} else {
			p.match(lexer.KwSync)
		}
		p.expect(lexer.KwFn)
		op := ast.EffectOp{
			Discipline: disc,
			Name:       p.expectIdent().Text,
			Params:     p.parseParams(),
		}
		if p.match(lexer.Arrow) {
			op.RetType = p.parseType()
		}
		op.Contracts = p.parseContracts()
		p.match(lexer.Semi)
		op.Span = osp.Merge(p.peek(-1).Span)
		e.Ops = append(e.Ops, op)
	}
	end := p.expect(lexer.RBrace).Span
	e.Span = start.Merge(end)
	return e
}

func (p *Parser) parseHandlerArms() ([]ast.HandlerArm, *ast.HandlerArm) {
	var arms []ast.HandlerArm
	var retArm *ast.HandlerArm
	p.expect(lexer.LBrace)
	for !p.check(lexer.RBrace) && !p.check(lexer.EOF) {
		if p.match(lexer.Semi) || p.match(lexer.Comma) {
			continue
		}
		sp := p.cur().Span
		if p.match(lexer.KwReturn) {
			p.expect(lexer.LParen)
			var params []string
			for !p.check(lexer.RParen) && !p.check(lexer.EOF) {
				params = append(params, p.expectIdent().Text)
				if !p.match(lexer.Comma) {
					break
				}
			}
			p.expect(lexer.RParen)
			p.expect(lexer.FatArrow)
			body := p.parseExpr()
			retArm = &ast.HandlerArm{OpName: "return", Params: params, Body: body, Span: sp.Merge(body.GetSpan())}
			p.match(lexer.Comma)
			continue
		}
		// Optional `fn` keyword in handler blocks
		p.match(lexer.KwFn)
		first := p.expectIdent().Text
		effName := ""
		opName := first
		if p.match(lexer.Dot) {
			effName = first
			opName = p.expectIdent().Text
		}
		var params []string
		if p.match(lexer.LParen) {
			for !p.check(lexer.RParen) && !p.check(lexer.EOF) {
				params = append(params, p.expectIdent().Text)
				if p.match(lexer.Colon) {
					_ = p.parseType()
				}
				if !p.match(lexer.Comma) {
					break
				}
			}
			p.expect(lexer.RParen)
		}
		var body ast.Expr
		if p.match(lexer.FatArrow) {
			body = p.parseExpr()
		} else {
			if p.match(lexer.Arrow) {
				_ = p.parseType()
			}
			body = p.parseBlock()
		}
		arms = append(arms, ast.HandlerArm{
			EffectName: effName,
			OpName:     opName,
			Params:     params,
			Body:       body,
			Span:       sp.Merge(body.GetSpan()),
		})
		p.match(lexer.Comma)
	}
	p.expect(lexer.RBrace)
	return arms, retArm
}

func (p *Parser) parseHandlerDecl(vis ast.Visibility) *ast.HandlerDecl {
	start := p.expect(lexer.KwHandler).Span
	h := &ast.HandlerDecl{Vis: vis}
	name := p.expectIdent().Text
	for p.match(lexer.Dot) {
		name += "." + p.expectIdent().Text
	}
	h.Name = name
	if p.check(lexer.LParen) {
		h.Params = p.parseParams()
	}
	p.expect(lexer.KwFor)
	effs := p.parseEffectList()
	if len(effs) > 0 {
		h.Effect = effs[0]
	}
	h.Arms, h.ReturnFn = p.parseHandlerArms()
	h.Span = start.Merge(p.peek(-1).Span)
	return h
}

func (p *Parser) parseConstDecl(vis ast.Visibility) *ast.ConstDecl {
	start := p.expect(lexer.KwConst).Span
	c := &ast.ConstDecl{Vis: vis, Name: p.expectIdent().Text}
	if p.match(lexer.Colon) {
		c.Type = p.parseType()
	}
	p.expect(lexer.Eq)
	c.Value = p.parseExpr()
	p.match(lexer.Semi)
	c.Span = start.Merge(p.peek(-1).Span)
	return c
}

func (p *Parser) parseStaticDecl(vis ast.Visibility) *ast.StaticDecl {
	start := p.expect(lexer.KwStatic).Span
	isMut := p.match(lexer.KwMut)
	s := &ast.StaticDecl{Vis: vis, IsMut: isMut, Name: p.expectIdent().Text}
	if p.match(lexer.Colon) {
		s.Type = p.parseType()
	}
	p.expect(lexer.Eq)
	s.Value = p.parseExpr()
	p.match(lexer.Semi)
	s.Span = start.Merge(p.peek(-1).Span)
	return s
}

func (p *Parser) parseExternDecl() *ast.ExternDecl {
	start := p.expect(lexer.KwExtern).Span
	d := &ast.ExternDecl{ABI: "C", Sandbox: "native"}
	if p.check(lexer.StrLit) {
		d.ABI = p.advance().Text
	}
	if p.match(lexer.LBrace) {
		for !p.check(lexer.RBrace) && !p.check(lexer.EOF) {
			if p.match(lexer.Semi) {
				continue
			}
			vis := p.parseVisibility()
			d.Fns = append(d.Fns, p.parseFnDecl(nil, vis, false, false))
		}
		p.expect(lexer.RBrace)
	} else {
		vis := p.parseVisibility()
		d.Fns = append(d.Fns, p.parseFnDecl(nil, vis, false, false))
	}
	d.Span = start.Merge(p.peek(-1).Span)
	return d
}

func (p *Parser) parseTestDecl() *ast.TestDecl {
	start := p.expect(lexer.KwTest).Span
	name := p.expect(lexer.StrLit).Text
	body := p.parseBlock()
	return &ast.TestDecl{Name: name, Body: body, Span: start.Merge(body.Span)}
}

func (p *Parser) parsePropertyDecl() *ast.PropertyDecl {
	start := p.expect(lexer.KwProperty).Span
	name := p.expect(lexer.StrLit).Text
	params := p.parseParams()
	body := p.parseBlock()
	return &ast.PropertyDecl{Name: name, Params: params, Body: body, Span: start.Merge(body.Span)}
}

// ---------------------------------------------------------------------------
// Type Parsing
// ---------------------------------------------------------------------------

func (p *Parser) parseType() ast.TypeExpr {
	first := p.parseSingleType()
	if p.check(lexer.Pipe) {
		members := []ast.TypeExpr{first}
		for p.match(lexer.Pipe) {
			members = append(members, p.parseSingleType())
		}
		return &ast.UnionType{
			Members: members,
			Span:    first.GetSpan().Merge(members[len(members)-1].GetSpan()),
		}
	}
	return first
}

func (p *Parser) parseProvenanceClause() []string {
	if !p.match(lexer.KwOf) {
		return nil
	}
	p.expect(lexer.LParen)
	var prov []string
	for !p.check(lexer.RParen) && !p.check(lexer.EOF) {
		if p.match(lexer.KwStatic) {
			prov = append(prov, "static")
		} else {
			prov = append(prov, p.expectIdent().Text)
		}
		if !p.match(lexer.Comma) {
			break
		}
	}
	p.expect(lexer.RParen)
	return prov
}

func (p *Parser) parseSingleType() ast.TypeExpr {
	sp := p.cur().Span

	// Refined type `{ x: T | pred }`
	if p.match(lexer.LBrace) {
		binder := p.expectIdent().Text
		p.expect(lexer.Colon)
		base := p.parseType()
		p.expect(lexer.Pipe)
		pred := p.parseExpr()
		end := p.expect(lexer.RBrace).Span
		return &ast.RefinedType{Binder: binder, Base: base, Pred: pred, Span: sp.Merge(end)}
	}

	// `ref [mut] T [of(...)]`
	if p.match(lexer.KwRef) {
		isMut := p.match(lexer.KwMut)
		inner := p.parseSingleType()
		prov := p.parseProvenanceClause()
		if len(prov) == 0 {
			if nt, ok := inner.(*ast.NamedType); ok && len(nt.Provenance) > 0 {
				prov = nt.Provenance
				nt.Provenance = nil
			} else if sl, ok := inner.(*ast.SliceType); ok && len(sl.Provenance) > 0 {
				prov = sl.Provenance
				sl.Provenance = nil
			}
		}
		return &ast.RefType{Mut: isMut, Inner: inner, Provenance: prov, Span: sp.Merge(p.peek(-1).Span)}
	}

	// `dyn Trait`
	if p.match(lexer.KwDyn) {
		tr := p.parseSingleType()
		return &ast.DynType{Trait: tr, Span: sp.Merge(tr.GetSpan())}
	}

	// `mut [T]` or `mut fn(...)`
	if p.check(lexer.KwMut) && (p.peek(1).Kind == lexer.LBracket || p.peek(1).Kind == lexer.KwFn) {
		p.advance()
		if p.check(lexer.LBracket) {
			return p.parseSliceOrArrayType(sp, true)
		}
		return p.parseFnType(sp, false, false, true)
	}

	// `own fn(...)`, `once fn(...)`, `fn(...)`
	if p.check(lexer.KwOwn) && p.peek(1).Kind == lexer.KwFn {
		p.advance()
		return p.parseFnType(sp, true, false, false)
	}
	if p.check(lexer.KwOnce) && p.peek(1).Kind == lexer.KwFn {
		p.advance()
		return p.parseFnType(sp, false, true, false)
	}
	if p.check(lexer.KwFn) {
		return p.parseFnType(sp, false, false, false)
	}

	// `[T]` or `[T; N]`
	if p.check(lexer.LBracket) {
		return p.parseSliceOrArrayType(sp, false)
	}

	// Tuple `(A, B)` or unit `()`
	if p.match(lexer.LParen) {
		var elems []ast.TypeExpr
		for !p.check(lexer.RParen) && !p.check(lexer.EOF) {
			elems = append(elems, p.parseType())
			if !p.match(lexer.Comma) {
				break
			}
		}
		end := p.expect(lexer.RParen).Span
		return &ast.TupleType{Elems: elems, Span: sp.Merge(end)}
	}

	// Named type `Path[Args...] [of(...)]`
	path := []string{p.expectIdent().Text}
	for p.match(lexer.Dot) {
		path = append(path, p.expectIdent().Text)
	}
	var args []ast.TypeExpr
	if p.match(lexer.LBracket) {
		for !p.check(lexer.RBracket) && !p.check(lexer.EOF) {
			args = append(args, p.parseType())
			if !p.match(lexer.Comma) {
				break
			}
		}
		p.expect(lexer.RBracket)
	}
	prov := p.parseProvenanceClause()
	return &ast.NamedType{Path: path, TypeArgs: args, Provenance: prov, Span: sp.Merge(p.peek(-1).Span)}
}

func (p *Parser) parseSliceOrArrayType(start diag.Span, isMut bool) ast.TypeExpr {
	p.expect(lexer.LBracket)
	elem := p.parseType()
	if p.match(lexer.Semi) {
		length := p.parseExpr()
		end := p.expect(lexer.RBracket).Span
		return &ast.ArrayType{Elem: elem, Len: length, Span: start.Merge(end)}
	}
	p.expect(lexer.RBracket)
	prov := p.parseProvenanceClause()
	return &ast.SliceType{Mut: isMut, Elem: elem, Provenance: prov, Span: start.Merge(p.peek(-1).Span)}
}

func (p *Parser) parseFnType(start diag.Span, isOwn, isOnce, isMut bool) *ast.FnType {
	p.expect(lexer.KwFn)
	p.expect(lexer.LParen)
	var params []ast.TypeExpr
	for !p.check(lexer.RParen) && !p.check(lexer.EOF) {
		params = append(params, p.parseType())
		if !p.match(lexer.Comma) {
			break
		}
	}
	p.expect(lexer.RParen)
	var ret ast.TypeExpr
	if p.match(lexer.Arrow) {
		ret = p.parseSingleType()
	}
	var effs []ast.EffectRef
	var throws []ast.TypeExpr
	if p.match(lexer.KwWith) {
		effs = p.parseEffectList()
	}
	if p.match(lexer.KwThrows) {
		throws = append(throws, p.parseSingleType())
		for p.match(lexer.Pipe) {
			throws = append(throws, p.parseSingleType())
		}
	}
	return &ast.FnType{
		IsOwn:   isOwn,
		IsOnce:  isOnce,
		IsMut:   isMut,
		Params:  params,
		Ret:     ret,
		Effects: effs,
		Throws:  throws,
		Span:    start.Merge(p.peek(-1).Span),
	}
}

// ---------------------------------------------------------------------------
// Block & Statement Parsing
// ---------------------------------------------------------------------------

func (p *Parser) parseBlock() *ast.BlockExpr {
	start := p.expect(lexer.LBrace).Span
	blk := &ast.BlockExpr{}
	for !p.check(lexer.RBrace) && !p.check(lexer.EOF) {
		if p.match(lexer.Semi) {
			continue
		}
		if p.isStmtStart() {
			blk.Stmts = append(blk.Stmts, p.parseStmt())
			continue
		}
		expr := p.parseExpr()
		if p.match(lexer.Semi) {
			blk.Stmts = append(blk.Stmts, &ast.ExprStmt{Expr: expr, Span: expr.GetSpan()})
			continue
		}
		if p.check(lexer.RBrace) {
			blk.Tail = expr
			break
		}
		blk.Stmts = append(blk.Stmts, &ast.ExprStmt{Expr: expr, Span: expr.GetSpan()})
	}
	end := p.expect(lexer.RBrace).Span
	blk.Span = start.Merge(end)
	return blk
}

func (p *Parser) isStmtStart() bool {
	switch p.cur().Kind {
	case lexer.KwLet, lexer.KwVar, lexer.KwUse, lexer.KwDefer, lexer.KwErrdefer, lexer.KwCheck, lexer.KwAssert:
		return true
	}
	return false
}

func (p *Parser) parseStmt() ast.Stmt {
	switch p.cur().Kind {
	case lexer.KwLet, lexer.KwVar, lexer.KwUse:
		return p.parseLetStmt()
	case lexer.KwDefer, lexer.KwErrdefer:
		sp := p.cur().Span
		isErr := p.cur().Kind == lexer.KwErrdefer
		p.advance()
		e := p.parseExpr()
		p.match(lexer.Semi)
		return &ast.DeferStmt{IsErrDefer: isErr, Expr: e, Span: sp.Merge(e.GetSpan())}
	case lexer.KwCheck:
		sp := p.advance().Span
		saved := p.noStructLit
		p.noStructLit = true
		cond := p.parseExpr()
		p.noStructLit = saved
		p.expect(lexer.KwElse)
		elseE := p.parseExpr()
		p.match(lexer.Semi)
		return &ast.CheckStmt{Cond: cond, Else: elseE, Span: sp.Merge(elseE.GetSpan())}
	case lexer.KwAssert:
		sp := p.advance().Span
		cond := p.parseExpr()
		var msg ast.Expr
		if p.match(lexer.Comma) {
			msg = p.parseExpr()
		}
		p.match(lexer.Semi)
		return &ast.AssertStmt{Cond: cond, Msg: msg, Span: sp.Merge(p.peek(-1).Span)}
	default:
		e := p.parseExpr()
		p.match(lexer.Semi)
		return &ast.ExprStmt{Expr: e, Span: e.GetSpan()}
	}
}

func (p *Parser) parseLetStmt() *ast.LetStmt {
	tok := p.advance()
	s := &ast.LetStmt{
		IsVar: tok.Kind == lexer.KwVar,
		IsUse: tok.Kind == lexer.KwUse,
	}
	if s.IsUse && p.match(lexer.KwMut) {
		s.IsVar = true
	}
	if p.match(lexer.Amp) {
		s.IsRef = true
	}
	s.Pat = p.parsePattern()
	if p.match(lexer.Colon) {
		s.Type = p.parseType()
	}
	if p.match(lexer.Eq) {
		s.Value = p.parseExpr()
	}
	p.match(lexer.Semi)
	s.Span = tok.Span.Merge(p.peek(-1).Span)
	return s
}

// ---------------------------------------------------------------------------
// Pattern Parsing
// ---------------------------------------------------------------------------

func (p *Parser) parsePattern() ast.Pattern {
	first := p.parseSinglePattern()
	if p.check(lexer.Pipe) {
		alts := []ast.Pattern{first}
		for p.match(lexer.Pipe) {
			alts = append(alts, p.parseSinglePattern())
		}
		return &ast.OrPat{Alts: alts, Span: first.GetSpan().Merge(alts[len(alts)-1].GetSpan())}
	}
	return first
}

func (p *Parser) parseSinglePattern() ast.Pattern {
	sp := p.cur().Span
	if p.check(lexer.Ident) && p.cur().Text == "_" {
		p.advance()
		return &ast.WildcardPat{Span: sp}
	}
	if p.match(lexer.LParen) {
		var elems []ast.Pattern
		for !p.check(lexer.RParen) && !p.check(lexer.EOF) {
			elems = append(elems, p.parsePattern())
			if !p.match(lexer.Comma) {
				break
			}
		}
		end := p.expect(lexer.RParen).Span
		return &ast.TuplePat{Elems: elems, Span: sp.Merge(end)}
	}
	// Leading-dot enum variant pattern: `.Some(v)`, `.None`, `.Node(l, r)`
	if p.match(lexer.Dot) {
		return p.parseVariantPattern(sp, "", p.expectIdent().Text)
	}
	// Literal or Range pattern: `0`, `-1`, `"foo"`, `0..10`, `0..=9`, `true`
	if p.check(lexer.IntLit) || p.check(lexer.StrLit) || p.check(lexer.CharLit) ||
		p.check(lexer.KwTrue) || p.check(lexer.KwFalse) ||
		(p.check(lexer.Minus) && p.peek(1).Kind == lexer.IntLit) {
		lit := p.parsePrimary()
		if p.check(lexer.DotDot) || p.check(lexer.DotDotEq) {
			incl := p.cur().Kind == lexer.DotDotEq
			p.advance()
			endLit := p.parsePrimary()
			return &ast.RangePat{Start: lit, End: endLit, Inclusive: incl, Span: sp.Merge(endLit.GetSpan())}
		}
		return &ast.LitPat{Value: lit, Span: lit.GetSpan()}
	}
	isMut := p.match(lexer.KwMut)
	name := p.expectIdent().Text
	// Qualified variant or struct pattern: `Option.Some(v)` or `IoError { kind: .NotFound, .. }`
	if p.match(lexer.Dot) {
		vname := p.expectIdent().Text
		return p.parseVariantPattern(sp, name, vname)
	}
	if p.check(lexer.LParen) || p.check(lexer.LBrace) {
		return p.parseVariantPattern(sp, "", name)
	}
	return &ast.IdentPat{Name: name, Mut: isMut, Span: sp.Merge(p.peek(-1).Span)}
}

func (p *Parser) parseVariantPattern(sp diag.Span, enumName, variant string) *ast.VariantPat {
	vp := &ast.VariantPat{EnumName: enumName, Variant: variant}
	if p.match(lexer.LParen) {
		for !p.check(lexer.RParen) && !p.check(lexer.EOF) {
			if p.match(lexer.DotDot) {
				vp.Rest = true
				break
			}
			vp.Fields = append(vp.Fields, p.parsePattern())
			if !p.match(lexer.Comma) {
				break
			}
		}
		p.expect(lexer.RParen)
	} else if p.match(lexer.LBrace) {
		vp.Named = make(map[string]ast.Pattern)
		for !p.check(lexer.RBrace) && !p.check(lexer.EOF) {
			if p.match(lexer.DotDot) {
				vp.Rest = true
				p.match(lexer.Comma)
				break
			}
			fsp := p.cur().Span
			fn := p.expectIdent().Text
			var fpat ast.Pattern
			if p.match(lexer.Colon) {
				fpat = p.parsePattern()
			} else {
				fpat = &ast.IdentPat{Name: fn, Span: fsp}
			}
			vp.Named[fn] = fpat
			if !p.match(lexer.Comma) {
				break
			}
		}
		p.expect(lexer.RBrace)
	}
	vp.Span = sp.Merge(p.peek(-1).Span)
	return vp
}

// ---------------------------------------------------------------------------
// Expression Parsing (Pratt Precedence Climbing)
// ---------------------------------------------------------------------------

func (p *Parser) parseExpr() ast.Expr {
	return p.parseAssign()
}

func isAssignOp(k lexer.Kind) bool {
	switch k {
	case lexer.Eq, lexer.PlusEq, lexer.MinusEq, lexer.StarEq, lexer.SlashEq,
		lexer.PercentEq, lexer.AmpEq, lexer.PipeEq, lexer.CaretEq, lexer.ShlEq, lexer.ShrEq:
		return true
	}
	return false
}

func (p *Parser) parseAssign() ast.Expr {
	left := p.parseCatch()
	if isAssignOp(p.cur().Kind) {
		op := p.advance().Kind
		right := p.parseAssign()
		return &ast.AssignExpr{Op: op, Target: left, Value: right, Span: left.GetSpan().Merge(right.GetSpan())}
	}
	return left
}

func (p *Parser) parseCatch() ast.Expr {
	expr := p.parseRange()
	for p.match(lexer.KwCatch) {
		if p.check(lexer.LBrace) {
			arms := p.parseMatchArms()
			expr = &ast.CatchExpr{Expr: expr, Arms: arms, Span: expr.GetSpan().Merge(p.peek(-1).Span)}
		} else {
			binder := p.expectIdent().Text
			p.expect(lexer.FatArrow)
			body := p.parseExpr()
			expr = &ast.CatchExpr{Expr: expr, Binder: binder, Body: body, Span: expr.GetSpan().Merge(body.GetSpan())}
		}
	}
	return expr
}

func (p *Parser) parseRange() ast.Expr {
	left := p.parseBinary(1)
	if p.check(lexer.DotDot) || p.check(lexer.DotDotEq) {
		op := p.advance().Kind
		right := p.parseBinary(1)
		return &ast.BinaryExpr{Op: op, Left: left, Right: right, Span: left.GetSpan().Merge(right.GetSpan())}
	}
	return left
}

func binaryPrec(k lexer.Kind) int {
	switch k {
	case lexer.Coalesce:
		return 1
	case lexer.PipePipe:
		return 2
	case lexer.AmpAmp:
		return 3
	case lexer.EqEq, lexer.BangEq, lexer.Lt, lexer.LtEq, lexer.Gt, lexer.GtEq:
		return 4
	case lexer.Pipe:
		return 5
	case lexer.Caret:
		return 6
	case lexer.Amp:
		return 7
	case lexer.Shl, lexer.Shr:
		return 8
	case lexer.Plus, lexer.Minus:
		return 9
	case lexer.Star, lexer.Slash, lexer.Percent:
		return 10
	default:
		return 0
	}
}

func (p *Parser) parseBinary(minPrec int) ast.Expr {
	left := p.parseUnary()
	for {
		// `expr is Pattern`
		if minPrec <= 4 && p.match(lexer.KwIs) {
			pat := p.parsePattern()
			left = &ast.IsExpr{Expr: left, Pat: pat, Span: left.GetSpan().Merge(pat.GetSpan())}
			continue
		}
		// `expr as Type`
		if minPrec <= 11 && p.match(lexer.KwAs) {
			ty := p.parseSingleType()
			left = &ast.CastExpr{Expr: left, Type: ty, Span: left.GetSpan().Merge(ty.GetSpan())}
			continue
		}
		prec := binaryPrec(p.cur().Kind)
		if prec < minPrec {
			break
		}
		// Avoid consuming unary `-` or `+` on a new line after a complete statement expression
		if p.cur().NewlinePre && (p.cur().Kind == lexer.Minus || p.cur().Kind == lexer.LParen || p.cur().Kind == lexer.LBracket) {
			break
		}
		op := p.advance().Kind
		right := p.parseBinary(prec + 1)
		left = &ast.BinaryExpr{Op: op, Left: left, Right: right, Span: left.GetSpan().Merge(right.GetSpan())}
	}
	return left
}

func (p *Parser) parseUnary() ast.Expr {
	sp := p.cur().Span
	switch p.cur().Kind {
	case lexer.Minus, lexer.Bang, lexer.Tilde, lexer.KwMut, lexer.KwTake, lexer.Amp:
		op := p.advance().Kind
		inner := p.parseUnary()
		return &ast.UnaryExpr{Op: op, Expr: inner, Span: sp.Merge(inner.GetSpan())}
	}
	return p.parsePostfix()
}

func (p *Parser) parseCallArgs() []ast.CallArg {
	p.expect(lexer.LParen)
	var args []ast.CallArg
	for !p.check(lexer.RParen) && !p.check(lexer.EOF) {
		sp := p.cur().Span
		arg := ast.CallArg{}
		// Named argument `seed: 42`
		if p.check(lexer.Ident) && p.peek(1).Kind == lexer.Colon {
			arg.Name = p.advance().Text
			p.advance() // :
		}
		if p.match(lexer.KwMut) {
			arg.Mode = ast.ModeMut
		} else if p.match(lexer.KwTake) {
			arg.Mode = ast.ModeTake
		}
		arg.Val = p.parseExpr()
		arg.Span = sp.Merge(arg.Val.GetSpan())
		args = append(args, arg)
		if !p.match(lexer.Comma) {
			break
		}
	}
	p.expect(lexer.RParen)
	return args
}

// tryParseGenericCallArgs speculatively checks if `[Type1, Type2]` is followed by `(` or `{`.
func (p *Parser) tryParseGenericCallArgs() ([]ast.TypeExpr, bool) {
	if !p.check(lexer.LBracket) || p.cur().NewlinePre {
		return nil, false
	}
	// Scan bracket depth to see what follows matching `]`
	depth := 0
	i := 0
	for {
		tk := p.peek(i)
		if tk.Kind == lexer.EOF {
			return nil, false
		}
		if tk.Kind == lexer.LBracket {
			depth++
		} else if tk.Kind == lexer.RBracket {
			depth--
			if depth == 0 {
				next := p.peek(i + 1)
				if next.Kind == lexer.LParen || (!p.noStructLit && next.Kind == lexer.LBrace) || next.Kind == lexer.Dot {
					// Heuristic: if inside `[...]` is a single integer literal or expression like `a[0]` or `a[i + 1]` followed by `.`, that's indexing!
					if next.Kind == lexer.Dot {
						// Only treat as generic type args before `.` if first inner token starts with uppercase or is primitive type
						inner := p.peek(1)
						if !looksLikeTypeStart(inner) {
							return nil, false
						}
					}
					break
				}
				return nil, false
			}
		}
		i++
	}
	// Parse type args
	savePos := p.pos
	saveErrs := len(p.bag.Items)
	p.expect(lexer.LBracket)
	var targs []ast.TypeExpr
	for !p.check(lexer.RBracket) && !p.check(lexer.EOF) {
		targs = append(targs, p.parseType())
		if !p.match(lexer.Comma) {
			break
		}
	}
	if !p.match(lexer.RBracket) || len(p.bag.Items) > saveErrs {
		p.pos = savePos
		p.bag.Items = p.bag.Items[:saveErrs]
		return nil, false
	}
	return targs, true
}

func looksLikeTypeStart(tok lexer.Token) bool {
	if tok.Kind == lexer.KwRef || tok.Kind == lexer.KwDyn || tok.Kind == lexer.KwFn || tok.Kind == lexer.KwMut {
		return true
	}
	if tok.Kind != lexer.Ident {
		return false
	}
	switch tok.Text {
	case "i8", "i16", "i32", "i64", "u8", "u16", "u32", "u64", "isize", "usize", "f32", "f64", "bool", "str", "char":
		return true
	}
	return len(tok.Text) > 0 && tok.Text[0] >= 'A' && tok.Text[0] <= 'Z'
}

func (p *Parser) parsePostfix() ast.Expr {
	expr := p.parsePrimary()
	for {
		// Postfix `?`
		if p.match(lexer.Question) {
			expr = &ast.TryExpr{Expr: expr, Question: true, Span: expr.GetSpan().Merge(p.peek(-1).Span)}
			continue
		}
		// Field access, tuple index, dynamic comptime field `val.(f)`, or method call
		if p.match(lexer.Dot) {
			if p.match(lexer.LParen) {
				dyn := p.parseExpr()
				end := p.expect(lexer.RParen).Span
				expr = &ast.FieldAccessExpr{Object: expr, TupleIdx: -1, Dynamic: dyn, Span: expr.GetSpan().Merge(end)}
				continue
			}
			if p.check(lexer.IntLit) {
				tok := p.advance()
				idx, _ := strconv.Atoi(tok.Text)
				expr = &ast.FieldAccessExpr{Object: expr, Field: tok.Text, TupleIdx: idx, Span: expr.GetSpan().Merge(tok.Span)}
				continue
			}
			name := p.expectIdent().Text
			var targs []ast.TypeExpr
			if ta, ok := p.tryParseGenericCallArgs(); ok {
				targs = ta
			}
			if p.check(lexer.LParen) && !p.cur().NewlinePre {
				args := p.parseCallArgs()
				// Optional trailing brace closure: `xs.filter() { x => x > 0 }`
				if !p.noStructLit && p.check(lexer.LBrace) && !p.cur().NewlinePre && p.looksLikeClosureBrace() {
					cl := p.parseBraceClosure()
					args = append(args, ast.CallArg{Val: cl, Span: cl.GetSpan()})
				}
				expr = &ast.MethodCallExpr{Receiver: expr, Method: name, TypeArgs: targs, Args: args, Span: expr.GetSpan().Merge(p.peek(-1).Span)}
				continue
			}
			// Trailing brace closure without parens: `xs.filter { x => x > 0 }` or `task.scope { s => ... }`
			if !p.noStructLit && p.check(lexer.LBrace) && !p.cur().NewlinePre && p.looksLikeClosureBrace() {
				cl := p.parseBraceClosure()
				args := []ast.CallArg{{Val: cl, Span: cl.GetSpan()}}
				expr = &ast.MethodCallExpr{Receiver: expr, Method: name, TypeArgs: targs, Args: args, Span: expr.GetSpan().Merge(cl.GetSpan())}
				continue
			}
			// Qualified struct literal `mod.Point { x: 1, y: 2 }`
			if !p.noStructLit && p.check(lexer.LBrace) && !p.cur().NewlinePre && p.looksLikeStructLit() {
				if path, ok := exprToPath(expr); ok {
					path = append(path, name)
					expr = p.parseStructLit(expr.GetSpan(), path, targs)
					continue
				}
			}
			expr = &ast.FieldAccessExpr{Object: expr, Field: name, TupleIdx: -1, Span: expr.GetSpan().Merge(p.peek(-1).Span)}
			continue
		}
		// Generic call or indexing
		if p.check(lexer.LBracket) && !p.cur().NewlinePre {
			if targs, ok := p.tryParseGenericCallArgs(); ok {
				if p.check(lexer.LParen) {
					args := p.parseCallArgs()
					expr = &ast.CallExpr{Callee: expr, TypeArgs: targs, Args: args, Span: expr.GetSpan().Merge(p.peek(-1).Span)}
					continue
				}
				if !p.noStructLit && p.check(lexer.LBrace) {
					if path, ok := exprToPath(expr); ok {
						expr = p.parseStructLit(expr.GetSpan(), path, targs)
						continue
					}
				}
			}
			p.advance() // [
			idx := p.parseExpr()
			end := p.expect(lexer.RBracket).Span
			expr = &ast.IndexExpr{Object: expr, Index: idx, Span: expr.GetSpan().Merge(end)}
			continue
		}
		// Direct call `f(a, b)`
		if p.check(lexer.LParen) && !p.cur().NewlinePre {
			args := p.parseCallArgs()
			if !p.noStructLit && p.check(lexer.LBrace) && !p.cur().NewlinePre && p.looksLikeClosureBrace() {
				cl := p.parseBraceClosure()
				args = append(args, ast.CallArg{Val: cl, Span: cl.GetSpan()})
			}
			expr = &ast.CallExpr{Callee: expr, Args: args, Span: expr.GetSpan().Merge(p.peek(-1).Span)}
			continue
		}
		// Struct literal `Point { x: 1, y: 2 }`
		if !p.noStructLit && p.check(lexer.LBrace) && !p.cur().NewlinePre {
			if path, ok := exprToPath(expr); ok && len(path) > 0 && isUpperStart(path[len(path)-1]) && p.looksLikeStructLit() {
				expr = p.parseStructLit(expr.GetSpan(), path, nil)
				continue
			}
		}
		break
	}
	return expr
}

func exprToPath(e ast.Expr) ([]string, bool) {
	switch x := e.(type) {
	case *ast.IdentExpr:
		return []string{x.Name}, true
	case *ast.FieldAccessExpr:
		if x.Dynamic != nil || x.TupleIdx >= 0 {
			return nil, false
		}
		p, ok := exprToPath(x.Object)
		if !ok {
			return nil, false
		}
		return append(p, x.Field), true
	default:
		return nil, false
	}
}

func isUpperStart(s string) bool {
	return len(s) > 0 && s[0] >= 'A' && s[0] <= 'Z'
}

func (p *Parser) looksLikeStructLit() bool {
	if !p.check(lexer.LBrace) {
		return false
	}
	t1 := p.peek(1)
	if t1.Kind == lexer.RBrace || t1.Kind == lexer.DotDot {
		return true
	}
	if t1.Kind == lexer.Ident {
		t2 := p.peek(2)
		if t2.Kind == lexer.Colon || t2.Kind == lexer.Comma || t2.Kind == lexer.RBrace {
			return true
		}
	}
	return false
}

func (p *Parser) looksLikeClosureBrace() bool {
	if !p.check(lexer.LBrace) {
		return false
	}
	// `{ x => ... }` or `{ x, y => ... }` or `{ stmt; ... }` as trailing closure
	if p.peek(1).Kind == lexer.Ident && (p.peek(2).Kind == lexer.FatArrow || p.peek(2).Kind == lexer.Comma) {
		return true
	}
	return true
}

func (p *Parser) parseBraceClosure() *ast.ClosureExpr {
	start := p.expect(lexer.LBrace).Span
	cl := &ast.ClosureExpr{}
	// Check for `x => ...` or `x, y => ...`
	if p.check(lexer.Ident) {
		isParams := false
		i := 0
		for {
			if p.peek(i).Kind != lexer.Ident {
				break
			}
			i++
			if p.peek(i).Kind == lexer.FatArrow {
				isParams = true
				break
			}
			if p.peek(i).Kind == lexer.Comma {
				i++
				continue
			}
			break
		}
		if isParams {
			for {
				tok := p.expectIdent()
				cl.Params = append(cl.Params, ast.Param{Name: tok.Text, Span: tok.Span})
				if !p.match(lexer.Comma) {
					break
				}
			}
			p.expect(lexer.FatArrow)
		}
	}
	blk := &ast.BlockExpr{Span: start}
	for !p.check(lexer.RBrace) && !p.check(lexer.EOF) {
		if p.match(lexer.Semi) {
			continue
		}
		if p.isStmtStart() {
			blk.Stmts = append(blk.Stmts, p.parseStmt())
			continue
		}
		e := p.parseExpr()
		if p.match(lexer.Semi) {
			blk.Stmts = append(blk.Stmts, &ast.ExprStmt{Expr: e, Span: e.GetSpan()})
			continue
		}
		if p.check(lexer.RBrace) {
			blk.Tail = e
			break
		}
		blk.Stmts = append(blk.Stmts, &ast.ExprStmt{Expr: e, Span: e.GetSpan()})
	}
	end := p.expect(lexer.RBrace).Span
	blk.Span = start.Merge(end)
	cl.Body = blk
	cl.Span = blk.Span
	return cl
}

func (p *Parser) parseStructLit(start diag.Span, path []string, targs []ast.TypeExpr) *ast.StructLitExpr {
	p.expect(lexer.LBrace)
	sl := &ast.StructLitExpr{TypePath: path, TypeArgs: targs}
	for !p.check(lexer.RBrace) && !p.check(lexer.EOF) {
		if p.match(lexer.DotDot) {
			sl.Spread = p.parseExpr()
			p.match(lexer.Comma)
			break
		}
		fsp := p.cur().Span
		fname := p.expectIdent().Text
		var val ast.Expr
		if p.match(lexer.Colon) {
			val = p.parseExpr()
		} else {
			// Shorthand `Point { x, y }`
			val = &ast.IdentExpr{Name: fname, Span: fsp}
		}
		sl.Fields = append(sl.Fields, ast.StructFieldInit{Name: fname, Value: val, Span: fsp.Merge(val.GetSpan())})
		if !p.match(lexer.Comma) {
			break
		}
	}
	end := p.expect(lexer.RBrace).Span
	sl.Span = start.Merge(end)
	return sl
}

func (p *Parser) parsePrimary() ast.Expr {
	tok := p.cur()
	switch tok.Kind {
	case lexer.IntLit:
		p.advance()
		clean := strings.ReplaceAll(tok.Text, "_", "")
		v, err := strconv.ParseInt(clean, 0, 64)
		if err != nil {
			uv, err2 := strconv.ParseUint(clean, 0, 64)
			if err2 == nil {
				v = int64(uv)
			}
		}
		return &ast.IntLitExpr{Raw: tok.Text, Value: v, Span: tok.Span}
	case lexer.FloatLit:
		p.advance()
		clean := strings.ReplaceAll(tok.Text, "_", "")
		v, _ := strconv.ParseFloat(clean, 64)
		return &ast.FloatLitExpr{Raw: tok.Text, Value: v, Span: tok.Span}
	case lexer.DurationLit:
		p.advance()
		clean := strings.ReplaceAll(tok.Text, "_", "")
		v, _ := strconv.ParseInt(clean, 10, 64)
		ns := v
		switch tok.Tag {
		case "us":
			ns = v * 1_000
		case "ms":
			ns = v * 1_000_000
		case "s":
			ns = v * 1_000_000_000
		}
		return &ast.DurationLitExpr{Nanos: ns, Raw: tok.Text, Unit: tok.Tag, Span: tok.Span}
	case lexer.KwTrue:
		p.advance()
		return &ast.BoolLitExpr{Value: true, Span: tok.Span}
	case lexer.KwFalse:
		p.advance()
		return &ast.BoolLitExpr{Value: false, Span: tok.Span}
	case lexer.CharLit:
		p.advance()
		var b byte
		if len(tok.Text) > 0 {
			b = tok.Text[0]
		}
		return &ast.CharLitExpr{Value: b, Span: tok.Span}
	case lexer.ByteLit:
		p.advance()
		var b byte
		if len(tok.Text) > 0 {
			b = tok.Text[0]
		}
		return &ast.CharLitExpr{Value: b, IsByte: true, Span: tok.Span}
	case lexer.ByteStrLit:
		p.advance()
		return &ast.ByteStrLitExpr{Value: []byte(tok.Text), Span: tok.Span}
	case lexer.RawStrLit:
		p.advance()
		return &ast.StrLitExpr{Value: tok.Text, Raw: true, Span: tok.Span}
	case lexer.StrLit:
		p.advance()
		if tok.HasInterp {
			return p.parseInterpStr(tok.Text, tok.Span)
		}
		return &ast.StrLitExpr{Value: strings.ReplaceAll(tok.Text, "$$", "$"), Span: tok.Span}
	case lexer.TagStrLit:
		p.advance()
		ts := &ast.TagStrExpr{Tag: tok.Tag, Value: tok.Text, HasInterp: tok.HasInterp, Span: tok.Span}
		if tok.HasInterp {
			interp := p.parseInterpStr(tok.Text, tok.Span)
			ts.Parts = interp.Parts
		}
		return ts
	case lexer.Ident, lexer.KwSelf, lexer.KwSelfType:
		p.advance()
		return &ast.IdentExpr{Name: tok.Text, Span: tok.Span}
	case lexer.Dot:
		// Leading-dot enum literal `.None`, `.Some(42)`
		sp := p.advance().Span
		name := p.expectIdent().Text
		ld := &ast.LeadingDotExpr{Name: name}
		if p.check(lexer.LParen) && !p.cur().NewlinePre {
			ld.Call = true
			ld.Args = p.parseCallArgs()
		}
		ld.Span = sp.Merge(p.peek(-1).Span)
		return ld
	case lexer.LParen:
		sp := p.advance().Span
		if p.match(lexer.RParen) {
			return &ast.TupleLitExpr{Span: sp.Merge(p.peek(-1).Span)}
		}
		first := p.parseExpr()
		if p.match(lexer.Comma) {
			elems := []ast.Expr{first}
			for !p.check(lexer.RParen) && !p.check(lexer.EOF) {
				elems = append(elems, p.parseExpr())
				if !p.match(lexer.Comma) {
					break
				}
			}
			end := p.expect(lexer.RParen).Span
			return &ast.TupleLitExpr{Elems: elems, Span: sp.Merge(end)}
		}
		p.expect(lexer.RParen)
		return first
	case lexer.LBracket:
		return p.parseArrayLit()
	case lexer.LBrace:
		// Map literal `{"a": 1, "b": 2}` vs Block `{ ... }`
		if p.looksLikeMapLit() {
			return p.parseMapLit()
		}
		return p.parseBlock()
	case lexer.Pipe, lexer.PipePipe, lexer.KwOwn, lexer.KwOnce:
		return p.parsePipeClosure()
	case lexer.KwIf:
		return p.parseIfExpr(false)
	case lexer.KwWhile:
		return p.parseWhileExpr()
	case lexer.KwLoop:
		sp := p.advance().Span
		body := p.parseBlock()
		return &ast.LoopExpr{Body: body, Span: sp.Merge(body.Span)}
	case lexer.KwFor:
		return p.parseForExpr(false)
	case lexer.KwMatch:
		return p.parseMatchExpr()
	case lexer.KwReturn:
		sp := p.advance().Span
		var val ast.Expr
		if !p.check(lexer.RBrace) && !p.check(lexer.Semi) && !p.check(lexer.EOF) && !p.cur().NewlinePre {
			val = p.parseExpr()
		}
		return &ast.ReturnExpr{Value: val, Span: sp.Merge(p.peek(-1).Span)}
	case lexer.KwBreak:
		sp := p.advance().Span
		var val ast.Expr
		if !p.check(lexer.RBrace) && !p.check(lexer.Semi) && !p.check(lexer.EOF) && !p.cur().NewlinePre {
			val = p.parseExpr()
		}
		return &ast.BreakExpr{Value: val, Span: sp.Merge(p.peek(-1).Span)}
	case lexer.KwContinue:
		sp := p.advance().Span
		return &ast.ContinueExpr{Span: sp}
	case lexer.KwBecome:
		sp := p.advance().Span
		call := p.parseExpr()
		return &ast.BecomeExpr{Call: call, Span: sp.Merge(call.GetSpan())}
	case lexer.KwThrow:
		sp := p.advance().Span
		val := p.parseExpr()
		return &ast.ThrowExpr{Value: val, Span: sp.Merge(val.GetSpan())}
	case lexer.KwTry:
		sp := p.advance().Span
		val := p.parseExpr()
		return &ast.TryExpr{Expr: val, Question: false, Span: sp.Merge(val.GetSpan())}
	case lexer.KwWith:
		return p.parseWithExpr()
	case lexer.KwHandle:
		return p.parseHandleExpr()
	case lexer.KwResume:
		sp := p.advance().Span
		var val ast.Expr
		if p.match(lexer.LParen) {
			if !p.check(lexer.RParen) {
				val = p.parseExpr()
			}
			p.expect(lexer.RParen)
		} else {
			val = p.parseExpr()
		}
		return &ast.ResumeExpr{Value: val, Span: sp.Merge(p.peek(-1).Span)}
	case lexer.KwComptime:
		sp := p.advance().Span
		if p.check(lexer.KwFor) {
			return p.parseForExpr(true)
		}
		if p.check(lexer.KwIf) {
			return p.parseIfExpr(true)
		}
		e := p.parseExpr()
		return &ast.ComptimeExpr{Expr: e, Span: sp.Merge(e.GetSpan())}
	case lexer.KwHtml:
		if p.peek(1).Kind == lexer.LBrace {
			return p.parseViewExpr(false)
		}
		p.advance()
		return &ast.IdentExpr{Name: tok.Text, Span: tok.Span}
	case lexer.KwUi:
		if p.peek(1).Kind == lexer.LBrace {
			return p.parseViewExpr(true)
		}
		p.advance()
		return &ast.IdentExpr{Name: tok.Text, Span: tok.Span}
	default:
		p.bag.Error("unexpected_expr", tok.Span, fmt.Sprintf("expected expression, found `%s`", tok.Kind.String()))
		p.advance()
		return &ast.IntLitExpr{Value: 0, Span: tok.Span}
	}
}

func (p *Parser) parseInterpStr(raw string, sp diag.Span) *ast.InterpStrExpr {
	res := &ast.InterpStrExpr{Span: sp}
	var lit strings.Builder
	flushLit := func() {
		if lit.Len() > 0 {
			res.Parts = append(res.Parts, ast.InterpPart{Text: lit.String()})
			lit.Reset()
		}
	}
	i := 0
	for i < len(raw) {
		if raw[i] == '$' {
			if i+1 < len(raw) && raw[i+1] == '$' {
				lit.WriteByte('$')
				i += 2
				continue
			}
			if i+1 < len(raw) && raw[i+1] == '{' {
				flushLit()
				i += 2
				start := i
				depth := 1
				for i < len(raw) && depth > 0 {
					if raw[i] == '{' {
						depth++
					} else if raw[i] == '}' {
						depth--
					}
					if depth > 0 {
						i++
					}
				}
				subSrc := raw[start:i]
				if i < len(raw) && raw[i] == '}' {
					i++
				}
				subBag := &diag.Bag{}
				subLex := lexer.New(p.file, subSrc, subBag)
				subP := &Parser{file: p.file, tokens: subLex.LexAll(), bag: subBag}
				subExpr := subP.parseExpr()
				for _, d := range subBag.Items {
					d.Span = sp
					p.bag.Add(d)
				}
				res.Parts = append(res.Parts, ast.InterpPart{Expr: subExpr})
				continue
			}
			if i+1 < len(raw) && ((raw[i+1] >= 'a' && raw[i+1] <= 'z') || (raw[i+1] >= 'A' && raw[i+1] <= 'Z') || raw[i+1] == '_') {
				flushLit()
				i++
				start := i
				for i < len(raw) && ((raw[i] >= 'a' && raw[i] <= 'z') || (raw[i] >= 'A' && raw[i] <= 'Z') || (raw[i] >= '0' && raw[i] <= '9') || raw[i] == '_') {
					i++
				}
				ident := raw[start:i]
				res.Parts = append(res.Parts, ast.InterpPart{Expr: &ast.IdentExpr{Name: ident, Span: sp}})
				continue
			}
		}
		lit.WriteByte(raw[i])
		i++
	}
	flushLit()
	return res
}

func (p *Parser) parseArrayLit() *ast.ArrayLitExpr {
	sp := p.expect(lexer.LBracket).Span
	al := &ast.ArrayLitExpr{}
	if !p.check(lexer.RBracket) {
		first := p.parseExpr()
		if p.match(lexer.Semi) {
			al.Elems = []ast.Expr{first}
			al.Repeat = p.parseExpr()
		} else {
			al.Elems = append(al.Elems, first)
			for p.match(lexer.Comma) {
				if p.check(lexer.RBracket) {
					break
				}
				al.Elems = append(al.Elems, p.parseExpr())
			}
		}
	}
	end := p.expect(lexer.RBracket).Span
	al.Span = sp.Merge(end)
	return al
}

func (p *Parser) looksLikeMapLit() bool {
	if !p.check(lexer.LBrace) {
		return false
	}
	t1 := p.peek(1)
	if (t1.Kind == lexer.StrLit || t1.Kind == lexer.IntLit) && p.peek(2).Kind == lexer.Colon {
		return true
	}
	return false
}

func (p *Parser) parseMapLit() *ast.MapLitExpr {
	sp := p.expect(lexer.LBrace).Span
	ml := &ast.MapLitExpr{}
	for !p.check(lexer.RBrace) && !p.check(lexer.EOF) {
		k := p.parseExpr()
		p.expect(lexer.Colon)
		v := p.parseExpr()
		ml.Entries = append(ml.Entries, ast.MapEntry{Key: k, Val: v})
		if !p.match(lexer.Comma) {
			break
		}
	}
	end := p.expect(lexer.RBrace).Span
	ml.Span = sp.Merge(end)
	return ml
}

func (p *Parser) parsePipeClosure() *ast.ClosureExpr {
	sp := p.cur().Span
	cl := &ast.ClosureExpr{}
	if p.match(lexer.KwOwn) {
		cl.IsOwn = true
	} else if p.match(lexer.KwOnce) {
		cl.IsOnce = true
	}
	if p.match(lexer.PipePipe) {
		// zero params `|| body`
	} else {
		p.expect(lexer.Pipe)
		for !p.check(lexer.Pipe) && !p.check(lexer.EOF) {
			psp := p.cur().Span
			mode := ast.ModeRead
			if p.match(lexer.KwMut) {
				mode = ast.ModeMut
			} else if p.match(lexer.KwTake) {
				mode = ast.ModeTake
			}
			name := p.expectIdent().Text
			var ty ast.TypeExpr
			if p.match(lexer.Colon) {
				ty = p.parseType()
			}
			cl.Params = append(cl.Params, ast.Param{Name: name, Mode: mode, Type: ty, Span: psp.Merge(p.peek(-1).Span)})
			if !p.match(lexer.Comma) {
				break
			}
		}
		p.expect(lexer.Pipe)
	}
	if p.match(lexer.Arrow) {
		cl.Ret = p.parseSingleType()
	}
	cl.Body = p.parseExpr()
	cl.Span = sp.Merge(cl.Body.GetSpan())
	return cl
}

func (p *Parser) parseIfExpr(isComptime bool) *ast.IfExpr {
	sp := p.expect(lexer.KwIf).Span
	saved := p.noStructLit
	p.noStructLit = true
	cond := p.parseExpr()
	p.noStructLit = saved
	thenBlk := p.parseBlock()
	var elseE ast.Expr
	if p.match(lexer.KwElse) {
		if p.check(lexer.KwIf) {
			elseE = p.parseIfExpr(isComptime)
		} else {
			elseE = p.parseBlock()
		}
	}
	return &ast.IfExpr{IsComptime: isComptime, Cond: cond, Then: thenBlk, Else: elseE, Span: sp.Merge(p.peek(-1).Span)}
}

func (p *Parser) parseWhileExpr() *ast.WhileExpr {
	sp := p.expect(lexer.KwWhile).Span
	saved := p.noStructLit
	p.noStructLit = true
	cond := p.parseExpr()
	p.noStructLit = saved
	body := p.parseBlock()
	return &ast.WhileExpr{Cond: cond, Body: body, Span: sp.Merge(body.Span)}
}

func (p *Parser) parseForExpr(isComptime bool) *ast.ForExpr {
	sp := p.expect(lexer.KwFor).Span
	fe := &ast.ForExpr{IsComptime: isComptime}
	if p.match(lexer.KwMut) {
		fe.Mode = ast.ModeMut
	} else if p.match(lexer.KwTake) {
		fe.Mode = ast.ModeTake
	}
	first := p.expectIdent().Text
	if p.match(lexer.Comma) {
		fe.IndexVar = first
		fe.Var = p.expectIdent().Text
	} else {
		fe.Var = first
	}
	p.expect(lexer.KwIn)
	saved := p.noStructLit
	p.noStructLit = true
	fe.Iter = p.parseExpr()
	p.noStructLit = saved
	fe.Body = p.parseBlock()
	fe.Span = sp.Merge(fe.Body.Span)
	return fe
}

func (p *Parser) parseMatchArms() []ast.MatchArm {
	p.expect(lexer.LBrace)
	var arms []ast.MatchArm
	for !p.check(lexer.RBrace) && !p.check(lexer.EOF) {
		if p.match(lexer.Comma) || p.match(lexer.Semi) {
			continue
		}
		asp := p.cur().Span
		pat := p.parsePattern()
		var guard ast.Expr
		if p.match(lexer.KwIf) {
			saved := p.noStructLit
			p.noStructLit = true
			guard = p.parseExpr()
			p.noStructLit = saved
		}
		p.expect(lexer.FatArrow)
		body := p.parseExpr()
		arms = append(arms, ast.MatchArm{Pat: pat, Guard: guard, Body: body, Span: asp.Merge(body.GetSpan())})
		p.match(lexer.Comma)
	}
	p.expect(lexer.RBrace)
	return arms
}

func (p *Parser) parseMatchExpr() *ast.MatchExpr {
	sp := p.expect(lexer.KwMatch).Span
	saved := p.noStructLit
	p.noStructLit = true
	scrut := p.parseExpr()
	p.noStructLit = saved
	arms := p.parseMatchArms()
	return &ast.MatchExpr{Scrutinee: scrut, Arms: arms, Span: sp.Merge(p.peek(-1).Span)}
}

func (p *Parser) parseWithExpr() *ast.WithExpr {
	sp := p.expect(lexer.KwWith).Span
	saved := p.noStructLit
	p.noStructLit = true
	var handlers []ast.Expr
	handlers = append(handlers, p.parseExpr())
	for p.match(lexer.Comma) {
		handlers = append(handlers, p.parseExpr())
	}
	p.noStructLit = saved
	body := p.parseBlock()
	return &ast.WithExpr{Handlers: handlers, Body: body, Span: sp.Merge(body.Span)}
}

func (p *Parser) parseHandleExpr() *ast.HandleExpr {
	sp := p.expect(lexer.KwHandle).Span
	var body ast.Expr
	if p.check(lexer.LBrace) {
		body = p.parseBlock()
	} else {
		saved := p.noStructLit
		p.noStructLit = true
		body = p.parseExpr()
		p.noStructLit = saved
	}
	p.match(lexer.KwWith)
	arms, retArm := p.parseHandlerArms()
	return &ast.HandleExpr{Body: body, Arms: arms, ReturnFn: retArm, Span: sp.Merge(p.peek(-1).Span)}
}

// ---------------------------------------------------------------------------
// View DSL Parsing (`html { ... }` & `ui { ... }`)
// ---------------------------------------------------------------------------

func (p *Parser) parseViewExpr(isUI bool) *ast.ViewExpr {
	sp := p.advance().Span // html or ui
	p.expect(lexer.LBrace)
	children := p.parseViewChildren()
	end := p.expect(lexer.RBrace).Span
	return &ast.ViewExpr{IsUI: isUI, Children: children, Span: sp.Merge(end)}
}

func (p *Parser) parseViewChildren() []ast.ViewNode {
	var nodes []ast.ViewNode
	for !p.check(lexer.RBrace) && !p.check(lexer.EOF) {
		if p.match(lexer.Semi) || p.match(lexer.Comma) {
			continue
		}
		sp := p.cur().Span
		if p.check(lexer.StrLit) {
			e := p.parsePrimary()
			nodes = append(nodes, ast.ViewNode{Kind: ast.ViewText, Expr: e, Span: e.GetSpan()})
			continue
		}
		if p.match(lexer.LBrace) {
			e := p.parseExpr()
			end := p.expect(lexer.RBrace).Span
			nodes = append(nodes, ast.ViewNode{Kind: ast.ViewExprNode, Expr: e, Span: sp.Merge(end)})
			continue
		}
		if p.match(lexer.KwIf) {
			saved := p.noStructLit
			p.noStructLit = true
			cond := p.parseExpr()
			p.noStructLit = saved
			p.expect(lexer.LBrace)
			thenCh := p.parseViewChildren()
			p.expect(lexer.RBrace)
			var elseCh []ast.ViewNode
			if p.match(lexer.KwElse) {
				p.expect(lexer.LBrace)
				elseCh = p.parseViewChildren()
				p.expect(lexer.RBrace)
			}
			nodes = append(nodes, ast.ViewNode{Kind: ast.ViewIf, Expr: cond, Children: thenCh, ElseBody: elseCh, Span: sp.Merge(p.peek(-1).Span)})
			continue
		}
		if p.match(lexer.KwFor) {
			vname := p.expectIdent().Text
			p.expect(lexer.KwIn)
			saved := p.noStructLit
			p.noStructLit = true
			iter := p.parseExpr()
			p.noStructLit = saved
			p.expect(lexer.LBrace)
			bodyCh := p.parseViewChildren()
			end := p.expect(lexer.RBrace).Span
			nodes = append(nodes, ast.ViewNode{Kind: ast.ViewFor, LoopVar: vname, Expr: iter, Children: bodyCh, Span: sp.Merge(end)})
			continue
		}
		// Element: `section#hero.band.dark(width: 1120) { ... }`
		vn := ast.ViewNode{Kind: ast.ViewElem, Tag: p.expectIdent().Text}
		for {
			if p.match(lexer.Hash) {
				vn.ID = p.expectIdent().Text
				for p.match(lexer.Minus) {
					vn.ID += "-" + p.expectIdent().Text
				}
			} else if p.match(lexer.Dot) {
				cls := p.expectIdent().Text
				for p.match(lexer.Minus) {
					cls += "-" + p.expectIdent().Text
				}
				vn.Classes = append(vn.Classes, cls)
			} else {
				break
			}
		}
		if p.match(lexer.LParen) {
			for !p.check(lexer.RParen) && !p.check(lexer.EOF) {
				asp := p.cur().Span
				aname := p.expectIdent().Text
				for p.match(lexer.Minus) {
					aname += "-" + p.expectIdent().Text
				}
				var aval ast.Expr
				if p.match(lexer.Colon) || p.match(lexer.Eq) {
					aval = p.parseExpr()
				}
				vn.Attrs = append(vn.Attrs, ast.ViewAttr{Name: aname, Value: aval, Span: asp.Merge(p.peek(-1).Span)})
				if !p.match(lexer.Comma) {
					break
				}
			}
			p.expect(lexer.RParen)
		}
		if p.match(lexer.LBrace) {
			vn.Children = p.parseViewChildren()
			p.expect(lexer.RBrace)
		}
		vn.Span = sp.Merge(p.peek(-1).Span)
		nodes = append(nodes, vn)
	}
	return nodes
}
