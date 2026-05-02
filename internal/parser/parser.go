package parser

import (
	"fmt"

	"github.com/fuji/compiler/internal/ast"
	"github.com/fuji/compiler/internal/token"
)

type Parser struct {
	tokens  []token.Tok
	current int
	errors  []string
}

func New(tokens []token.Tok) *Parser {
	return &Parser{tokens: tokens, errors: make([]string, 0)}
}

func (p *Parser) Parse() ([]ast.Stmt, []string) {
	var out []ast.Stmt
	for !p.isAtEnd() {
		if s := p.declaration(); s != nil {
			out = append(out, s)
		}
	}
	return out, p.errors
}

func (p *Parser) declaration() ast.Stmt {
	defer func() {
		if recover() != nil {
			p.synchronize()
		}
	}()

	if p.match(token.LET) {
		return p.varDeclaration()
	}
	if p.match(token.FUNC) {
		return p.functionDeclaration()
	}
	if p.match(token.HASH) {
		return p.includeDeclaration()
	}
	return p.statement()
}

func (p *Parser) varDeclaration() ast.Stmt {
	name := p.consume(token.IDENTIFIER, "Expected variable name")
	var init ast.Expr
	if p.match(token.EQUAL) {
		init = p.expression()
	}
	p.consumeOptional(token.SEMICOLON)
	return ast.VarStmt{Name: name, Initializer: init}
}

func (p *Parser) functionDeclaration() ast.Stmt {
	name := p.consume(token.IDENTIFIER, "Expected function name")
	p.consume(token.LEFT_PAREN, "Expected '(' after function name")
	params := make([]token.Tok, 0)
	if !p.check(token.RIGHT_PAREN) {
		for {
			params = append(params, p.consume(token.IDENTIFIER, "Expected parameter name"))
			if !p.match(token.COMMA) {
				break
			}
		}
	}
	p.consume(token.RIGHT_PAREN, "Expected ')' after parameters")
	p.consume(token.LEFT_BRACE, "Expected '{' before function body")
	body := p.block()
	return ast.FunctionStmt{Name: name, Params: params, Body: body}
}

func (p *Parser) includeDeclaration() ast.Stmt {
	if !p.match(token.IDENTIFIER) || p.previous().Lexeme != "include" {
		p.error("Expected 'include' after '#'")
		return nil
	}
	path := p.consume(token.STRING, "Expected file path string")
	return ast.IncludeStmt{Path: path}
}

func (p *Parser) statement() ast.Stmt {
	if p.match(token.IF) {
		return p.ifStatement()
	}
	if p.match(token.WHILE) {
		return p.whileStatement()
	}
	if p.match(token.FOR) {
		return p.forStatement()
	}
	if p.match(token.SWITCH) {
		return p.switchStatement()
	}
	if p.match(token.RETURN) {
		return p.returnStatement()
	}
	if p.match(token.BREAK) {
		p.consumeOptional(token.SEMICOLON)
		return ast.BreakStmt{}
	}
	if p.match(token.CONTINUE) {
		p.consumeOptional(token.SEMICOLON)
		return ast.ContinueStmt{}
	}
	if p.match(token.LEFT_BRACE) {
		return ast.BlockStmt{Statements: p.block()}
	}
	return p.expressionStatement()
}

func (p *Parser) ifStatement() ast.Stmt {
	p.consume(token.LEFT_PAREN, "Expected '(' after 'if'")
	cond := p.expression()
	p.consume(token.RIGHT_PAREN, "Expected ')' after if condition")
	then := p.statement()
	var els ast.Stmt
	if p.match(token.ELSE) {
		els = p.statement()
	}
	return ast.IfStmt{Condition: cond, ThenBranch: then, ElseBranch: els}
}

func (p *Parser) whileStatement() ast.Stmt {
	p.consume(token.LEFT_PAREN, "Expected '(' after 'while'")
	cond := p.expression()
	p.consume(token.RIGHT_PAREN, "Expected ')' after while condition")
	return ast.WhileStmt{Condition: cond, Body: p.statement()}
}

func (p *Parser) forStatement() ast.Stmt {
	p.consume(token.LEFT_PAREN, "Expected '(' after 'for'")
	if p.check(token.LET) {
		cp := p.current
		p.advance()
		first := p.consume(token.IDENTIFIER, "Expected identifier")
		if p.match(token.COMMA) {
			second := p.consume(token.IDENTIFIER, "Expected second identifier")
			p.consume(token.OF, "Expected 'of' in for-of loop")
			it := p.expression()
			p.consume(token.RIGHT_PAREN, "Expected ')' after for-of")
			return ast.ForOfStmt{Index: &first, Value: second, Iterable: it, Body: p.statement()}
		}
		if p.match(token.OF) {
			it := p.expression()
			p.consume(token.RIGHT_PAREN, "Expected ')' after for-of")
			return ast.ForOfStmt{Value: first, Iterable: it, Body: p.statement()}
		}
		p.current = cp
	}
	var init ast.Stmt
	if p.match(token.SEMICOLON) {
		init = nil
	} else if p.match(token.LET) {
		init = p.varDeclaration()
	} else {
		init = p.expressionStatement()
	}
	var cond ast.Expr
	if !p.check(token.SEMICOLON) {
		cond = p.expression()
	}
	p.consume(token.SEMICOLON, "Expected ';' after loop condition")
	var inc ast.Expr
	if !p.check(token.RIGHT_PAREN) {
		inc = p.expression()
	}
	p.consume(token.RIGHT_PAREN, "Expected ')' after for clauses")
	return ast.ForStmt{Initializer: init, Condition: cond, Increment: inc, Body: p.statement()}
}

func (p *Parser) switchStatement() ast.Stmt {
	p.consume(token.LEFT_PAREN, "Expected '(' after 'switch'")
	expr := p.expression()
	p.consume(token.RIGHT_PAREN, "Expected ')' after switch expression")
	p.consume(token.LEFT_BRACE, "Expected '{' after switch")
	var cases []ast.SwitchCase
	for !p.check(token.RIGHT_BRACE) && !p.isAtEnd() {
		if p.match(token.CASE) {
			val := p.expression()
			p.consume(token.COLON, "Expected ':' after case value")
			var stmts []ast.Stmt
			for !p.check(token.CASE) && !p.check(token.DEFAULT) && !p.check(token.RIGHT_BRACE) && !p.isAtEnd() {
				stmts = append(stmts, p.statement())
			}
			cases = append(cases, ast.SwitchCase{Value: val, Statements: stmts, IsDefault: false})
		} else if p.match(token.DEFAULT) {
			p.consume(token.COLON, "Expected ':' after 'default'")
			var stmts []ast.Stmt
			for !p.check(token.CASE) && !p.check(token.DEFAULT) && !p.check(token.RIGHT_BRACE) && !p.isAtEnd() {
				stmts = append(stmts, p.statement())
			}
			cases = append(cases, ast.SwitchCase{Statements: stmts, IsDefault: true})
		} else {
			p.error("Expected 'case' or 'default' in switch")
			break
		}
	}
	p.consume(token.RIGHT_BRACE, "Expected '}' after switch cases")
	return ast.SwitchStmt{Expression: expr, Cases: cases}
}

func (p *Parser) returnStatement() ast.Stmt {
	var v ast.Expr
	if !p.check(token.SEMICOLON) && !p.isAtEnd() {
		v = p.expression()
	}
	p.consumeOptional(token.SEMICOLON)
	return ast.ReturnStmt{Value: v}
}

func (p *Parser) expressionStatement() ast.Stmt {
	e := p.expression()
	p.consumeOptional(token.SEMICOLON)
	return ast.ExprStmt{Expression: e}
}

func (p *Parser) block() []ast.Stmt {
	var stmts []ast.Stmt
	for !p.check(token.RIGHT_BRACE) && !p.isAtEnd() {
		stmts = append(stmts, p.declaration())
	}
	p.consume(token.RIGHT_BRACE, "Expected '}' after block")
	return stmts
}

func (p *Parser) expression() ast.Expr { return p.assignment() }

func (p *Parser) assignment() ast.Expr {
	expr := p.logicalOr()
	if p.match(token.EQUAL, token.PLUS_EQUAL, token.MINUS_EQUAL, token.STAR_EQUAL, token.SLASH_EQUAL, token.PERCENT_EQUAL) {
		op := p.previous()
		val := p.assignment()
		switch e := expr.(type) {
		case ast.IdentifierExpr:
			return ast.AssignExpr{Name: e, Operator: op, Value: val}
		case ast.GetExpr:
			return ast.SetExpr{Object: e.Object, Name: e.Name, Operator: op, Value: val}
		case ast.IndexExpr:
			return ast.IndexSetExpr{Object: e.Object, Index: e.Index, Operator: op, Value: val}
		default:
			p.error("Invalid assignment target")
		}
	}
	return expr
}

func (p *Parser) logicalOr() ast.Expr {
	expr := p.logicalAnd()
	for p.match(token.PIPE_PIPE) {
		op := p.previous()
		expr = ast.BinaryExpr{Left: expr, Operator: op, Right: p.logicalAnd()}
	}
	return expr
}

func (p *Parser) logicalAnd() ast.Expr {
	expr := p.equality()
	for p.match(token.AMPERSAND_AMPERSAND) {
		op := p.previous()
		expr = ast.BinaryExpr{Left: expr, Operator: op, Right: p.equality()}
	}
	return expr
}

func (p *Parser) equality() ast.Expr {
	expr := p.comparison()
	for p.match(token.EQUAL_EQUAL, token.BANG_EQUAL) {
		op := p.previous()
		expr = ast.BinaryExpr{Left: expr, Operator: op, Right: p.comparison()}
	}
	return expr
}

func (p *Parser) comparison() ast.Expr {
	expr := p.addition()
	for p.match(token.GREATER, token.GREATER_EQUAL, token.LESS, token.LESS_EQUAL) {
		op := p.previous()
		expr = ast.BinaryExpr{Left: expr, Operator: op, Right: p.addition()}
	}
	return expr
}

func (p *Parser) addition() ast.Expr {
	expr := p.multiplication()
	for p.match(token.PLUS, token.MINUS) {
		op := p.previous()
		expr = ast.BinaryExpr{Left: expr, Operator: op, Right: p.multiplication()}
	}
	return expr
}

func (p *Parser) multiplication() ast.Expr {
	expr := p.unary()
	for p.match(token.STAR, token.SLASH, token.PERCENT) {
		op := p.previous()
		expr = ast.BinaryExpr{Left: expr, Operator: op, Right: p.unary()}
	}
	return expr
}

func (p *Parser) unary() ast.Expr {
	if p.match(token.BANG, token.MINUS, token.PLUS) {
		op := p.previous()
		return ast.UnaryExpr{Operator: op, Right: p.unary()}
	}
	if p.match(token.PLUS_PLUS, token.MINUS_MINUS) {
		op := p.previous()
		return ast.PrefixExpr{Operator: op, Expr: p.unary()}
	}
	return p.postfix()
}

func (p *Parser) postfix() ast.Expr {
	expr := p.call()
	if p.match(token.PLUS_PLUS, token.MINUS_MINUS) {
		return ast.PostfixExpr{Expr: expr, Operator: p.previous()}
	}
	return expr
}

func (p *Parser) call() ast.Expr {
	expr := p.primary()
	for {
		if p.match(token.LEFT_PAREN) {
			expr = p.finishCall(expr)
		} else if p.match(token.DOT) {
			expr = ast.GetExpr{Object: expr, Name: p.consume(token.IDENTIFIER, "Expected property name after '.")}
		} else if p.match(token.LEFT_BRACKET) {
			idx := p.expression()
			p.consume(token.RIGHT_BRACKET, "Expected ']' after index")
			expr = ast.IndexExpr{Object: expr, Index: idx}
		} else {
			break
		}
	}
	return expr
}

func (p *Parser) finishCall(callee ast.Expr) ast.Expr {
	args := []ast.Expr{}
	if !p.check(token.RIGHT_PAREN) {
		for {
			args = append(args, p.expression())
			if !p.match(token.COMMA) {
				break
			}
		}
	}
	p.consume(token.RIGHT_PAREN, "Expected ')' after arguments")
	return ast.CallExpr{Callee: callee, Args: args}
}

func (p *Parser) primary() ast.Expr {
	switch {
	case p.match(token.TRUE):
		return ast.LiteralExpr{Value: true}
	case p.match(token.FALSE):
		return ast.LiteralExpr{Value: false}
	case p.match(token.NULL):
		return ast.LiteralExpr{Value: nil}
	case p.match(token.THIS):
		return ast.ThisExpr{}
	case p.match(token.NUMBER, token.STRING):
		return ast.LiteralExpr{Value: p.previous().Literal}
	case p.match(token.IDENTIFIER):
		return ast.IdentifierExpr{Name: p.previous()}
	case p.match(token.LEFT_PAREN):
		e := p.expression()
		p.consume(token.RIGHT_PAREN, "Expected ')' after expression")
		return e
	case p.match(token.LEFT_BRACKET):
		return p.arrayLiteral()
	case p.match(token.LEFT_BRACE):
		return p.objectLiteral()
	case p.match(token.FUNC):
		return p.functionExpression()
	}
	p.error("Expected expression")
	panic("parse error")
}

func (p *Parser) arrayLiteral() ast.Expr {
	el := []ast.Expr{}
	if !p.check(token.RIGHT_BRACKET) {
		for {
			el = append(el, p.expression())
			if !p.match(token.COMMA) {
				break
			}
		}
	}
	p.consume(token.RIGHT_BRACKET, "Expected ']' after array elements")
	return ast.ArrayExpr{Elements: el}
}

func (p *Parser) objectLiteral() ast.Expr {
	props := []ast.ObjectProperty{}
	if !p.check(token.RIGHT_BRACE) {
		for {
			key := p.consume(token.IDENTIFIER, "Expected property name")
			if p.check(token.LEFT_PAREN) {
				p.advance()
				params := []token.Tok{}
				if !p.check(token.RIGHT_PAREN) {
					for {
						params = append(params, p.consume(token.IDENTIFIER, "Expected parameter name"))
						if !p.match(token.COMMA) {
							break
						}
					}
				}
				p.consume(token.RIGHT_PAREN, "Expected ')' after parameters")
				p.consume(token.LEFT_BRACE, "Expected '{' before method body")
				props = append(props, ast.ObjectProperty{Key: key, Value: ast.FunctionExpr{Params: params, Body: p.block()}})
			} else {
				p.consume(token.COLON, "Expected ':' after property name")
				props = append(props, ast.ObjectProperty{Key: key, Value: p.expression()})
			}
			if !p.match(token.COMMA) {
				break
			}
		}
	}
	p.consume(token.RIGHT_BRACE, "Expected '}' after object properties")
	return ast.ObjectExpr{Properties: props}
}

func (p *Parser) functionExpression() ast.Expr {
	p.consume(token.LEFT_PAREN, "Expected '(' after 'func'")
	params := []token.Tok{}
	if !p.check(token.RIGHT_PAREN) {
		for {
			params = append(params, p.consume(token.IDENTIFIER, "Expected parameter name"))
			if !p.match(token.COMMA) {
				break
			}
		}
	}
	p.consume(token.RIGHT_PAREN, "Expected ')' after parameters")
	p.consume(token.LEFT_BRACE, "Expected '{' before function body")
	return ast.FunctionExpr{Params: params, Body: p.block()}
}

func (p *Parser) match(types ...token.Type) bool {
	for _, t := range types {
		if p.check(t) {
			p.advance()
			return true
		}
	}
	return false
}

func (p *Parser) check(t token.Type) bool {
	if p.isAtEnd() {
		return false
	}
	return p.peek().Type == t
}

func (p *Parser) advance() token.Tok {
	if !p.isAtEnd() {
		p.current++
	}
	return p.previous()
}

func (p *Parser) isAtEnd() bool { return p.peek().Type == token.EOF }

func (p *Parser) peek() token.Tok     { return p.tokens[p.current] }
func (p *Parser) previous() token.Tok { return p.tokens[p.current-1] }

func (p *Parser) consume(t token.Type, msg string) token.Tok {
	if p.check(t) {
		return p.advance()
	}
	p.error(msg)
	panic("parse error")
}

func (p *Parser) consumeOptional(t token.Type) bool {
	if p.check(t) {
		p.advance()
		return true
	}
	return false
}

func (p *Parser) error(msg string) {
	tok := p.peek()
	p.errors = append(p.errors, fmt.Sprintf("[Line %d, Col %d] Error at '%s': %s",
		tok.Line, tok.Column, tok.Lexeme, msg))
}

func (p *Parser) synchronize() {
	p.advance()
	for !p.isAtEnd() {
		if p.previous().Type == token.SEMICOLON {
			return
		}
		switch p.peek().Type {
		case token.FUNC, token.LET, token.FOR, token.IF, token.WHILE, token.RETURN:
			return
		}
		p.advance()
	}
}
