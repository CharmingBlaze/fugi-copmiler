package codegen

import (
	"fmt"

	"github.com/fuji/compiler/internal/ast"
	"github.com/fuji/compiler/internal/bytecode"
	"github.com/fuji/compiler/internal/rt"
	"github.com/fuji/compiler/internal/token"
)

type FunctionType int

const (
	TYPE_SCRIPT FunctionType = iota
	TYPE_FUNCTION
	TYPE_METHOD
)

type Local struct {
	Name       string
	Depth      int
	IsCaptured bool
}

type upDesc struct {
	Index   byte
	IsLocal bool
}

type Compiler struct {
	fn         *rt.Function
	fnType     FunctionType
	enclosing  *Compiler
	locals     []Local
	scopeDepth int
	upvalues   []upDesc
	errors     []string
	loopStart  []int
	breakStack [][]int // pending forward jumps per loop / for-of / switch (each break appends)
}

func NewCompiler(ft FunctionType) *Compiler {
	c := &Compiler{
		fn:         rt.NewFunction(),
		fnType:     ft,
		locals:     make([]Local, 0, 256),
		scopeDepth: 0,
		upvalues:   make([]upDesc, 0),
		errors:     make([]string, 0),
		loopStart:  make([]int, 0),
		breakStack: make([][]int, 0),
	}
	c.locals = append(c.locals, Local{Name: "", Depth: 0, IsCaptured: false})
	return c
}

func (c *Compiler) Compile(stmts []ast.Stmt) (*rt.Function, []string) {
	for _, s := range stmts {
		c.compileStmt(s)
	}
	c.emitReturn()
	if len(c.errors) == 0 {
		optimizeChunksRec(c.fn)
	}
	return c.fn, c.errors
}

func optimizeChunksRec(fn *rt.Function) {
	fn.Chunk.PeepholeOptimize()
	for _, v := range fn.Chunk.Constants {
		if child, ok := v.(*rt.Function); ok {
			optimizeChunksRec(child)
		}
	}
}

func (c *Compiler) error(msg string) {
	c.errors = append(c.errors, "Compile error: "+msg)
}

func (c *Compiler) emitByte(b byte) {
	c.fn.Chunk.Write(b, 1)
}

func (c *Compiler) emitBytes(b1, b2 byte) {
	c.emitByte(b1)
	c.emitByte(b2)
}

func (c *Compiler) emitOp(op bytecode.Op) {
	c.emitByte(byte(op))
}

func (c *Compiler) emitConstant(v rt.Value) {
	c.emitBytes(byte(bytecode.OP_CONSTANT), c.makeConstant(v))
}

func (c *Compiler) makeConstant(v rt.Value) byte {
	idx := c.fn.Chunk.AddConstant(v)
	if idx > 255 {
		c.error("Too many constants in one chunk")
		return 0
	}
	return byte(idx)
}

func (c *Compiler) identifierConstant(name string) byte {
	return c.makeConstant(name)
}

func (c *Compiler) emitJump(op bytecode.Op) int {
	c.emitByte(byte(op))
	c.emitByte(0xff)
	c.emitByte(0xff)
	return len(c.fn.Chunk.Code) - 2
}

func (c *Compiler) patchJump(off int) {
	jump := len(c.fn.Chunk.Code) - off - 2
	if jump > 65535 {
		c.error("Too much code to jump over")
	}
	c.fn.Chunk.Code[off] = byte((jump >> 8) & 0xff)
	c.fn.Chunk.Code[off+1] = byte(jump & 0xff)
}

func (c *Compiler) emitLoop(loopStart int) {
	c.emitByte(byte(bytecode.OP_LOOP))
	off := len(c.fn.Chunk.Code) - loopStart + 2
	if off > 65535 {
		c.error("Loop body too large")
	}
	c.emitByte(byte((off >> 8) & 0xff))
	c.emitByte(byte(off & 0xff))
}

func (c *Compiler) emitReturn() {
	c.emitOp(bytecode.OP_NULL)
	c.emitOp(bytecode.OP_RETURN)
}

func (c *Compiler) pushBreakScope() {
	c.breakStack = append(c.breakStack, nil)
}

func (c *Compiler) popBreakScope() {
	if len(c.breakStack) == 0 {
		return
	}
	i := len(c.breakStack) - 1
	for _, j := range c.breakStack[i] {
		c.patchJump(j)
	}
	c.breakStack = c.breakStack[:i]
}

func (c *Compiler) beginScope() { c.scopeDepth++ }

func (c *Compiler) endScope() {
	c.scopeDepth--
	for len(c.locals) > 0 && c.locals[len(c.locals)-1].Depth > c.scopeDepth {
		if c.locals[len(c.locals)-1].IsCaptured {
			c.emitOp(bytecode.OP_CLOSE_UPVALUE)
		} else {
			c.emitOp(bytecode.OP_POP)
		}
		c.locals = c.locals[:len(c.locals)-1]
	}
}

func (c *Compiler) addLocal(name string) int {
	if len(c.locals) >= 256 {
		c.error("Too many local variables in function")
		return 0
	}
	c.locals = append(c.locals, Local{Name: name, Depth: c.scopeDepth, IsCaptured: false})
	return len(c.locals) - 1
}

func (c *Compiler) resolveLocal(name string) int {
	for i := len(c.locals) - 1; i >= 0; i-- {
		if c.locals[i].Name == name {
			return i
		}
	}
	return -1
}

func (c *Compiler) resolveUpvalue(name string) int {
	if c.enclosing == nil {
		return -1
	}
	loc := c.enclosing.resolveLocal(name)
	if loc != -1 {
		c.enclosing.locals[loc].IsCaptured = true
		return c.addUpvalue(byte(loc), true)
	}
	uv := c.enclosing.resolveUpvalue(name)
	if uv != -1 {
		return c.addUpvalue(byte(uv), false)
	}
	return -1
}

func (c *Compiler) addUpvalue(idx byte, isLocal bool) int {
	for i := range c.upvalues {
		if c.upvalues[i].Index == idx && c.upvalues[i].IsLocal == isLocal {
			return i
		}
	}
	c.upvalues = append(c.upvalues, upDesc{Index: idx, IsLocal: isLocal})
	c.fn.NumUpvalues++
	return len(c.upvalues) - 1
}

func (c *Compiler) compileVariable(name string, set bool) {
	if arg := c.resolveLocal(name); arg != -1 {
		if set {
			c.emitBytes(byte(bytecode.OP_SET_LOCAL), byte(arg))
		} else {
			c.emitBytes(byte(bytecode.OP_GET_LOCAL), byte(arg))
		}
		return
	}
	if arg := c.resolveUpvalue(name); arg != -1 {
		if set {
			c.emitBytes(byte(bytecode.OP_SET_UPVALUE), byte(arg))
		} else {
			c.emitBytes(byte(bytecode.OP_GET_UPVALUE), byte(arg))
		}
		return
	}
	idx := c.identifierConstant(name)
	if set {
		c.emitBytes(byte(bytecode.OP_SET_GLOBAL), idx)
	} else {
		c.emitBytes(byte(bytecode.OP_GET_GLOBAL), idx)
	}
}

func (c *Compiler) compileFunction(name string, params []token.Tok, body []ast.Stmt, ft FunctionType) {
	child := NewCompiler(ft)
	child.enclosing = c
	child.fn.Name = name
	child.fn.Arity = len(params)
	child.fn.Method = ft == TYPE_METHOD

	child.beginScope()
	if ft == TYPE_METHOD {
		// Stack layout after call: receiver, closure, args… — reserve a slot for the
		// closure cell so parameter locals align with OP_GET_LOCAL indices.
		child.addLocal("")
	}
	for _, p := range params {
		child.addLocal(p.Lexeme)
	}
	for _, s := range body {
		child.compileStmt(s)
	}
	child.emitReturn()

	fn := child.fn
	c.errors = append(c.errors, child.errors...)
	c.emitBytes(byte(bytecode.OP_CLOSURE), c.makeConstant(fn))
	for i := 0; i < len(child.upvalues); i++ {
		if child.upvalues[i].IsLocal {
			c.emitByte(1)
		} else {
			c.emitByte(0)
		}
		c.emitByte(child.upvalues[i].Index)
	}
}

func (c *Compiler) compileStmt(s ast.Stmt) {
	switch st := s.(type) {
	case ast.ExprStmt:
		c.compileExpr(st.Expression)
		c.emitOp(bytecode.OP_POP)
	case ast.VarStmt:
		if st.Initializer != nil {
			c.compileExpr(st.Initializer)
		} else {
			c.emitOp(bytecode.OP_NULL)
		}
		if c.scopeDepth > 0 {
			c.addLocal(st.Name.Lexeme)
		} else {
			c.emitBytes(byte(bytecode.OP_DEFINE_GLOBAL), c.identifierConstant(st.Name.Lexeme))
		}
	case ast.BlockStmt:
		c.beginScope()
		for _, inner := range st.Statements {
			c.compileStmt(inner)
		}
		c.endScope()
	case ast.IfStmt:
		c.compileExpr(st.Condition)
		thenJ := c.emitJump(bytecode.OP_JUMP_IF_FALSE)
		c.emitOp(bytecode.OP_POP)
		c.compileStmt(st.ThenBranch)
		if st.ElseBranch != nil {
			elseJ := c.emitJump(bytecode.OP_JUMP)
			c.patchJump(thenJ)
			c.emitOp(bytecode.OP_POP)
			c.compileStmt(st.ElseBranch)
			c.patchJump(elseJ)
		} else {
			c.patchJump(thenJ)
			c.emitOp(bytecode.OP_POP)
		}
	case ast.WhileStmt:
		loop := len(c.fn.Chunk.Code)
		c.loopStart = append(c.loopStart, loop)
		c.compileExpr(st.Condition)
		exitJ := c.emitJump(bytecode.OP_JUMP_IF_FALSE)
		c.emitOp(bytecode.OP_POP)
		c.pushBreakScope()
		c.compileStmt(st.Body)
		c.emitLoop(loop)
		c.patchJump(exitJ)
		c.emitOp(bytecode.OP_POP)
		c.popBreakScope()
		c.loopStart = c.loopStart[:len(c.loopStart)-1]
	case ast.ForStmt:
		c.beginScope()
		if st.Initializer != nil {
			c.compileStmt(st.Initializer)
		}
		loop := len(c.fn.Chunk.Code)
		c.loopStart = append(c.loopStart, loop)
		exitJ := -1
		if st.Condition != nil {
			c.compileExpr(st.Condition)
			exitJ = c.emitJump(bytecode.OP_JUMP_IF_FALSE)
			c.emitOp(bytecode.OP_POP)
		}
		c.pushBreakScope()
		c.compileStmt(st.Body)
		if st.Increment != nil {
			c.compileExpr(st.Increment)
			c.emitOp(bytecode.OP_POP)
		}
		c.emitLoop(loop)
		if exitJ != -1 {
			c.patchJump(exitJ)
			c.emitOp(bytecode.OP_POP)
		}
		c.popBreakScope()
		c.loopStart = c.loopStart[:len(c.loopStart)-1]
		c.endScope()
	case ast.ForOfStmt:
		c.compileForOf(st)
	case ast.SwitchStmt:
		c.compileSwitch(st)
	case ast.ReturnStmt:
		if st.Value != nil {
			c.compileExpr(st.Value)
		} else {
			c.emitOp(bytecode.OP_NULL)
		}
		c.emitOp(bytecode.OP_RETURN)
	case ast.BreakStmt:
		if len(c.breakStack) == 0 {
			c.error("Cannot use 'break' outside of loop or switch")
			return
		}
		i := len(c.breakStack) - 1
		c.breakStack[i] = append(c.breakStack[i], c.emitJump(bytecode.OP_JUMP))
	case ast.ContinueStmt:
		if len(c.loopStart) == 0 {
			c.error("Cannot use 'continue' outside of loop")
			return
		}
		c.emitLoop(c.loopStart[len(c.loopStart)-1])
	case ast.FunctionStmt:
		c.compileFunction(st.Name.Lexeme, st.Params, st.Body, TYPE_FUNCTION)
		if c.scopeDepth > 0 {
			c.addLocal(st.Name.Lexeme)
		} else {
			c.emitBytes(byte(bytecode.OP_DEFINE_GLOBAL), c.identifierConstant(st.Name.Lexeme))
		}
	case ast.IncludeStmt:
		c.error("Internal error: include should be resolved before codegen")
	default:
		c.error(fmt.Sprintf("Unknown statement %T", s))
	}
}

func (c *Compiler) compileForOf(st ast.ForOfStmt) {
	c.beginScope()
	c.compileExpr(st.Iterable)
	it := c.addLocal("__fo_it")
	c.emitConstant(0.0)
	ix := c.addLocal("__fo_i")

	c.emitBytes(byte(bytecode.OP_GET_GLOBAL), c.identifierConstant("keys"))
	c.emitBytes(byte(bytecode.OP_GET_LOCAL), byte(it))
	c.emitBytes(byte(bytecode.OP_CALL), 1)
	ks := c.addLocal("__fo_ks")

	if st.Index != nil {
		c.emitOp(bytecode.OP_NULL)
		c.addLocal(st.Index.Lexeme)
	}
	c.emitOp(bytecode.OP_NULL)
	c.addLocal(st.Value.Lexeme)
	vSlot := c.resolveLocal(st.Value.Lexeme)

	loop := len(c.fn.Chunk.Code)
	c.loopStart = append(c.loopStart, loop)

	c.emitBytes(byte(bytecode.OP_GET_LOCAL), byte(ix))
	c.emitBytes(byte(bytecode.OP_GET_LOCAL), byte(ks))
	c.emitOp(bytecode.OP_LEN)
	c.emitOp(bytecode.OP_LESS)
	exitJ := c.emitJump(bytecode.OP_JUMP_IF_FALSE)
	c.emitOp(bytecode.OP_POP)

	c.emitBytes(byte(bytecode.OP_GET_GLOBAL), c.identifierConstant("__fujiForOfElem"))
	c.emitBytes(byte(bytecode.OP_GET_LOCAL), byte(it))
	c.emitBytes(byte(bytecode.OP_GET_LOCAL), byte(ks))
	c.emitBytes(byte(bytecode.OP_GET_LOCAL), byte(ix))
	c.emitBytes(byte(bytecode.OP_CALL), 3)

	if st.Index != nil {
		idxSlot := c.resolveLocal(st.Index.Lexeme)
		c.emitBytes(byte(bytecode.OP_GET_LOCAL), byte(ks))
		c.emitBytes(byte(bytecode.OP_GET_LOCAL), byte(ix))
		c.emitOp(bytecode.OP_GET_INDEX)
		c.emitBytes(byte(bytecode.OP_SET_LOCAL), byte(idxSlot))
		c.emitOp(bytecode.OP_POP)
	}
	c.emitBytes(byte(bytecode.OP_SET_LOCAL), byte(vSlot))
	c.emitOp(bytecode.OP_POP)

	c.pushBreakScope()
	c.compileStmt(st.Body)

	c.emitBytes(byte(bytecode.OP_GET_LOCAL), byte(ix))
	c.emitConstant(1.0)
	c.emitOp(bytecode.OP_ADD)
	c.emitBytes(byte(bytecode.OP_SET_LOCAL), byte(ix))
	c.emitOp(bytecode.OP_POP)

	c.emitLoop(loop)
	c.patchJump(exitJ)
	c.emitOp(bytecode.OP_POP)
	c.popBreakScope()
	c.loopStart = c.loopStart[:len(c.loopStart)-1]
	c.endScope()
}

func (c *Compiler) compileSwitch(st ast.SwitchStmt) {
	c.beginScope()
	c.compileExpr(st.Expression)
	sw := c.addLocal("__switch__")
	c.pushBreakScope()

	exitJumps := make([]int, 0)
	var def *ast.SwitchCase
	for i := range st.Cases {
		cs := &st.Cases[i]
		if cs.IsDefault {
			def = cs
			continue
		}
		c.emitBytes(byte(bytecode.OP_GET_LOCAL), byte(sw))
		c.compileExpr(cs.Value)
		c.emitOp(bytecode.OP_EQUAL)
		next := c.emitJump(bytecode.OP_JUMP_IF_FALSE)
		c.emitOp(bytecode.OP_POP)
		for _, inner := range cs.Statements {
			c.compileStmt(inner)
		}
		exitJumps = append(exitJumps, c.emitJump(bytecode.OP_JUMP))
		c.patchJump(next)
		c.emitOp(bytecode.OP_POP)
	}
	if def != nil {
		for _, inner := range def.Statements {
			c.compileStmt(inner)
		}
	}
	c.emitOp(bytecode.OP_POP)
	for _, j := range exitJumps {
		c.patchJump(j)
	}
	c.popBreakScope()
	c.endScope()
}

func (c *Compiler) compileExpr(e ast.Expr) {
	switch ex := e.(type) {
	case ast.LiteralExpr:
		c.emitConstant(ex.Value)
	case ast.IdentifierExpr:
		c.compileVariable(ex.Name.Lexeme, false)
	case ast.BinaryExpr:
		c.compileBinary(ex)
	case ast.UnaryExpr:
		if ex.Operator.Type == token.MINUS {
			if n, ok := literalFloat(ex.Right); ok {
				c.emitConstant(-n)
				return
			}
		}
		if ex.Operator.Type == token.BANG {
			if v, ok := literalValue(ex.Right); ok {
				if b, ok := v.(bool); ok {
					c.emitConstant(!b)
					return
				}
			}
		}
		c.compileExpr(ex.Right)
		switch ex.Operator.Type {
		case token.MINUS:
			c.emitOp(bytecode.OP_NEGATE)
		case token.BANG:
			c.emitOp(bytecode.OP_NOT)
		case token.PLUS:
			// unary plus: no-op for numbers; reject non-number at runtime if needed
		default:
			c.error("Bad unary operator")
		}
	case ast.AssignExpr:
		if ex.Operator.Type == token.EQUAL {
			c.compileExpr(ex.Value)
			switch t := ex.Name.(type) {
			case ast.IdentifierExpr:
				c.compileVariable(t.Name.Lexeme, true)
			default:
				c.error("Invalid assignment target")
			}
			return
		}
		switch t := ex.Name.(type) {
		case ast.IdentifierExpr:
			c.compileVariable(t.Name.Lexeme, false)
			c.compileExpr(ex.Value)
			c.emitCompoundOp(ex.Operator.Type)
			c.compileVariable(t.Name.Lexeme, true)
		default:
			c.error("Invalid assignment target")
		}
	case ast.IndexSetExpr:
		if ex.Operator.Type == token.EQUAL {
			c.compileExpr(ex.Object)
			c.compileExpr(ex.Index)
			c.compileExpr(ex.Value)
			c.emitOp(bytecode.OP_SET_INDEX)
			return
		}
		c.compileExpr(ex.Object)
		c.compileExpr(ex.Index)
		c.emitOp(bytecode.OP_DUP2)
		c.emitOp(bytecode.OP_GET_INDEX)
		c.compileExpr(ex.Value)
		c.emitCompoundOp(ex.Operator.Type)
		c.emitOp(bytecode.OP_SET_INDEX)
	case ast.CallExpr:
		c.compileCall(ex)
	case ast.GetExpr:
		c.compileExpr(ex.Object)
		c.emitBytes(byte(bytecode.OP_GET_PROPERTY), c.identifierConstant(ex.Name.Lexeme))
	case ast.SetExpr:
		if ex.Operator.Type == token.EQUAL {
			c.compileExpr(ex.Object)
			c.compileExpr(ex.Value)
			c.emitBytes(byte(bytecode.OP_SET_PROPERTY), c.identifierConstant(ex.Name.Lexeme))
			return
		}
		c.compileExpr(ex.Object)
		c.emitOp(bytecode.OP_DUP)
		c.emitBytes(byte(bytecode.OP_GET_PROPERTY), c.identifierConstant(ex.Name.Lexeme))
		c.compileExpr(ex.Value)
		c.emitCompoundOp(ex.Operator.Type)
		c.emitBytes(byte(bytecode.OP_SET_PROPERTY), c.identifierConstant(ex.Name.Lexeme))
	case ast.IndexExpr:
		c.compileExpr(ex.Object)
		c.compileExpr(ex.Index)
		c.emitOp(bytecode.OP_GET_INDEX)
	case ast.ArrayExpr:
		for _, el := range ex.Elements {
			c.compileExpr(el)
		}
		c.emitBytes(byte(bytecode.OP_BUILD_ARRAY), byte(len(ex.Elements)))
	case ast.ObjectExpr:
		for _, prop := range ex.Properties {
			c.emitConstant(prop.Key.Lexeme)
			switch v := prop.Value.(type) {
			case ast.FunctionExpr:
				c.compileFunction(prop.Key.Lexeme, v.Params, v.Body, TYPE_METHOD)
			default:
				c.compileExpr(prop.Value)
			}
		}
		c.emitBytes(byte(bytecode.OP_BUILD_OBJECT), byte(len(ex.Properties)))
	case ast.FunctionExpr:
		c.compileFunction("", ex.Params, ex.Body, TYPE_FUNCTION)
	case ast.ThisExpr:
		c.emitOp(bytecode.OP_THIS)
	case ast.PostfixExpr:
		c.compileExpr(ex.Expr)
		if ex.Operator.Type == token.PLUS_PLUS {
			c.emitOp(bytecode.OP_INCREMENT)
		} else {
			c.emitOp(bytecode.OP_DECREMENT)
		}
		if id, ok := ex.Expr.(ast.IdentifierExpr); ok {
			c.compileVariable(id.Name.Lexeme, true)
		}
	case ast.PrefixExpr:
		c.compileExpr(ex.Expr)
		if ex.Operator.Type == token.PLUS_PLUS {
			c.emitOp(bytecode.OP_INCREMENT)
		} else {
			c.emitOp(bytecode.OP_DECREMENT)
		}
		if id, ok := ex.Expr.(ast.IdentifierExpr); ok {
			c.compileVariable(id.Name.Lexeme, true)
		}
	default:
		c.error(fmt.Sprintf("Unknown expression %T", e))
	}
}

func (c *Compiler) emitCompoundOp(op token.Type) {
	switch op {
	case token.PLUS_EQUAL:
		c.emitOp(bytecode.OP_ADD)
	case token.MINUS_EQUAL:
		c.emitOp(bytecode.OP_SUBTRACT)
	case token.STAR_EQUAL:
		c.emitOp(bytecode.OP_MULTIPLY)
	case token.SLASH_EQUAL:
		c.emitOp(bytecode.OP_DIVIDE)
	case token.PERCENT_EQUAL:
		c.emitOp(bytecode.OP_MODULO)
	default:
		c.error("Unknown compound assignment operator")
	}
}

func (c *Compiler) compileBinary(ex ast.BinaryExpr) {
	switch ex.Operator.Type {
	case token.AMPERSAND_AMPERSAND:
		if b, ok := literalBool(ex.Left); ok && !b {
			c.emitConstant(false)
			return
		}
		c.compileExpr(ex.Left)
		j := c.emitJump(bytecode.OP_JUMP_IF_FALSE)
		c.emitOp(bytecode.OP_POP)
		c.compileExpr(ex.Right)
		c.patchJump(j)
		return
	case token.PIPE_PIPE:
		if b, ok := literalBool(ex.Left); ok && b {
			c.emitConstant(true)
			return
		}
		c.compileExpr(ex.Left)
		j := c.emitJump(bytecode.OP_JUMP_IF_TRUE)
		c.emitOp(bytecode.OP_POP)
		c.compileExpr(ex.Right)
		c.patchJump(j)
		return
	}
	if v, ok := c.tryFoldBinary(ex); ok {
		c.emitConstant(v)
		return
	}
	c.compileExpr(ex.Left)
	c.compileExpr(ex.Right)
	switch ex.Operator.Type {
	case token.PLUS:
		c.emitOp(bytecode.OP_ADD)
	case token.MINUS:
		c.emitOp(bytecode.OP_SUBTRACT)
	case token.STAR:
		c.emitOp(bytecode.OP_MULTIPLY)
	case token.SLASH:
		c.emitOp(bytecode.OP_DIVIDE)
	case token.PERCENT:
		c.emitOp(bytecode.OP_MODULO)
	case token.EQUAL_EQUAL:
		c.emitOp(bytecode.OP_EQUAL)
	case token.BANG_EQUAL:
		c.emitOp(bytecode.OP_NOT_EQUAL)
	case token.GREATER:
		c.emitOp(bytecode.OP_GREATER)
	case token.GREATER_EQUAL:
		c.emitOp(bytecode.OP_GREATER_EQUAL)
	case token.LESS:
		c.emitOp(bytecode.OP_LESS)
	case token.LESS_EQUAL:
		c.emitOp(bytecode.OP_LESS_EQUAL)
	default:
		c.error("Unknown binary operator")
	}
}

func (c *Compiler) compileCall(ex ast.CallExpr) {
	if ge, ok := ex.Callee.(ast.GetExpr); ok {
		if ge.Name.Lexeme == "length" && len(ex.Args) == 0 {
			c.compileExpr(ge.Object)
			c.emitOp(bytecode.OP_LEN)
			return
		}
		if ge.Name.Lexeme == "push" && len(ex.Args) == 1 {
			c.emitBytes(byte(bytecode.OP_GET_GLOBAL), c.identifierConstant("push"))
			c.compileExpr(ge.Object)
			c.compileExpr(ex.Args[0])
			c.emitBytes(byte(bytecode.OP_CALL), 2)
			return
		}
		if ge.Name.Lexeme == "pop" && len(ex.Args) == 0 {
			c.emitBytes(byte(bytecode.OP_GET_GLOBAL), c.identifierConstant("pop"))
			c.compileExpr(ge.Object)
			c.emitBytes(byte(bytecode.OP_CALL), 1)
			return
		}
		// Array HOF / reduce: avoid clashing with global `map` (range remap); lower to array_* builtins.
		if ge.Name.Lexeme == "map" && len(ex.Args) == 1 {
			c.emitBytes(byte(bytecode.OP_GET_GLOBAL), c.identifierConstant("array_map"))
			c.compileExpr(ge.Object)
			c.compileExpr(ex.Args[0])
			c.emitBytes(byte(bytecode.OP_CALL), 2)
			return
		}
		if ge.Name.Lexeme == "filter" && len(ex.Args) == 1 {
			c.emitBytes(byte(bytecode.OP_GET_GLOBAL), c.identifierConstant("array_filter"))
			c.compileExpr(ge.Object)
			c.compileExpr(ex.Args[0])
			c.emitBytes(byte(bytecode.OP_CALL), 2)
			return
		}
		if ge.Name.Lexeme == "forEach" && len(ex.Args) == 1 {
			c.emitBytes(byte(bytecode.OP_GET_GLOBAL), c.identifierConstant("array_forEach"))
			c.compileExpr(ge.Object)
			c.compileExpr(ex.Args[0])
			c.emitBytes(byte(bytecode.OP_CALL), 2)
			return
		}
		if ge.Name.Lexeme == "find" && len(ex.Args) == 1 {
			c.emitBytes(byte(bytecode.OP_GET_GLOBAL), c.identifierConstant("array_find"))
			c.compileExpr(ge.Object)
			c.compileExpr(ex.Args[0])
			c.emitBytes(byte(bytecode.OP_CALL), 2)
			return
		}
		if ge.Name.Lexeme == "some" && len(ex.Args) == 1 {
			c.emitBytes(byte(bytecode.OP_GET_GLOBAL), c.identifierConstant("array_some"))
			c.compileExpr(ge.Object)
			c.compileExpr(ex.Args[0])
			c.emitBytes(byte(bytecode.OP_CALL), 2)
			return
		}
		if ge.Name.Lexeme == "every" && len(ex.Args) == 1 {
			c.emitBytes(byte(bytecode.OP_GET_GLOBAL), c.identifierConstant("array_every"))
			c.compileExpr(ge.Object)
			c.compileExpr(ex.Args[0])
			c.emitBytes(byte(bytecode.OP_CALL), 2)
			return
		}
		if ge.Name.Lexeme == "reduce" && len(ex.Args) == 2 {
			c.emitBytes(byte(bytecode.OP_GET_GLOBAL), c.identifierConstant("array_reduce"))
			c.compileExpr(ge.Object)
			c.compileExpr(ex.Args[0])
			c.compileExpr(ex.Args[1])
			c.emitBytes(byte(bytecode.OP_CALL), 3)
			return
		}
		c.compileExpr(ge.Object)
		c.emitOp(bytecode.OP_DUP)
		c.emitBytes(byte(bytecode.OP_GET_PROPERTY), c.identifierConstant(ge.Name.Lexeme))
		for _, a := range ex.Args {
			c.compileExpr(a)
		}
		c.emitBytes(byte(bytecode.OP_CALL), byte(len(ex.Args)))
		return
	}
	c.compileExpr(ex.Callee)
	for _, a := range ex.Args {
		c.compileExpr(a)
	}
	c.emitBytes(byte(bytecode.OP_CALL), byte(len(ex.Args)))
}
