.PHONY: build clean test examples repl install debug fmt stats

all: build

build:
	@echo "Building Fuji..."
	@go build -o fuji ./cmd/fuji
	@echo "Build complete: ./fuji"

clean:
	@rm -f fuji fuji.exe
	@echo "Clean complete"

examples: build
	@echo "=== Fibonacci ==="
	@./fuji examples/fibonacci.fuji
	@echo ""
	@echo "=== Counter ==="
	@./fuji examples/counter.fuji
	@echo ""
	@echo "=== Collections ==="
	@./fuji examples/collections.fuji
	@echo ""
	@echo "=== Control flow ==="
	@./fuji examples/control_flow.fuji

test: build
	@echo "=== Test suite ==="
	@./fuji examples/test_suite.fuji

repl: build
	@./fuji

install: build
	@echo "Installing to /usr/local/bin..."
	@cp fuji /usr/local/bin/
	@echo "Installed."

debug: build
	@./fuji --debug examples/test_suite.fuji

fmt:
	@go fmt ./...

stats:
	@echo "=== Go source files ==="
	@find . -name '*.go' -not -path './.git/*' | wc -l
