package vm

import (
	"fmt"
	"time"

	"github.com/fuji/compiler/internal/rt"
)

func (vm *VM) registerTimerNatives() {
	vm.globals["setTimeout"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 2 || rt.KindOf(args[0]) != rt.ValClosure || rt.KindOf(args[1]) != rt.ValNumber {
			return nil, fmt.Errorf("setTimeout(fn, ms) requires a function and a number (milliseconds)")
		}
		cl := args[0].(*rt.Closure)
		if cl.Function.Arity != 0 {
			return nil, fmt.Errorf("setTimeout: callback must take 0 arguments")
		}
		ms := args[1].(float64)
		if ms < 0 {
			return nil, fmt.Errorf("setTimeout: ms must be >= 0")
		}
		id, slot := vm.allocTimerSlot()
		d := time.Duration(ms) * time.Millisecond
		go func() {
			select {
			case <-time.After(d):
				vm.enqueueCallback(cl)
				vm.freeTimerSlot(id)
			case <-slot.done:
				vm.freeTimerSlot(id)
			}
		}()
		return float64(id), nil
	})

	vm.globals["setInterval"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 2 || rt.KindOf(args[0]) != rt.ValClosure || rt.KindOf(args[1]) != rt.ValNumber {
			return nil, fmt.Errorf("setInterval(fn, ms) requires a function and a number (milliseconds)")
		}
		cl := args[0].(*rt.Closure)
		if cl.Function.Arity != 0 {
			return nil, fmt.Errorf("setInterval: callback must take 0 arguments")
		}
		ms := args[1].(float64)
		if ms < 0 {
			return nil, fmt.Errorf("setInterval: ms must be >= 0")
		}
		id, slot := vm.allocTimerSlot()
		d := time.Duration(ms) * time.Millisecond
		go func() {
			for {
				select {
				case <-time.After(d):
					vm.enqueueCallback(cl)
				case <-slot.done:
					vm.freeTimerSlot(id)
					return
				}
			}
		}()
		return float64(id), nil
	})

	vm.globals["clearTimeout"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 1 || rt.KindOf(args[0]) != rt.ValNumber {
			return nil, fmt.Errorf("clearTimeout(id) requires a number id")
		}
		vm.cancelTimerID(int64(args[0].(float64)))
		return nil, nil
	})

	vm.globals["clearInterval"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 1 || rt.KindOf(args[0]) != rt.ValNumber {
			return nil, fmt.Errorf("clearInterval(id) requires a number id")
		}
		vm.cancelTimerID(int64(args[0].(float64)))
		return nil, nil
	})
}

func (vm *VM) allocTimerSlot() (int64, *timerSlot) {
	vm.timerMu.Lock()
	defer vm.timerMu.Unlock()
	if vm.timerSlots == nil {
		vm.timerSlots = make(map[int64]*timerSlot)
	}
	id := vm.nextTimerID
	vm.nextTimerID++
	slot := newTimerSlot()
	vm.timerSlots[id] = slot
	return id, slot
}

func (vm *VM) freeTimerSlot(id int64) {
	vm.timerMu.Lock()
	defer vm.timerMu.Unlock()
	delete(vm.timerSlots, id)
}

func (vm *VM) cancelTimerID(id int64) {
	vm.timerMu.Lock()
	slot, ok := vm.timerSlots[id]
	if ok {
		delete(vm.timerSlots, id)
	}
	vm.timerMu.Unlock()
	if ok {
		slot.stop()
	}
}
