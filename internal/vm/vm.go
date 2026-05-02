package vm

import (
	"io"
	mathrand "math/rand"
	"os"
	"sync"
	"time"

	"github.com/fuji/compiler/internal/rt"
)

const stackMax = 256
const framesMax = 64

// Debug enables VM instruction tracing.
var Debug bool

// ErrOut is where runtime errors are written (defaults to stderr).
var ErrOut io.Writer = os.Stderr

var errOut = ErrOut

type frame struct {
	closure *rt.Closure
	ip      int
	slots   int
}

// timerSlot is used by setTimeout / setInterval; stop() signals the waiter goroutine.
type timerSlot struct {
	stopOnce sync.Once
	done     chan struct{}
}

func newTimerSlot() *timerSlot {
	return &timerSlot{done: make(chan struct{})}
}

func (s *timerSlot) stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() { close(s.done) })
}

// VM executes Fuji bytecode.
type VM struct {
	frames       []frame
	frameCount   int
	stack        []rt.Value
	stackTop     int
	globals      map[string]rt.Value
	openUpvalues *rt.Upvalue

	programStart time.Time
	lastFrame    time.Time
	rng          *mathrand.Rand

	callbackMu       sync.Mutex
	pendingCallbacks []*rt.Closure

	timerMu     sync.Mutex
	nextTimerID int64
	timerSlots  map[int64]*timerSlot

	// AllowFileIO gates readFile/writeFile/appendFile/deleteFile (default true in New).
	AllowFileIO bool

	// SandboxRoot, when non-empty, requires every file-builtin path to resolve under this directory (filepath.Abs + filepath.Rel).
	SandboxRoot string

	// nativeArgBuf is reused for small native calls to avoid per-call []rt.Value allocation.
	nativeArgBuf []rt.Value
}

type Result int

const (
	OK Result = iota
	CompileError
	RuntimeError
)

func New() *VM {
	now := time.Now()
	vm := &VM{
		frames:       make([]frame, framesMax),
		stack:        make([]rt.Value, stackMax),
		globals:      make(map[string]rt.Value),
		frameCount:   0,
		programStart: now,
		lastFrame:    now,
		rng:          mathrand.New(mathrand.NewSource(now.UnixNano())),
		AllowFileIO:  true,
		nativeArgBuf: make([]rt.Value, 32),
	}
	vm.defineNatives()
	return vm
}

func (vm *VM) Run(fn *rt.Function) (res Result) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(stackOverflowPanic); ok {
				res = RuntimeError
			} else {
				panic(r)
			}
		}
	}()
	vm.push(rt.NewClosure(fn))
	if !vm.call(vm.pop().(*rt.Closure), 0) {
		return RuntimeError
	}
	return vm.run()
}

func (vm *VM) run() Result {
	for {
		switch vm.execStep() {
		case execContinue:
		case execHalt:
			return OK
		case execError:
			return RuntimeError
		}
	}
}
