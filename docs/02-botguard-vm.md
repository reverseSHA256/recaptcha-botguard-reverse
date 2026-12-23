# 2. The BotGuard VM

BotGuard does not run its checks as plain JavaScript. It ships an interpreter, and gives it
bytecode. A debugger shows a loop that reads bytes. The logic is in the data.

## Why build a virtual machine?

Think about what a browser gives an analyst for free: readable source, breakpoints, a profiler,
search. All of it works on JavaScript. Move the logic into bytecode and every one of those tools
describes the *interpreter*. You can set a breakpoint on "add", and it fires ten thousand times.

It also separates *what is checked* from *what is shipped*. The interpreter can stay the same while
the programs differ for every visitor.

## Two programs, one machine

| | Config program | Main program |
|---|---|---|
| Made by | Google's server, per session | a generator inside the engine, per session |
| Arrives in | the anchor HTML | memory, then the message channel |
| Contains | alphabet, string keys, cipher keys, on/off flags | the 25 collectors |
| Looks like | a flat list of constant loads | real code with branches and functions |
| Runs | first | second, on the same registers |

They are two halves of one thing. Main says "decode this using register 1277", and only config puts
a value in register 1277. With main alone you cannot read a single string. With config alone you
have a list of numbers.

There is a nice consequence. The server knows what it put in config, so it can decrypt what comes
back, and it can **turn single collectors off** for a session without shipping new code.

## The machine

### Registers

It is a **register machine**. A stack machine would write `a + b` as push, push, add. Here it is one
instruction naming three registers.

The register file starts at 2,048 entries. Real programs also use a few numbers past the end, where
some fixed constants such as "undefined" live, so it has to grow. A register can hold any JavaScript
value: number, string, array, function, DOM node.

All registers are global. There are no local variables and no scopes. A function that wants a scratch
register uses one that nobody else needs, and the generator has to make sure of that.

### An instruction

```text
┌──────────┬────────┬────────────────┬──────────────────────────┐
│ argcount │ opcode │ destination?   │ operands                 │
│ 1 byte   │ varint │ tag + register │ tag, length, type, value │
└──────────┴────────┴────────────────┴──────────────────────────┘
```

This is a lightly disguised **protobuf message**. The engine builds each instruction as a protobuf
object, serializes it, and replaces the first byte with the operand count. Knowing that explains
most of the odd details:

- **Varints**: seven bits per byte, and the top bit means "more follows". Small numbers are short.
- **Typed operands**: register, boolean, integer, string, double. The types are a protobuf `oneof`.
- **Empty operands**: a length of zero means "nothing here", which the engine reads as `undefined`.
- **Missing destinations**: an unset protobuf field is not written at all.

The last one hurts. Most instructions have a destination, so a decoder that always reads one works
for thousands of instructions. Then it meets one without, eats a byte of the next field, and is out
of step. The error shows up dozens of bytes later as "unknown opcode 341". One captured program left
the destination out 39 times.

[Chapter 7](07-walkthrough.md) decodes instructions byte by byte.

### Jumps

A jump holds a signed 32-bit distance from the **end** of its own instruction. Relative distances let
the generator put blocks together in any order. The fixed width matters too: every instruction's size
is known before any target is, so the assembler needs just two passes.

## The opcodes

The dispatch table has 42 slots. An opcode is an index into it. No single place in the source lists the
table: five registration calls and two direct pushes fill it at startup. Running those steps
in order is far more reliable than trying to read them.

| Group | Opcodes |
|---|---|
| Constants, moves | load constant, load immediate, move, set null |
| Arithmetic | add, subtract, multiply, divide, modulo, xor |
| Logic | not, boolean and, boolean or, `a \|\| b`, `typeof` |
| Strings | concatenate, string to code points, decode through alphabet, regexp |
| Objects | get property, set property, call method, apply function, construct with `new` |
| Window | get, set and call a property of `window` |
| Control | jump if equal, jump if less, new function, register a cleanup, yield |
| Helpers | string hash, serialize, clock, truncated clock, random generator, run opcode per item |
| Output | send, set output value, flush (two slots, same method) |

This is a small set, and it is enough. *Get property*, *call method* and *apply* together reach every
API in the browser. The VM needs no opcode for WebGL: it gets `document`, calls `createElement`, and
goes on from there.

### Some worth a closer look

**Equal is `==`, not `===`.** So `null` equals `undefined`, and `1` equals `"1"`. The programs depend
on both. They test for a missing property by comparing with null, and test a flag holding a number
against the string `"1"`. Write an interpreter with strict equality and it takes wrong branches, with
no error to tell you.

**Less-than follows JavaScript too.** `undefined < 5` is false, because undefined becomes `NaN`. Treat
missing as zero and it becomes true. The program has about fifty of these jumps.

**There is no plain jump.** The compiler writes "if 0 equals 0" or "if 1 equals 1". A disassembler should
print these as `JMP`. Otherwise the listing is full of conditions that are not conditions.

**The serializer is almost JSON.** One opcode turns values into text in a JSON-like form with its own
rules. If you use real JSON in its place, the results are close, and wrong.

**One opcode runs other opcodes.** Given an opcode number and an array, it runs that opcode once for each
element. It rewinds its own operand reader each time. It is a `map` built out of the instruction
stream.

**The generator opcode.** This stores a small random-number function in a register, with seed, modulus,
multiplier and increment as operands. Calling it later steps it once.

## Functions without a call stack

`new function` stores two things: where the body starts, and one register number.

- **Call**: put the argument in that register, continue at the body.
- **Return**: jump to the end of the program. The inner loop sees no more bytes and stops.
- **Result**: read that same register.

So one register carries the argument in and the result out, and "return" is a jump to the end. Every
function in the program ends with the same jump to the same place.

Most are never called by the program itself. They are handed to `addEventListener`, `setTimeout`
and `promise.then`. The browser calls them later, with the registers as the program left them. In
effect the register file is one big shared closure.

`cleanup` is the pair to this. It registers a body that undoes something: remove this listener, clear
that timer. The engine calls it when the widget is torn down.

## The life of a program

This is the part that is easiest to misread. Laid out in memory, the main program looks like this:

```text
 start ─▶ ┌──────────────────────────────────┐
          │ if tag register == my tag: jump  ├───┐
          │ tag register = my tag            │   │
          ├──────────────────────────────────┤   │
          │ constants, clean iframe, helpers │   │
          │ installer 1 ... installer 25     │   │
          │ jump to end                      ├───┼──┐
          ├──────────────────────────────────┤   │  │
          │ function bodies: handlers,       │   │  │
          │ timer ticks, cleanups            │   │  │
          ├──────────────────────────────────┤   │  │
          │ marker                           │◀──┘  │
          │ emitter 1 ... emitter 25         │      │
          └──────────────────────────────────┘      │
 end ───▶                                    ◀──────┘
```

The program is **run twice**, from the top both times.

```text
                          ┌────────────────┐
                          │ program starts │
                          └───────┬────────┘
                                  ▼
                      ┌───────────────────────┐
                      │ tag register set yet? │
                      └───┬───────────────┬───┘
               no = run 1 │               │ yes = run 2
                          ▼               │
          ┌───────────────────────────┐   │
          │ set the tag               │   │
          │ load constants            │   │
          │ get clean browser objects │   │
          └───────────────┬───────────┘   │
                          ▼               │
          ┌───────────────────────────┐   │      ┌──────────────────────────┐
          │ 25 installers             │   │      │ handlers and timers      │
          │ add listeners and timers  ├───┼─────▶│ run on browser events,   │
          └───────────────┬───────────┘   │      │ keep state in registers  │
                          ▼               │      └─────────────┬────────────┘
              end, nothing sent           │                    │
                                          ▼                    │ state
                      ┌───────────────────────────────────┐    │
                      │ 25 emitters                       │◀───┘
                      │ read state, encrypt, send         │
                      └───────────────────┬───────────────┘
                                          ▼
                              end, 25 signals sent
```

**First run.** The tag register is empty, so the test fails. The program writes the tag, sets
everything up, runs the installers and jumps to the end. The function bodies are skipped, and so are
the emitters. Nothing is sent.

**In between.** The browser calls the bodies: a key goes down, a timer fires, a promise resolves. They
add to counters and lists in registers.

**Second run.** Now the register holds the tag. The very first instruction jumps over everything to the
emitters, which turn the collected state into 25 signals.

One `if` turns one program into two. It also explains a classic dead end: you write an interpreter, run
the program, it finishes without error, and the output is empty. Nothing is broken. You ran the
first half.

`toy-vm/` works in just this way. `go run .` prints no signals for the first run and the signals
for the second.

## Every collector is switched and timed

Each installer and each emitter is wrapped in the same small frame:

```go
start := clock()
if flag == "1" {
	runCollector()
}
elapsed := clock() - start
mix := fold(collectorKey, sessionKey, clock())
```

The flag comes from config. A collector that is switched off **still sends**, with a null value, so
25 signals always arrive. You cannot learn from the count which ones were on.

The timing is evidence as well. How long a WebGL query takes says something about the machine that
answered it.

Some collectors have a second gate, a *mode* that the host sets before the run. The program compares
one register with 1 and with 2 but never writes it. In mode 1 the page-reading collectors run, and one
collector runs only in mode 2.

## Sharing the thread

JavaScript has one thread, and a long loop freezes the page. So the interpreter runs in batches of
about 50 instructions, then lets a scheduler decide whether to go on or hand the thread back.

`yield` ends a batch early, and does it neatly. It saves the current position and moves the cursor to
the end of the stream. The loop thinks the program is finished and stops. Later the scheduler puts
the position back.

The engine also measures this. It keeps count, average and worst time for its own slices and sends the
summary. A VM running on a busy real machine produces uneven numbers.

## Encrypting a signal

Every emitter ends with the same 49 instructions. For 25 collectors that is about a fifth of the whole
program. What they do:

1. Read the clock and multiply it by a large odd constant from the golden ratio. This is a standard way
   to spread nearby numbers far apart, so one millisecond more gives a very different number.
2. XOR the result with the session key and the collector's own key. This gives a seed.
3. Turn the value into bytes. For each byte, step a random generator and add its output.
4. Append four bytes, so the server can rebuild the stream.
5. Send four things: which signal, the ciphertext, how long collecting took, how long setup took.

A second version of the loop exists. There each byte is XORed with a running total of the bytes before
it. Which one you get depends on the build.

The same value looks different every time. That defeats comparison, replay of stored ciphertext under a
new key, and simple searching.

It is **not** strong encryption, and cannot be. The browser has to hold every key. The purpose is
to make sure that nobody reads or edits a signal without first understanding the VM.

`toy-vm/toyvm/signal.go` has a small version.

## Numbers

One main program from the studied releases:

| | |
|---|---|
| Instructions | 5,904 |
| Size | roughly 70 to 78 KB, about 12 bytes per instruction |
| Collectors | 25 |
| Different registers used | about 1,700 |
| Strings decoded | 410 |
| Share spent decoding strings | over a third |
| Share spent encrypting signals | about a fifth |

More than half of the program hides things. What remains is what [chapter 5](05-collectors.md) is
about.

---

Previous: [1. The flow](01-flow.md) | [All chapters](../README.md#chapters) | Next: [3. Obfuscation](03-obfuscation.md)
