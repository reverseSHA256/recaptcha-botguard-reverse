# 4. The program generator

If the bytecode were a fixed file, one person could decode it once and publish the result. So it is
not a file. The engine contains a **compiler** that writes a new main program for every session.

## What changes and what does not

Take two programs from the same release. They have the same 5,904 instructions in the same order. They
differ in:

- nearly every register number;
- the encrypted form of every string;
- the program's tag;
- the byte length of many instructions, and so every offset and jump distance.

Structure stays, spelling changes. A byte signature finds nothing. A *shape* signature works well.

## Roles

It helps to think in **roles**. "The register holding the pointer event count" is a role. The number in
the bytecode is where that role landed this time. The studied program has about 1,670 roles.

The generator's code is written in roles. To make a program it first gives each role a number, then
writes the instructions.

## Handing out registers

The allocator is as simple as it can be:

```go
func allocate() int {
	for {
		r := rand.IntN(2048)
		if !taken[r] {
			taken[r] = true
			return r
		}
	}
}
```

Pick at random, try again if taken. With 1,670 roles in 2,048 slots, the last ones need several tries.

Two rules keep it correct:

- **Config goes first.** Registers that config fills are reserved before anything is drawn. There are
  about 230.
- **Scratch registers are given back** when a block is done with them, and can be drawn again.

Get the first rule wrong and the result is instructive. All opcodes are right, all operands have the
right types, all jumps land correctly, and the program destroys its own constants while running. In one
attempt the sign was a count: 1,503 different registers where a real program had 1,670. The missing 167
were collisions.

## Assembling

The compiler works in blocks, each made by its own function:

```text
┌───────────┐   ┌───────────┐   ┌──────────────┐   ┌──────────────┐   ┌────────────┐
│ reserve   │   │ draw a    │   │ emit blocks  │   │ turn labels  │   │ serialize, │
│ registers ├──▶│ random    ├──▶│ for this     ├──▶│ into         ├──▶│ base64,    │
│ config    │   │ register  │   │ session's    │   │ distances    │   │ seal       │
│ uses      │   │ per role  │   │ features     │   │              │   │            │
└───────────┘   └───────────┘   └──────────────┘   └──────────────┘   └────────────┘
```

1. The tag test and the tag.
2. Constants and shared helpers.
3. For each of the 25 collectors, its **installer**, inside the timing and gate frame.
4. The end of the first run.
5. All function bodies.
6. For each collector, its **emitter**: the code that computes the value, then the shared 49-instruction
   encryption block.

Blocks refer to each other by label. At the end, labels become distances. This is an ordinary two-pass
assembler, written in JavaScript, running in your browser while a page loads.

Because it is built from blocks, a feature switch can change the program itself. With one switch off, the
paste listener is not skipped at run time. It is *not there*. Everything after it moves up.

## The tag

The tag is the string that tells the first run from the second. It is about twelve characters, made from
two random numbers in base 36, with the current time mixed into the second.

Its job is to be unique, so that a second program on the same page never mistakes another's tag for its
own. But it also stamps each program with its build time.

## A program shows where it was born

Here is the subtle part. The generator is ordinary code and reads its environment while it writes. If
something is missing, it does not crash. It writes an instruction with an **empty operand** where a value
should be.

A program generated in real Chrome has none of those. The same engine in a simulated DOM produced a
program a few instructions shorter with hundreds of empty operands. It ran without error.

So the bytecode carries evidence before it has collected anything. Whether Google checks for this is not
visible from the client.

## Across releases

A new release changes more:

- opcode numbers and the order of blocks can move;
- the merged functions of the engine are shuffled and get new numbers;
- string table offsets, constants and fixed registers change.

Less changes than it seems. Two releases a week apart gave the same plan: same opcodes, same integers,
same types. The disguise was new, the program was not. Real changes, such as a new collector, are rarer.

That is the economics. Making a new disguise is automatic and nearly free. Seeing through it takes a
person, or a tool that somebody has to keep working.

## What survives

Notes that hold are about shape and use, never about numbers:

| Fragile | Durable |
|---|---|
| "register 586 is the key" | "the key is the register the end of the first run mixes with the clock" |
| "opcode 36 decodes strings" | "the decoder follows a modulo and reads the alphabet" |
| "the alphabet is at offset 0" | "the alphabet is the first string constant" |
| "register 54 is the mode" | "the mode is compared with 1 and 2 and never written" |

Try it: `go run . 7` and `go run . 8` do the same thing with different registers, strings and jumps.

---

Previous: [3. Obfuscation](03-obfuscation.md) | [All chapters](../README.md#chapters) | Next: [5. The collectors](05-collectors.md)
