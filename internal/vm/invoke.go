package vm

import (
	"github.com/fuji/compiler/internal/rt"
)

// flushPendingCallbacks runs closures queued from other goroutines (timers) before each opcode.
func (vm *VM) flushPendingCallbacks() {
	for {
		vm.callbackMu.Lock()
		if len(vm.pendingCallbacks) == 0 {
			vm.callbackMu.Unlock()
			return
		}
		batch := vm.pendingCallbacks
		vm.pendingCallbacks = nil
		vm.callbackMu.Unlock()
		for _, cl := range batch {
			if _, ok := vm.invokeClosure(cl, nil); !ok {
				return
			}
		}
	}
}

func (vm *VM) enqueueCallback(cl *rt.Closure) {
	vm.callbackMu.Lock()
	vm.pendingCallbacks = append(vm.pendingCallbacks, cl)
	vm.callbackMu.Unlock()
}

// invokeClosure runs a Fuji closure synchronously on this VM's interpreter stack.
// len(args) must equal cl.Function.Arity. On error, frames and stack depth are restored.
func (vm *VM) invokeClosure(cl *rt.Closure, args []rt.Value) (rt.Value, bool) {
	if cl == nil {
		vm.runtimeError("invokeClosure: null closure")
		return nil, false
	}
	if len(args) != cl.Function.Arity {
		vm.runtimeError("Expected %d arguments but got %d", cl.Function.Arity, len(args))
		return nil, false
	}
	savedTop := vm.stackTop
	savedFrames := vm.frameCount

	vm.push(cl)
	for _, a := range args {
		vm.push(a)
	}
	if !vm.call(cl, len(args)) {
		vm.stackTop = savedTop
		return nil, false
	}
	for vm.frameCount > savedFrames {
		switch vm.execStep() {
		case execContinue:
		case execHalt:
			vm.runtimeError("unexpected halt during nested invoke")
			vm.frameCount = savedFrames
			vm.stackTop = savedTop
			return nil, false
		case execError:
			vm.frameCount = savedFrames
			vm.stackTop = savedTop
			return nil, false
		}
	}
	if vm.stackTop != savedTop+1 {
		vm.runtimeError("internal VM error: invoke stack mismatch (top=%d want=%d)", vm.stackTop, savedTop+1)
		vm.stackTop = savedTop
		return nil, false
	}
	return vm.pop(), true
}
