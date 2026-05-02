# Getting Started with Fuji

Quick start guide for the Fuji programming language and compiler.

## Installation

### Prerequisites
- Go 1.21 or higher

### Build from Source

```bash
# Clone or download the repository
cd fuji-compiler

# Build the compiler
make build

# Or use the shell script
./build.sh

# Or build manually
go build -o fuji ./cmd/fuji
```

## Your First Program

Create a file `hello.fuji`:

```javascript
print("Hello, Fuji!");
```

Run it:

```bash
./fuji hello.fuji
```

Output:
```
Hello, Fuji!
```

## Interactive Mode (REPL)

Start the REPL:

```bash
./fuji
```

Try some commands:

```javascript
fuji> let x = 42;
fuji> print(x * 2);
84
fuji> func greet(name) { print("Hello, " + name); }
fuji> greet("World");
Hello, World
fuji> exit
```

## Example Programs

### 1. Variables and Types

```javascript
// Numbers
let age = 30;
let pi = 3.14159;

// Strings
let name = "Alice";
let message = "Hello, " + name;

// Booleans
let active = true;
let done = false;

// Arrays
let numbers = [1, 2, 3, 4, 5];
print(numbers[0]);  // 1

// Objects
let person = {
    name: "Bob",
    age: 25
};
print(person.name);  // Bob
```

### 2. Functions

```javascript
// Function declaration
func add(a, b) {
    return a + b;
}

print(add(10, 20));  // 30

// Function expression
let multiply = func(a, b) {
    return a * b;
};

print(multiply(5, 6));  // 30

// Recursive function
func factorial(n) {
    if (n <= 1) return 1;
    return n * factorial(n - 1);
}

print(factorial(5));  // 120
```

### 3. Closures

```javascript
func makeCounter() {
    let count = 0;
    
    return func() {
        count += 1;
        return count;
    };
}

let counter = makeCounter();
print(counter());  // 1
print(counter());  // 2
print(counter());  // 3
```

### 4. Objects and Methods

```javascript
let calculator = {
    result: 0,
    
    add(x) {
        this.result += x;
        return this;
    },
    
    multiply(x) {
        this.result *= x;
        return this;
    },
    
    getResult() {
        return this.result;
    }
};

calculator.result = 5;
calculator.add(10).multiply(2);
print(calculator.getResult());  // 30
```

### 5. Control Flow

```javascript
// If-else
let score = 85;

if (score >= 90) {
    print("A");
} else if (score >= 80) {
    print("B");
} else {
    print("C");
}

// For loop
for (let i = 0; i < 5; i += 1) {
    print(i);
}

// For-of loop
let fruits = ["apple", "banana", "cherry"];

for (let fruit of fruits) {
    print(fruit);
}

// While loop
let count = 0;
while (count < 3) {
    print(count);
    count += 1;
}
```

## Running Examples

The compiler includes several example programs:

```bash
# Comprehensive test suite
./fuji examples/test_suite.fuji

# Fibonacci calculator
./fuji examples/fibonacci.fuji

# Closures and OOP
./fuji examples/counter.fuji

# Arrays and objects
./fuji examples/collections.fuji

# Control flow
./fuji examples/control_flow.fuji

# Game simulation
./fuji examples/rpg_battle.fuji
```

## Common Patterns

### Factory Functions

```javascript
func createPerson(name, age) {
    return {
        name: name,
        age: age,
        
        greet() {
            print("I'm " + this.name);
        },
        
        birthday() {
            this.age += 1;
        }
    };
}

let alice = createPerson("Alice", 30);
alice.greet();
alice.birthday();
```

### Array Operations

```javascript
let numbers = [1, 2, 3, 4, 5];

// Filter even numbers
let evens = [];
for (let num of numbers) {
    if (num % 2 == 0) {
        push(evens, num);
    }
}

// Map to doubles
let doubles = [];
for (let num of numbers) {
    push(doubles, num * 2);
}

// Sum
let sum = 0;
for (let num of numbers) {
    sum += num;
}
```

### Error Handling

```javascript
func safeDivide(a, b) {
    if (b == 0) {
        print("Error: Division by zero");
        return null;
    }
    return a / b;
}

let result = safeDivide(10, 2);
if (result != null) {
    print("Result:", result);
}
```

## Standard Library Reference

### I/O
- `print(values...)` - Output to console

### Type System
- `type(value)` - Get type name
- `number(value)` - Convert to number
- `string(value)` - Convert to string

### Math
- `abs(x)` - Absolute value
- `sqrt(x)` - Square root
- `random()` - Random float (0, 1); uniform with 0 ≤ x < 1

### Collections
- `len(collection)` - Get length
- `push(array, item)` - Add to array
- `pop(array)` - Remove from array

### Time
- `time()` - Unix timestamp
- `sleep(ms)` - Sleep milliseconds

## Tips and Best Practices

### 1. Use Local Variables

```javascript
// Fast - local variable
func compute() {
    let result = 0;
    for (let i = 0; i < 1000; i += 1) {
        result += i;
    }
    return result;
}

// Slower - global variable
result = 0;
func computeSlow() {
    for (let i = 0; i < 1000; i += 1) {
        result += i;
    }
}
```

### 2. Cache Object Properties

```javascript
// Slow - property lookup each iteration
for (let i = 0; i < array.length(); i += 1) {
    process(array[i]);
}

// Fast - cache the length
let n = array.length();
for (let i = 0; i < n; i += 1) {
    process(array[i]);
}
```

### 3. Use For-Of When Possible

```javascript
// More readable
for (let item of items) {
    print(item);
}

// vs
for (let i = 0; i < len(items); i += 1) {
    print(items[i]);
}
```

## Next Steps

1. Read the [README.md](README.md) for complete documentation
2. Check [REFERENCE.md](REFERENCE.md) for language reference
3. Study [INTERNALS.md](INTERNALS.md) to understand how it works
4. Modify the examples to learn by doing
5. Build your own programs!

## Need Help?

- Check the example programs in `examples/`
- Read the error messages carefully
- Use `--debug` flag to see compilation details
- Study the test suite for comprehensive examples

Happy coding with Fuji! 🚀
