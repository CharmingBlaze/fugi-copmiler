package bytecode

import "fmt"

// Chunk is a contiguous bytecode buffer with a constant pool and line map.
type Chunk struct {
	Code      []byte
	Constants []any
	Lines     []int
}

func NewChunk() *Chunk {
	return &Chunk{
		Code:      make([]byte, 0),
		Constants: make([]any, 0),
		Lines:     make([]int, 0),
	}
}

func (c *Chunk) Write(b byte, line int) {
	c.Code = append(c.Code, b)
	c.Lines = append(c.Lines, line)
}

func (c *Chunk) AddConstant(v any) int {
	for i, existing := range c.Constants {
		if constantsEqual(existing, v) {
			return i
		}
	}
	c.Constants = append(c.Constants, v)
	return len(c.Constants) - 1
}

func constantsEqual(a, b any) bool {
	switch xa := a.(type) {
	case string:
		xb, ok := b.(string)
		return ok && xa == xb
	case float64:
		xb, ok := b.(float64)
		return ok && xa == xb
	case bool:
		xb, ok := b.(bool)
		return ok && xa == xb
	case nil:
		return b == nil
	default:
		return a == b
	}
}

func (c *Chunk) Disassemble(name string) {
	fmt.Printf("== %s ==\n", name)
	for offset := 0; offset < len(c.Code); {
		offset = c.DisassembleInstruction(offset)
	}
}

func (c *Chunk) DisassembleInstruction(offset int) int {
	fmt.Printf("%04d ", offset)
	if offset > 0 && c.Lines[offset] == c.Lines[offset-1] {
		fmt.Print("   | ")
	} else {
		fmt.Printf("%4d ", c.Lines[offset])
	}
	op := Op(c.Code[offset])
	switch op {
	case OP_CONSTANT:
		return c.constantInstruction("CONSTANT", offset)
	case OP_GET_LOCAL, OP_SET_LOCAL:
		return c.byteInstruction(OpNames[op], offset)
	case OP_GET_GLOBAL, OP_DEFINE_GLOBAL, OP_SET_GLOBAL:
		return c.constantInstruction(OpNames[op], offset)
	case OP_GET_UPVALUE, OP_SET_UPVALUE:
		return c.byteInstruction(OpNames[op], offset)
	case OP_GET_PROPERTY, OP_SET_PROPERTY:
		return c.constantInstruction(OpNames[op], offset)
	case OP_JUMP, OP_JUMP_IF_FALSE, OP_JUMP_IF_TRUE:
		return c.jumpInstruction(OpNames[op], 1, offset)
	case OP_LOOP:
		return c.jumpInstruction(OpNames[op], -1, offset)
	case OP_CALL:
		return c.byteInstruction(OpNames[op], offset)
	case OP_CLOSURE:
		offset++
		constant := c.Code[offset]
		offset++
		fmt.Printf("%-16s %4d ", "CLOSURE", constant)
		fmt.Printf("%v\n", c.Constants[constant])
		fn := c.Constants[constant]
		type upCount interface{ UpvalueCount() int }
		if f, ok := fn.(upCount); ok {
			for i := 0; i < f.UpvalueCount(); i++ {
				isLocal := c.Code[offset]
				offset++
				index := c.Code[offset]
				offset++
				fmt.Printf("%04d      |                     %s %d\n",
					offset-2, map[byte]string{1: "local", 0: "upvalue"}[isLocal], index)
			}
		}
		return offset
	case OP_BUILD_ARRAY, OP_BUILD_OBJECT:
		return c.byteInstruction(OpNames[op], offset)
	default:
		if n, ok := OpNames[op]; ok {
			fmt.Printf("%s\n", n)
			return offset + 1
		}
		fmt.Printf("Unknown opcode %d\n", op)
		return offset + 1
	}
}

func (c *Chunk) constantInstruction(name string, offset int) int {
	constant := c.Code[offset+1]
	fmt.Printf("%-16s %4d '", name, constant)
	fmt.Printf("%v'\n", c.Constants[constant])
	return offset + 2
}

func (c *Chunk) byteInstruction(name string, offset int) int {
	slot := c.Code[offset+1]
	fmt.Printf("%-16s %4d\n", name, slot)
	return offset + 2
}

func (c *Chunk) jumpInstruction(name string, sign int, offset int) int {
	jump := uint16(c.Code[offset+1])<<8 | uint16(c.Code[offset+2])
	fmt.Printf("%-16s %4d -> %d\n", name, offset, offset+3+sign*int(jump))
	return offset + 3
}
