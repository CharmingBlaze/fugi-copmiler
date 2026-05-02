package ast

import "github.com/fuji/compiler/internal/token"

type Node interface{ node() }

type Expr interface {
	Node
	expr()
}

type Stmt interface {
	Node
	stmt()
}

type BinaryExpr struct {
	Left     Expr
	Operator token.Tok
	Right    Expr
}

type UnaryExpr struct {
	Operator token.Tok
	Right    Expr
}

type LiteralExpr struct{ Value any }

type IdentifierExpr struct{ Name token.Tok }

type AssignExpr struct {
	Name     Expr
	Operator token.Tok
	Value    Expr
}

type CallExpr struct {
	Callee Expr
	Args   []Expr
}

type GetExpr struct {
	Object Expr
	Name   token.Tok
}

type SetExpr struct {
	Object   Expr
	Name     token.Tok
	Operator token.Tok
	Value    Expr
}

type IndexExpr struct {
	Object Expr
	Index  Expr
}

type IndexSetExpr struct {
	Object   Expr
	Index    Expr
	Operator token.Tok
	Value    Expr
}

type ArrayExpr struct{ Elements []Expr }

type ObjectExpr struct{ Properties []ObjectProperty }

type ObjectProperty struct {
	Key   token.Tok
	Value Expr
}

type FunctionExpr struct {
	Params []token.Tok
	Body   []Stmt
}

type ThisExpr struct{}

type PostfixExpr struct {
	Expr     Expr
	Operator token.Tok
}

type PrefixExpr struct {
	Operator token.Tok
	Expr     Expr
}

type ExprStmt struct{ Expression Expr }

type VarStmt struct {
	Name        token.Tok
	Initializer Expr
}

type BlockStmt struct{ Statements []Stmt }

type IfStmt struct {
	Condition  Expr
	ThenBranch Stmt
	ElseBranch Stmt
}

type WhileStmt struct {
	Condition Expr
	Body      Stmt
}

type ForStmt struct {
	Initializer Stmt
	Condition   Expr
	Increment   Expr
	Body        Stmt
}

type ForOfStmt struct {
	Index    *token.Tok
	Value    token.Tok
	Iterable Expr
	Body     Stmt
}

type SwitchStmt struct {
	Expression Expr
	Cases      []SwitchCase
}

type SwitchCase struct {
	Value      Expr
	Statements []Stmt
	IsDefault  bool
}

type BreakStmt struct{}

type ContinueStmt struct{}

type ReturnStmt struct{ Value Expr }

type FunctionStmt struct {
	Name   token.Tok
	Params []token.Tok
	Body   []Stmt
}

type IncludeStmt struct{ Path token.Tok }

func (BinaryExpr) node()     {}
func (UnaryExpr) node()      {}
func (LiteralExpr) node()    {}
func (IdentifierExpr) node() {}
func (AssignExpr) node()     {}
func (CallExpr) node()       {}
func (GetExpr) node()        {}
func (SetExpr) node()        {}
func (IndexExpr) node()      {}
func (IndexSetExpr) node()   {}
func (ArrayExpr) node()      {}
func (ObjectExpr) node()     {}
func (FunctionExpr) node()   {}
func (ThisExpr) node()       {}
func (PostfixExpr) node()    {}
func (PrefixExpr) node()     {}
func (ExprStmt) node()       {}
func (VarStmt) node()        {}
func (BlockStmt) node()      {}
func (IfStmt) node()         {}
func (WhileStmt) node()      {}
func (ForStmt) node()        {}
func (ForOfStmt) node()      {}
func (SwitchStmt) node()     {}
func (BreakStmt) node()      {}
func (ContinueStmt) node()   {}
func (ReturnStmt) node()     {}
func (FunctionStmt) node()   {}
func (IncludeStmt) node()    {}

func (BinaryExpr) expr()     {}
func (UnaryExpr) expr()      {}
func (LiteralExpr) expr()    {}
func (IdentifierExpr) expr() {}
func (AssignExpr) expr()     {}
func (CallExpr) expr()       {}
func (GetExpr) expr()        {}
func (SetExpr) expr()        {}
func (IndexExpr) expr()      {}
func (IndexSetExpr) expr()   {}
func (ArrayExpr) expr()      {}
func (ObjectExpr) expr()     {}
func (FunctionExpr) expr()   {}
func (ThisExpr) expr()       {}
func (PostfixExpr) expr()    {}
func (PrefixExpr) expr()     {}

func (ExprStmt) stmt()     {}
func (VarStmt) stmt()      {}
func (BlockStmt) stmt()    {}
func (IfStmt) stmt()       {}
func (WhileStmt) stmt()    {}
func (ForStmt) stmt()      {}
func (ForOfStmt) stmt()    {}
func (SwitchStmt) stmt()   {}
func (BreakStmt) stmt()    {}
func (ContinueStmt) stmt() {}
func (ReturnStmt) stmt()   {}
func (FunctionStmt) stmt() {}
func (IncludeStmt) stmt()  {}
