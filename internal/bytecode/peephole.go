package bytecode

// insnSizeAt returns the size in bytes of the instruction starting at offset in ch.Code.
func insnSizeAt(ch *Chunk, offset int) int {
	if offset >= len(ch.Code) {
		return 1
	}
	op := Op(ch.Code[offset])
	switch op {
	case OP_CONSTANT, OP_GET_LOCAL, OP_SET_LOCAL, OP_GET_GLOBAL, OP_DEFINE_GLOBAL, OP_SET_GLOBAL,
		OP_GET_UPVALUE, OP_SET_UPVALUE, OP_GET_PROPERTY, OP_SET_PROPERTY,
		OP_CALL, OP_BUILD_ARRAY, OP_BUILD_OBJECT:
		return 2
	case OP_JUMP, OP_JUMP_IF_FALSE, OP_JUMP_IF_TRUE, OP_LOOP:
		return 3
	case OP_CLOSURE:
		if offset+1 >= len(ch.Code) {
			return 2
		}
		idx := int(ch.Code[offset+1])
		if idx < 0 || idx >= len(ch.Constants) {
			return 2
		}
		fn, ok := ch.Constants[idx].(interface{ UpvalueCount() int })
		if !ok {
			return 2
		}
		return 2 + 2*fn.UpvalueCount()
	default:
		return 1
	}
}

// PeepholeOptimize removes dead constant loads (CONSTANT + POP, and NULL/TRUE/FALSE + POP)
// and rewrites jump/loop offsets for the smaller bytecode layout.
func (ch *Chunk) PeepholeOptimize() {
	if len(ch.Code) != len(ch.Lines) {
		return
	}
	n := len(ch.Code)
	if n == 0 {
		return
	}
	old := ch.Code
	oldL := ch.Lines
	remove := make([]bool, n)
	for i := 0; i < n; {
		if i+2 < n && Op(old[i]) == OP_CONSTANT && Op(old[i+2]) == OP_POP {
			remove[i], remove[i+1], remove[i+2] = true, true, true
			i += 3
			continue
		}
		if i+1 < n {
			op := Op(old[i])
			if (op == OP_NULL || op == OP_TRUE || op == OP_FALSE) && Op(old[i+1]) == OP_POP {
				remove[i], remove[i+1] = true, true
				i += 2
				continue
			}
		}
		i += insnSizeAt(ch, i)
	}

	m := make([]int, n+1)
	acc := 0
	for i := 0; i < n; i++ {
		m[i] = acc
		if !remove[i] {
			acc++
		}
	}
	m[n] = acc

	out := make([]byte, 0, acc)
	outL := make([]int, 0, acc)
	for i := 0; i < n; {
		if remove[i] {
			i++
			continue
		}
		op := Op(old[i])
		switch op {
		case OP_JUMP, OP_JUMP_IF_FALSE, OP_JUMP_IF_TRUE:
			if i+2 >= n {
				out = append(out, old[i])
				outL = append(outL, oldL[i])
				i++
				continue
			}
			rel := int(int16(uint16(old[i+1])<<8 | uint16(old[i+2])))
			oldT := i + 3 + rel
			if oldT < 0 || oldT > n {
				sz := insnSizeAt(ch, i)
				out = append(out, old[i:i+sz]...)
				outL = append(outL, oldL[i:i+sz]...)
				i += sz
				continue
			}
			newI := m[i]
			newT := m[oldT]
			newRel := newT - newI - 3
			if newRel < -32768 || newRel > 32767 {
				sz := insnSizeAt(ch, i)
				out = append(out, old[i:i+sz]...)
				outL = append(outL, oldL[i:i+sz]...)
				i += sz
				continue
			}
			u := uint16(int16(newRel))
			out = append(out, byte(op), byte((u>>8)&0xff), byte(u&0xff))
			outL = append(outL, oldL[i], oldL[i+1], oldL[i+2])
			i += 3
		case OP_LOOP:
			if i+2 >= n {
				out = append(out, old[i])
				outL = append(outL, oldL[i])
				i++
				continue
			}
			oldOff := int(uint16(old[i+1])<<8 | uint16(old[i+2]))
			oldHead := i + 3 - oldOff
			if oldHead < 0 || oldHead > n {
				sz := insnSizeAt(ch, i)
				out = append(out, old[i:i+sz]...)
				outL = append(outL, oldL[i:i+sz]...)
				i += sz
				continue
			}
			newI := m[i]
			newHead := m[oldHead]
			newOff := newI + 3 - newHead
			if newOff < 0 || newOff > 65535 {
				sz := insnSizeAt(ch, i)
				out = append(out, old[i:i+sz]...)
				outL = append(outL, oldL[i:i+sz]...)
				i += sz
				continue
			}
			out = append(out, byte(op), byte((newOff>>8)&0xff), byte(newOff&0xff))
			outL = append(outL, oldL[i], oldL[i+1], oldL[i+2])
			i += 3
		default:
			sz := insnSizeAt(ch, i)
			out = append(out, old[i:i+sz]...)
			outL = append(outL, oldL[i:i+sz]...)
			i += sz
		}
	}
	ch.Code = out
	ch.Lines = outL
}
