# Fuji Language Quick Reference

## Basic Syntax

### Variables
```javascript
let x = 42;
let name = "Alice";
let active = true;
```

### Functions
```javascript
func add(a, b) {
    return a + b;
}

let multiply = func(a, b) {
    return a * b;
};
```

### Control Flow
```javascript
// If-else
if (x > 10) {
    print("Big");
} else {
    print("Small");
}

// For loop
for (let i = 0; i < 10; i += 1) {
    print(i);
}

// For-of loop
for (let item of array) {
    print(item);
}

// While loop
while (condition) {
    // code
}
```

### Objects and Arrays
```javascript
let person = {
    name: "Bob",
    age: 30,
    greet() {
        print("Hello!");
    }
};

let numbers = [1, 2, 3, 4, 5];
```

## Standard Library

```javascript
// I/O & types
print(...)
type(value)     number(value)   string(value)   bool(value)
isNumber(v) isString(v) isBool(v) isNull(v) isArray(v) isObject(v) isFunction(v)

// Time (wall clock)
time()          // Unix epoch seconds (float)
timestamp()     // same as time()
elapsed()       // seconds since VM was created
deltaTime()     // seconds since last deltaTime() call (frame delta)
sleep(ms)       // integer milliseconds
wait(seconds)   // float seconds (wall clock)

// Timers (callbacks run on the VM thread between opcodes; fn must be a 0-arg closure)
let id = setTimeout(func() { ... }, ms);
let tick = setInterval(func() { ... }, ms);
clearTimeout(id);
clearInterval(tick);

// Random (VM-local PRNG; use randomSeed for reproducibility)
random()  random(max)  random(min, max)
randomInt(max)  randomInt(min, max)
randomChoice(array)
randomSeed(seed)

// Math constants (globals): PI, E
// Core: abs sqrt pow sin cos tan asin acos atan atan2 exp log log10
//       floor ceil round trunc sign min max
// Game: clamp lerp smoothstep map distance distanceSq angleBetween normalize(x,y) -> {x,y}

// Strings (functions, not methods)
split(str, sep)  trim  upper  lower  startsWith  endsWith  indexOf  slice(str,start,end?)
replace  replaceAll
format("a {} c", x, y)   // "{}" placeholders

assert(cond, "message?")
trace(a, b, ...)   // like print, for quick traces

// JSON: parseJSON returns null/bool/number/string/array/object; stringifyJSON / toJSON emit JSON text
parseJSON(str)   stringifyJSON(value)   toJSON(value)

// File I/O (host paths; trusted environments only)
readFile(path)   writeFile(path, text)   appendFile(path, text)
fileExists(path) -> bool   deleteFile(path)
// CLI: fuji --no-file-io … disables these builtins (VM field AllowFileIO = false).
// CLI: fuji --sandbox-dir=DIR … restricts those builtins to paths under DIR (VM SandboxRoot).

len(value)   keys(value)
push(array, item)   pop(array)   // or arr.push(x) / arr.pop()

// Array higher-order (callbacks may take 0–3 args: none; elem; elem,index; elem,index,array)
array_map(arr, fn)   array_filter(arr, fn)   array_forEach(arr, fn)
array_find(arr, fn)   array_some(arr, fn)   array_every(arr, fn)
array_reduce(arr, fn, initial)   // fn must have arity 2: (accumulator, element)

// Method sugar (lowers to array_* so `arr.map` does not use global `map`)
arr.map(fn)   arr.filter(fn)   arr.forEach(fn)   arr.find(fn)
arr.some(fn)   arr.every(fn)   arr.reduce(fn, initial)
```

Compound assignments (`+=`, `-=`, `*=`, `/=`, `%=`) are implemented for locals, globals, `obj.prop`, and `arr[i]` (for index/property forms, the target expression is evaluated twice—avoid side effects).

### `for`-`of` and `keys`

`for (let x of iterable)` is lowered to a loop over `keys(iterable)` plus a small runtime helper so the same form works for arrays, strings, and objects (objects iterate keys; use `obj[key]` in the body for values when needed). You can also call `keys(o)` directly.

### `array.length`, `array.length()`, and `len`

`array.length` reads element count as a number. `array.length()` (no arguments) compiles to the same length path as `len(array)`. `len(arr)` and `len(str)` are the portable builtins.

### `array.push` / `array.pop`

`array.push(x)` and `array.pop()` are lowered to `push(array, x)` and `pop(array)`.

### `array.map` and global `map`

Global **`map(val, inMin, inMax, outMin, outMax)`** is numeric range remapping. Array mapping uses **`array_map(arr, fn)`** or method sugar **`arr.map(fn)`**, which the compiler lowers to **`array_map`** so the two features do not collide.

### `switch` and `break`

`switch` uses equality (`==`) on each `case`. There is no fall-through from one case label to the next. `break` may appear inside `switch` or any loop; multiple `break`s in the same construct are patched correctly.

### `#include`

`#include "path.fuji"` is resolved in `internal/driver` before codegen: files load once per absolute path; paths are relative to the file that contains the directive.

### Strings

You can read a character with `s[i]` (0-based; result is a one-character string). Assigning into `s[i]` is not supported—strings are immutable; build a new string or use an array of characters if you need mutation.

### IDE (LSP)

Build **`fuji-lsp`** from **`cmd/fuji-lsp`** and attach your editor over **stdio**. The server provides diagnostics, completion, hover, go-to-definition, and document symbols for the current buffer.
