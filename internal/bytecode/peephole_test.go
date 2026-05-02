package bytecode

import "testing"

func TestPeepholeConstantPop(t *testing.T) {
	ch := NewChunk()
	// CONSTANT 0 then POP — dead load
	ch.Write(byte(OP_CONSTANT), 1)
	ch.Write(0, 1)
	ch.Write(byte(OP_POP), 1)
	ch.PeepholeOptimize()
	if len(ch.Code) != 0 {
		t.Fatalf("expected empty code, got %v", ch.Code)
	}
}

func TestPeepholeJumpRelink(t *testing.T) {
	ch := NewChunk()
	// CONSTANT 0, POP (removed), JUMP +3 to target OP_TRUE (skip middle)
	line := 1
	ch.Write(byte(OP_CONSTANT), line)
	ch.Write(0, line) // const index 0 -> 1.0
	ch.Write(byte(OP_POP), line)
	// JUMP offset: from after jump instr to OP_TRUE at index 6 -> offset 3
	ch.Write(byte(OP_JUMP), line)
	ch.Write(0, line)
	ch.Write(1, line) // rel=1: skip OP_NULL, land on OP_TRUE after removal
	ch.Write(byte(OP_NULL), line)
	ch.Write(byte(OP_TRUE), line)
	ch.Constants = []any{1.0}
	if len(ch.Code) != len(ch.Lines) {
		t.Fatal("chunk invariant")
	}
	ch.PeepholeOptimize()
	// After removal: JUMP at 0, operand should skip 0 bytes to land on OP_TRUE at new index 1
	if len(ch.Code) < 3 {
		t.Fatalf("code too short: %v", ch.Code)
	}
	if Op(ch.Code[0]) != OP_JUMP {
		t.Fatalf("expected JUMP first, got %v", ch.Code)
	}
	off := int(int16(uint16(ch.Code[1])<<8 | uint16(ch.Code[2])))
	if off != 1 {
		t.Fatalf("expected rel jump 1 to skip OP_NULL, got %d code=%v", off, ch.Code)
	}
}
