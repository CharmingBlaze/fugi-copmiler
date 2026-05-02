Essential Commands for Game/App Development

## Implementation status (Fuji VM, this repo)

This file mixes **design rationale** (tiers, sketches, game-dev examples) with a **status snapshot** of the Go VM. The **authoritative builtin list** and signatures are in **`fuji language.md` §11** and **`REFERENCE.md`**.

### Implemented in the VM today

| Area | Notes |
|------|--------|
| **Time** | `time()` Unix seconds; `timestamp()` (same); `elapsed()` since VM start; `deltaTime()` since last call; `sleep(ms)`; `wait(seconds)` (wall-clock sleep, float seconds). |
| **Timers** | `setTimeout(fn, ms)` / `setInterval(fn, ms)` (callbacks must be **0-argument** closures); `clearTimeout(id)` / `clearInterval(id)` with numeric **id** returned from the setters. Timers enqueue work; the interpreter runs queued callbacks **before each opcode** on the main VM goroutine (no parallel bytecode). |
| **Random** | `random()` / `random(max)` / `random(min,max)`; `randomInt` / `randomInt(min,max)`; `randomChoice`; `randomSeed` (VM-local PRNG). |
| **Math** | Globals `PI`, `E`; trig, `pow`, `exp`, `log`, `log10`, rounding, `sign`, `min`/`max`, `clamp`, `lerp`, `smoothstep`, global `map(...)` (value remap), `distance`, `distanceSq`, `angleBetween`, `normalize` → `{x,y}`. |
| **Strings** | `split`, `trim`, `upper`, `lower`, `startsWith`, `endsWith`, `indexOf`, `slice` (rune indices), `replace`, `replaceAll`, `format`. |
| **Types / debug** | `bool`, `isNumber` … `isFunction`; `assert`; `trace(...)` (prints values like `print`, for ad-hoc logging). |
| **Arrays** | `len`, `push`/`pop`, `arr.push` / `arr.pop` / `length` sugar. **Higher-order**: globals `array_map`, `array_filter`, `array_forEach`, `array_find`, `array_some`, `array_every`, `array_reduce`; method sugar **`arr.map` / `filter` / `forEach` / `find` / `some` / `every` / `reduce`** compiles to those builtins so it does not collide with global **`map`** (range remap). Callback arity **0–3**: `( )`, `(elem)`, `(elem, index)`, `(elem, index, array)`; **`reduce`** requires **`func(acc, elem)`** arity 2. |
| **File I/O** | `readFile`, `writeFile`, `appendFile`, `fileExists`, `deleteFile` — **unrestricted host paths** (security-sensitive; suitable for trusted local tooling only). |
| **JSON** | `parseJSON(string)` → values; `stringifyJSON(value)` and alias **`toJSON(value)`** → JSON text. |
| **VM internals** | Nested execution via **`execStep()`** + **`invokeClosure`** (`internal/vm/execstep.go`, `invoke.go`) so natives can run user callbacks safely. |

### Still backlog (not in this VM)

Template literals, arrow syntax, optional chaining, `async`/`await`, keyboard/mouse/gamepad, `profile`, ECMA-style **`Set` / `Map`**, `import` modules, and other items deeper in this document.

________________________________________
Critical Missing Features Analysis
Looking at your Breakout game code, you're manually doing:
javascript
// Current pain points:
let ft = rl.GetFrameTime()  // Delta time from raylib
this.x = this.x + this.vx * ft  // Manual delta time math
ball.vx = 220  // Magic numbers everywhere
if (ball.x < ball.radius) { ... }  // Manual bounds checking
These should be language-level features, not library calls.
________________________________________
Tier 1: Must-Have Built-ins (Add to v1.0)
1. Time & Delta Time
javascript
// Built-in time functions
deltaTime()     // Seconds since last frame (automatic)
time()          // Seconds since program start
timestamp()     // Unix timestamp
sleep(ms)       // Sleep for milliseconds
setTimeout(fn, ms)    // Call function after delay
setInterval(fn, ms)   // Call function repeatedly

// Usage in game loop:
func update() {
    let dt = deltaTime();  // Automatic frame timing
    player.x += player.vx * dt;
    player.y += player.vy * dt;
}
Implementation:
go
// internal/runtime/time.go

var (
    programStart time.Time
    lastFrame    time.Time
)

func init() {
    programStart = time.Now()
    lastFrame = programStart
}

func native_deltaTime(args []Value) Value {
    now := time.Now()
    dt := now.Sub(lastFrame).Seconds()
    lastFrame = now
    return NumberVal(dt)
}

func native_time(args []Value) Value {
    elapsed := time.Since(programStart).Seconds()
    return NumberVal(elapsed)
}

func native_timestamp(args []Value) Value {
    return NumberVal(float64(time.Now().Unix()))
}

func native_sleep(args []Value) Value {
    if len(args) != 1 || !IsNumber(args[0]) {
        return NullVal
    }
    ms := AsNumber(args[0])
    time.Sleep(time.Duration(ms) * time.Millisecond)
    return NullVal
}
________________________________________
2. Random Numbers (Essential for Games)
javascript
// Random functions
random()              // (0, 1); uniform float with 0 ≤ x < 1
random(max)           // (0, max); uniform float with 0 ≤ x < max
random(min, max)      // (min, max); uniform float with min ≤ x < max
randomInt(max)        // integers with 0 ≤ n < max
randomInt(min, max)   // integers with min ≤ n < max
randomChoice(array)   // Random element from array
randomSeed(seed)      // Set seed for reproducibility

// Game usage:
let spawnX = random(0, screenWidth);
let spawnY = random(0, screenHeight);
let enemyType = randomChoice(["goblin", "orc", "dragon"]);
let damage = randomInt(10, 20);

// Procedural generation:
randomSeed(12345);  // Same seed = same level
let level = generateLevel();
Implementation:
go
// internal/runtime/random.go

var rng = rand.New(rand.NewSource(time.Now().UnixNano()))

func native_random(args []Value) Value {
    switch len(args) {
    case 0:
        // random() → (0, 1); 0 ≤ x < 1
        return NumberVal(rng.Float64())
    
    case 1:
        // random(max) → (0, max); 0 ≤ x < max
        if !IsNumber(args[0]) {
            return NullVal
        }
        max := AsNumber(args[0])
        return NumberVal(rng.Float64() * max)
    
    case 2:
        // random(min, max) → (min, max); min ≤ x < max
        if !IsNumber(args[0]) || !IsNumber(args[1]) {
            return NullVal
        }
        min := AsNumber(args[0])
        max := AsNumber(args[1])
        return NumberVal(min + rng.Float64()*(max-min))
    
    default:
        return NullVal
    }
}

func native_randomInt(args []Value) Value {
    switch len(args) {
    case 1:
        // randomInt(max) → integers 0 ≤ n < max
        if !IsNumber(args[0]) {
            return NullVal
        }
        max := int(AsNumber(args[0]))
        return NumberVal(float64(rng.Intn(max)))
    
    case 2:
        // randomInt(min, max) → integers min ≤ n < max
        if !IsNumber(args[0]) || !IsNumber(args[1]) {
            return NullVal
        }
        min := int(AsNumber(args[0]))
        max := int(AsNumber(args[1]))
        return NumberVal(float64(min + rng.Intn(max-min)))
    
    default:
        return NullVal
    }
}

func native_randomChoice(args []Value) Value {
    if len(args) != 1 || !IsArray(args[0]) {
        return NullVal
    }
    
    arr := AsArray(args[0])
    if arr.Count == 0 {
        return NullVal
    }
    
    idx := rng.Intn(arr.Count)
    return arr.Values[idx]
}

func native_randomSeed(args []Value) Value {
    if len(args) != 1 || !IsNumber(args[0]) {
        return NullVal
    }
    
    seed := int64(AsNumber(args[0]))
    rng = rand.New(rand.NewSource(seed))
    return NullVal
}
________________________________________
3. Math Utilities (Game Math)
javascript
// Core math
PI          // 3.14159...
E           // 2.71828...

// Trigonometry
sin(x)
cos(x)
tan(x)
asin(x)
acos(x)
atan(x)
atan2(y, x)

// Exponential
pow(base, exp)
sqrt(x)
exp(x)
log(x)
log10(x)

// Rounding
floor(x)
ceil(x)
round(x)
trunc(x)

// Utilities
abs(x)
sign(x)        // -1, 0, or 1
min(a, b, ...)
max(a, b, ...)
clamp(val, min, max)
lerp(a, b, t)      // Linear interpolation
smoothstep(a, b, t) // Smooth interpolation
map(val, inMin, inMax, outMin, outMax)  // Remap range

// Distance & angles
distance(x1, y1, x2, y2)
distanceSq(x1, y1, x2, y2)  // Faster (no sqrt)
angleBetween(x1, y1, x2, y2)
normalize(x, y)  // Returns {x, y} normalized

// Game usage:
let angle = atan2(target.y - player.y, target.x - player.x);
player.vx = cos(angle) * speed;
player.vy = sin(angle) * speed;

let dist = distance(player.x, player.y, enemy.x, enemy.y);
if (dist < 50) {
    takeDamage();
}

let health = clamp(player.health, 0, 100);
let alpha = lerp(0, 255, health / 100);  // Fade based on health
Implementation:
go
// internal/runtime/math.go

func native_lerp(args []Value) Value {
    if len(args) != 3 {
        return NullVal
    }
    a := AsNumber(args[0])
    b := AsNumber(args[1])
    t := AsNumber(args[2])
    return NumberVal(a + (b-a)*t)
}

func native_clamp(args []Value) Value {
    if len(args) != 3 {
        return NullVal
    }
    val := AsNumber(args[0])
    min := AsNumber(args[1])
    max := AsNumber(args[2])
    
    if val < min {
        return NumberVal(min)
    }
    if val > max {
        return NumberVal(max)
    }
    return NumberVal(val)
}

func native_distance(args []Value) Value {
    if len(args) != 4 {
        return NullVal
    }
    x1 := AsNumber(args[0])
    y1 := AsNumber(args[1])
    x2 := AsNumber(args[2])
    y2 := AsNumber(args[3])
    
    dx := x2 - x1
    dy := y2 - y1
    return NumberVal(math.Sqrt(dx*dx + dy*dy))
}

func native_angleBetween(args []Value) Value {
    if len(args) != 4 {
        return NullVal
    }
    x1 := AsNumber(args[0])
    y1 := AsNumber(args[1])
    x2 := AsNumber(args[2])
    y2 := AsNumber(args[3])
    
    return NumberVal(math.Atan2(y2-y1, x2-x1))
}

func native_map(args []Value) Value {
    if len(args) != 5 {
        return NullVal
    }
    val := AsNumber(args[0])
    inMin := AsNumber(args[1])
    inMax := AsNumber(args[2])
    outMin := AsNumber(args[3])
    outMax := AsNumber(args[4])
    
    normalized := (val - inMin) / (inMax - inMin)
    return NumberVal(outMin + normalized*(outMax-outMin))
}
________________________________________
4. Array Utilities (Critical)
javascript
// Array methods (your code desperately needs these)
arr.map(fn)
arr.filter(fn)
arr.forEach(fn)
arr.find(fn)
arr.findIndex(fn)
arr.some(fn)
arr.every(fn)
arr.reduce(fn, initial)
arr.sort(fn)
arr.reverse()
arr.slice(start, end)
arr.concat(other)
arr.indexOf(item)
arr.includes(item)

// Your Breakout code would become:
let aliveBricks = this.bricks.filter(b => b.alive());
let allDead = this.bricks.every(b => !b.alive());

// Instead of:
let i = 0;
while (i < this.bricks.length()) {
    if (this.bricks[i].alive()) { ... }
    i = i + 1;
}
________________________________________
5. String Utilities
javascript
// String methods
str.split(sep)
str.trim()
str.upper()
str.lower()
str.startsWith(prefix)
str.endsWith(suffix)
str.indexOf(substr)
str.slice(start, end)
str.replace(old, new)
str.replaceAll(old, new)

// String formatting
format("Player: {}, Score: {}", name, score)
// Or template literals (better):
`Player: ${name}, Score: ${score}`
________________________________________
Tier 2: Nice-to-Have (v1.1)
6. Wait/Async Utilities
javascript
// Coroutine-style waiting
wait(seconds)           // Pause execution
waitUntil(condition)    // Wait for condition to be true
waitForFrame()          // Wait one frame

// Game usage:
func enemyAI() {
    while (true) {
        patrol();
        wait(2);  // Patrol for 2 seconds
        
        if (playerVisible()) {
            chase();
            wait(5);
        }
    }
}

func cutscene() {
    showText("Once upon a time...");
    wait(3);
    showText("A hero arose...");
    wait(3);
    startGame();
}
Note: This requires coroutine support or async/await, which is complex. Consider for v1.1+.
________________________________________
7. Input Helpers
javascript
// Keyboard (if not using raylib)
isKeyDown(key)
isKeyPressed(key)
isKeyReleased(key)

// Mouse
getMouseX()
getMouseY()
getMousePosition()  // Returns {x, y}
isMouseButtonDown(button)
isMouseButtonPressed(button)

// Gamepad
getGamepadAxis(gamepad, axis)
isGamepadButtonDown(gamepad, button)
________________________________________
8. Debug Utilities
javascript
// Debugging
assert(condition, message)
trace(...args)           // Debug print
profile(name, fn)        // Profile function execution
benchmark(fn, iterations)

// Usage:
assert(player.health >= 0, "Health cannot be negative!");

profile("update", func() {
    updatePhysics();
    updateAI();
});
________________________________________
Tier 3: Advanced (v2.0+)
9. Collections
javascript
// Set
let enemies = Set();
enemies.add(goblin);
enemies.has(goblin);
enemies.delete(goblin);

// Map
let scores = Map();
scores.set("Alice", 100);
scores.get("Alice");
________________________________________
10. File I/O
javascript
// File operations
readFile(path)
writeFile(path, content)
appendFile(path, content)
fileExists(path)
deleteFile(path)

// JSON
parseJSON(str)
toJSON(obj)

// Save game example:
let saveData = {
    level: currentLevel,
    score: score,
    inventory: items
};
writeFile("save.json", toJSON(saveData));

// Load game:
let data = parseJSON(readFile("save.json"));
currentLevel = data.level;
________________________________________
Updated Standard Library (v1.0)
Complete Built-ins List
javascript
// ============================================================================
// TIME & TIMING
// ============================================================================
deltaTime()              // Seconds since last frame
time()                   // Seconds since program start
timestamp()              // Unix timestamp
sleep(ms)                // Sleep milliseconds

// ============================================================================
// RANDOM
// ============================================================================
random()                 // (0, 1); uniform float with 0 ≤ x < 1
random(max)              // (0, max); uniform float with 0 ≤ x < max
random(min, max)         // (min, max); uniform float with min ≤ x < max
randomInt(max)           // integers with 0 ≤ n < max
randomInt(min, max)      // integers with min ≤ n < max
randomChoice(array)      // Random element
randomSeed(seed)         // Set seed

// ============================================================================
// MATH CONSTANTS
// ============================================================================
PI                       // 3.14159265358979
E                        // 2.71828182845905

// ============================================================================
// MATH - TRIGONOMETRY
// ============================================================================
sin(x)
cos(x)
tan(x)
asin(x)
acos(x)
atan(x)
atan2(y, x)

// ============================================================================
// MATH - EXPONENTIAL
// ============================================================================
pow(base, exp)
sqrt(x)
exp(x)
log(x)
log10(x)

// ============================================================================
// MATH - ROUNDING
// ============================================================================
floor(x)
ceil(x)
round(x)
trunc(x)

// ============================================================================
// MATH - UTILITIES
// ============================================================================
abs(x)
sign(x)
min(...values)
max(...values)
clamp(val, min, max)
lerp(a, b, t)
smoothstep(a, b, t)
map(val, inMin, inMax, outMin, outMax)

// ============================================================================
// MATH - GEOMETRY
// ============================================================================
distance(x1, y1, x2, y2)
distanceSq(x1, y1, x2, y2)
angleBetween(x1, y1, x2, y2)
normalize(x, y)          // Returns {x, y}

// ============================================================================
// ARRAY METHODS
// ============================================================================
arr.length()
arr.push(item)
arr.pop()
arr.map(fn)
arr.filter(fn)
arr.forEach(fn)
arr.find(fn)
arr.findIndex(fn)
arr.some(fn)
arr.every(fn)
arr.reduce(fn, initial)
arr.sort(compareFn)
arr.reverse()
arr.slice(start, end)
arr.concat(other)
arr.indexOf(item)
arr.includes(item)

// ============================================================================
// STRING METHODS
// ============================================================================
str.length()
str.split(sep)
str.trim()
str.upper()
str.lower()
str.startsWith(prefix)
str.endsWith(suffix)
str.indexOf(substr)
str.slice(start, end)
str.replace(old, new)
str.replaceAll(old, new)

// ============================================================================
// TYPE CHECKING
// ============================================================================
type(value)              // Returns "number", "string", etc.
isNumber(value)
isString(value)
isBool(value)
isNull(value)
isArray(value)
isObject(value)
isFunction(value)

// ============================================================================
// CONVERSION
// ============================================================================
number(value)
string(value)
bool(value)

// ============================================================================
// I/O
// ============================================================================
print(...values)
format(template, ...values)

// ============================================================================
// DEBUG
// ============================================================================
assert(condition, message)
trace(...values)
________________________________________
Your Breakout Code - Before/After
Before (Current)
javascript
func update(ft) {
    this.paddle.update(this.rl, ft, this.sw, this.KEY_LEFT, this.KEY_RIGHT);
    this.ball.step(ft);
    this.ball.bounceWalls(this.sw, this.sh);
    this.ball.bouncePaddle(this.paddle);
    this.ball.resolveBricks(this.bricks);
    if (this.ball.pastBottom(this.sh)) {
        this.ball.reset(this.sw, this.sh);
    }
}

func resolveBricks(bricks) {
    let i = 0;
    while (i < bricks.length()) {
        let b = bricks[i];
        if (b.alive()) {
            if (this.hitsRect(b.x, b.y, b.w, b.h)) {
                b.hit();
                this.vy = -this.vy;
            }
        }
        i = i + 1;
    }
}
After (With New Built-ins)
javascript
func update() {
    let dt = deltaTime();  // Automatic!
    
    this.paddle.update(dt);
    this.ball.step(dt);
    this.ball.bounceWalls();
    this.ball.bouncePaddle(this.paddle);
    this.ball.resolveBricks(this.bricks);
    
    if (this.ball.pastBottom()) {
        this.ball.reset();
    }
    
    // Check win condition
    if (this.bricks.every(b => !b.alive())) {
        this.nextLevel();
    }
}

func resolveBricks(bricks) {
    // Much cleaner!
    bricks
        .filter(b => b.alive())
        .find(b => this.hitsRect(b.x, b.y, b.w, b.h))
        ?.hit();  // Optional chaining (v1.1)
    
    // Or explicit:
    let hit = bricks.find(b => 
        b.alive() && this.hitsRect(b.x, b.y, b.w, b.h)
    );
    
    if (hit) {
        hit.hit();
        this.vy = -this.vy;
    }
}

func spawnPowerup() {
    let x = random(20, this.sw - 20);
    let y = random(20, this.sh - 20);
    let type = randomChoice(["extra_ball", "laser", "expand_paddle"]);
    
    return createPowerup(x, y, type);
}
________________________________________
Implementation Priority
Week 1: Core Time/Random/Math
go
// Add to internal/runtime/

// time.go
- deltaTime()
- time()
- timestamp()
- sleep()

// random.go
- random() variants
- randomInt() variants
- randomChoice()
- randomSeed()

// math.go
- PI, E constants
- All trig functions
- Rounding functions
- Utility functions (clamp, lerp, distance, etc.)
Tests:
javascript
// tests/stdlib/time_test.fuji
let start = time();
sleep(100);
let end = time();
assert(end - start >= 0.1, "Sleep failed");

// tests/stdlib/random_test.fuji
randomSeed(12345);
let a = random();
randomSeed(12345);
let b = random();
assert(a == b, "Seed failed");

// tests/stdlib/math_test.fuji
assert(abs(-5) == 5);
assert(clamp(15, 0, 10) == 10);
assert(distance(0, 0, 3, 4) == 5);
________________________________________
Week 2: Array/String Methods
go
// Add to internal/runtime/

// array.go
- All array methods as methods on array objects

// string.go
- All string methods as methods on string objects
________________________________________
Week 3: Debug/Format
Implemented in reference VM: `assert`, `format`. Still open: `trace`, profiling helpers.

________________________________________
Final Recommendation
Reference VM status (see table at top of this file):
•	✅ Time: `deltaTime`, `elapsed`, `timestamp`, `time` (Unix), `sleep`
•	✅ Random: `random` overloads, `randomInt`, `randomChoice`, `randomSeed`
•	✅ Math: constants `PI`/`E`, trig, rounding, utilities, geometry helpers
•	✅ Strings: `split`, `trim`, `upper`, `lower`, `startsWith`, `endsWith`, `indexOf`, `slice`, `replace`, `replaceAll`, `format`
•	✅ Debug: `assert`
•	✅ Array HOF — `array_*` globals + method sugar (`arr.map`, …); see status table at top of this file.
Add to v1.1 (Quality of Life):
•	🔵 Template literals
•	🔵 Arrow functions
•	🔵 Optional chaining
•	🔵 Coroutines/wait
Add to v2.0 (Advanced):
•	🔵 Async/await
•	🔵 File I/O
•	🔵 Collections (Set, Map)
•	🔵 Modules (import/export)
________________________________________
Add This to Cursor Prompt
Add this section to the Cursor prompt:
markdown
## Standard Library - Built-in Functions

Implement these essential functions for game/app development:

### Time & Timing
- deltaTime() - Automatic frame delta
- time() - Unix epoch seconds (language spec); use elapsed() for “since program start”
- timestamp() - Unix epoch (alias of time() in the reference VM)
- sleep(ms) - Pause execution

### Random
- random(), random(max), random(min, max)
- randomInt(max), randomInt(min, max)
- randomChoice(array)
- randomSeed(seed)

### Math
- Constants: PI, E
- Trig: sin, cos, tan, asin, acos, atan, atan2
- Exp: pow, sqrt, exp, log, log10
- Rounding: floor, ceil, round, trunc
- Utils: abs, sign, min, max, clamp, lerp, map
- Geometry: distance, distanceSq, angleBetween

### Arrays
Implement as methods: map, filter, forEach, find, some, every, reduce, etc.

### Strings
Implement as methods: split, trim, upper, lower, startsWith, endsWith, etc.

These are critical for game development. In this repository, builtins live in `internal/vm` (`natives.go`, `natives_extra.go`), not a separate `internal/runtime` package.

