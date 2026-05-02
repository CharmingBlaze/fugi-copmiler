package main

import (
	"bufio"
	"fmt"
	"os"
	"runtime"
	"runtime/pprof"
	"strings"

	"github.com/fuji/compiler/internal/driver"
	"github.com/fuji/compiler/internal/vm"
)

func main() {
	if len(os.Args) == 1 {
		repl()
		return
	}
	args := os.Args[1:]
	debug := false
	profile := false
	memProfile := false
	noFileIO := false
	sandboxRoot := ""
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		arg := args[0]
		switch arg {
		case "--debug":
			debug = true
		case "--profile":
			profile = true
		case "--memprofile":
			memProfile = true
		case "--no-file-io":
			noFileIO = true
		default:
			if strings.HasPrefix(arg, "--sandbox-dir=") {
				sandboxRoot = strings.TrimPrefix(arg, "--sandbox-dir=")
			} else {
				fmt.Fprintln(os.Stderr, "Usage: fuji [--debug] [--profile] [--memprofile] [--no-file-io] [--sandbox-dir=DIR] <path.fuji>")
				os.Exit(64)
			}
		}
		args = args[1:]
	}
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "Usage: fuji [--debug] [--profile] [--memprofile] [--no-file-io] [--sandbox-dir=DIR] <path.fuji>")
		os.Exit(64)
	}
	file := args[0]
	if noFileIO && strings.TrimSpace(sandboxRoot) != "" {
		fmt.Fprintln(os.Stderr, "fuji: --no-file-io and --sandbox-dir cannot be used together")
		os.Exit(64)
	}

	vm.ErrOut = os.Stderr
	driver.ErrOut = os.Stderr

	if profile {
		f, err := os.Create("cpu.prof")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(64)
		}
		defer f.Close()
		if err := pprof.StartCPUProfile(f); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(64)
		}
		defer pprof.StopCPUProfile()
		fmt.Fprintln(os.Stderr, "Writing CPU profile to cpu.prof")
	}

	opts := driver.RunOptions{
		Debug:       debug,
		AllowFileIO: !noFileIO,
		SandboxRoot: sandboxRoot,
	}
	res := driver.RunFile(file, opts)

	if memProfile {
		mf, err := os.Create("mem.prof")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(64)
		}
		runtime.GC()
		if err := pprof.WriteHeapProfile(mf); err != nil {
			mf.Close()
			fmt.Fprintln(os.Stderr, err)
			os.Exit(64)
		}
		mf.Close()
		fmt.Fprintln(os.Stderr, "Wrote heap profile to mem.prof")
	}

	switch res {
	case driver.OK:
	case driver.CompileError:
		os.Exit(65)
	case driver.RuntimeError:
		os.Exit(70)
	}
}

func repl() {
	scanner := bufio.NewScanner(os.Stdin)
	fmt.Println("Fuji Language REPL")
	fmt.Println("Type 'exit' to quit")
	fmt.Println()
	v := vm.New()
	for {
		fmt.Print("fuji> ")
		if !scanner.Scan() {
			break
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "exit" {
			break
		}
		switch driver.Interpret(line, v, false) {
		case driver.RuntimeError:
			v = vm.New()
		}
	}
}
