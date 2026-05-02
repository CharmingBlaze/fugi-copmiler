#!/bin/bash

# Fuji Compiler Build Script

set -e

echo "Building Fuji Compiler..."

# Initialize Go module if not already done
if [ ! -f "go.mod" ]; then
    echo "Initializing Go module..."
    go mod init github.com/fuji/compiler
fi

# Build the compiler
echo "Compiling..."
go build -o fuji ./cmd/fuji

echo "Build complete! Binary: ./fuji"
echo ""
echo "Usage:"
echo "  ./fuji                    - Start REPL"
echo "  ./fuji program.fuji       - Run a Fuji program"
echo "  ./fuji --debug prog.fuji  - Run with debug output"
echo ""
echo "Try running the examples:"
echo "  ./fuji examples/test_suite.fuji"
echo "  ./fuji examples/fibonacci.fuji"
echo "  ./fuji examples/counter.fuji"
echo "  ./fuji examples/collections.fuji"
