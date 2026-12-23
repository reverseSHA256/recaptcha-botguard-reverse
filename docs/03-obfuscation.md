# 3. Obfuscation

No single layer here is hard. The strength is in the stacking, and in how often it all changes.

| Layer | Costs the analyst | Comes off by |
|---|---|---|
| Minified, merged functions | reading time | calling functions instead of reading them |
| Encrypted string table | search | asking the engine's own decoder |
| Bytecode | all normal JS tools | writing a disassembler |
| Sealed programs | the keys | searching a small seed space |
| Encrypted strings in bytecode | a third of the listing | folding |
| New program each time | saved notes and signatures | matching by shape |

## Layer 1: merged functions

Short names are normal in minified code. The unusual part is that unrelated functions are **merged**,
with a number that picks the branch:

```js
// invented example of the pattern
f = function (k, a, b, c, r) {
  if (!((k ^ 21) & 7)) r = a.length;
  if ((k + 5 & 14) == 6) r = b[c];
  return r;
}
```

`f(29, ...)` and `f(1, ...)` are different functions. Three things break at once:

- **The call graph.** Every function appears to call every other.
- **Search.** The test is `(k ^ 21) & 7`, so looking for `29` finds the call and not the branch.
- **Names.** You cannot rename `f` to something useful, since it is ten things.

The numbers are not unique either. Any `k` that passes the test works, so two calls to the same branch
can use different numbers.

The key also acts as a guard. Conditions like `k + 9 >> 5 < 0` are sprinkled around and look like logic,
but only route.

Automatic tools did little. One well-known unpacker reformatted the file to about 34,000 lines, and its
deobfuscation step made zero changes. It does not know this pattern.

**What works** is to stop reading. Load the engine in an isolated JavaScript context with stub objects.
Loading fails partway, since there is no real browser, but by then most functions exist and can be
called with chosen inputs. A function you can call is a function you can test.

## Layer 2: the string table

Interesting strings are cut out of one big encrypted string by length, seed and offset. You will not find
`addEventListener` by searching. The decoder has to be in the file, though, so you can call it with
every set of arguments in the source and build the whole table.

## Layer 3: bytecode

[Chapter 2](02-botguard-vm.md). Formatters, debuggers, coverage: all describe the interpreter.

## Layer 4: sealed programs

A sealed program is text XORed with a keystream. Two details cause trouble.

**The unit is a code point, not a byte.** After base64 comes UTF-8 *text*, and each character is one
encrypted unit. XOR the bytes and you get something that looks plausible and is wrong.

**The keystream is a linear congruential generator:**

```go
state = (a*state + c) % m
output := state % 255
```

Its next output depends only on its state, and `m` is small. So there are only as many keystreams as
states. Try them all.

How do you know which is right? **The format tells you.** A right seed decodes to valid instructions from
the first byte to the last. A wrong one hits an impossible opcode within a few bytes. You do not need to
know what the program says.

The key is weaker still. It is a short list of numbers, but the cipher only uses all of them XORed
together, which leaves one byte. And for programs made in the browser, the key travels along with the
program in plain sight. It is a wrapper, not a lock.

The toy does just this:

```go
func Crack(sealed string) (seed byte, code []byte, err error) {
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return 0, nil, err
	}
	for s := range 256 {
		code := seal(raw, byte(s)) // XOR undoes itself
		list, err := Disassemble(code)
		if err != nil || len(list) == 0 {
			continue
		}
		if !slices.ContainsFunc(list, func(in Instr) bool { return in.Op != LoadConst }) {
			return byte(s), code, nil
		}
	}
	return 0, nil, errors.New("no seed gives a valid program")
}
```

## Layer 5: strings in the bytecode

One string takes five instructions:

```asm
LOAD_CONST  r1, "<unreadable text>"
STR_TO_B    r2, r1              ; text to code points
XOR         r2, r2, <key A>
MOD         r2, r2, <key B>     ; now indexes into the alphabet
STR_DEC     r2, r2              ; look each index up
```

The alphabet and both keys come from config.

`MOD` is the clever step. Suppose the letter you want is at index 11 and key B is 121. Then 11, 132,
253 and 3,520 all work, since each leaves 11. Every letter has **many valid encodings**, and the
generator picks at random. The same word never looks the same twice, so there is nothing to search for
and nothing to count. Letter frequencies vanish.

Some names are left in the clear. In a few collectors `"Math"`, `"min"` and `"push"` are plain. They
say little, and hiding them costs five instructions.

### Folding

The keys are constants, so a static pass can do the decoding and replace five lines with one:

```diff
- LOAD_CONST  R1742, "\u0d97\u012f\u02a4\u0775\u033c"
- STR_TO_B    R1979, R1742
- XOR         R1979, R1979, R1277
- MOD         R1979, R1979, R1403
- STR_DEC     R1979, R1979
+ STRING      R1979, "click"
```

That is output from the toy VM. On real programs, folding is where analysis starts to feel possible.
It has traps:

- **Match from the end.** `STR_DEC` names its source, so walk back from there. The five are not always
  adjacent, nor in the same order.
- **Forget what you cannot follow.** When a register is overwritten with an unknown value, drop the old
  one. An early version did not, and printed `"paste"` where the program used something else. A wrong
  string is worse than none, because you believe it.
- **Do not fold across a jump target.** If something can jump into the middle of the five, they are not
  one unit.
- **Check nobody reads the scratch register later.** A callback might.

Then replace jump offsets by labels. The listing becomes something you can read.

## Layer 6: it never holds still

The engine writes a new main program each session. That deserves its own chapter:
[chapter 4](04-program-generator.md).

## Traps for the curious

Some measures target the analyst rather than the bot.

- **Being watched shows.** With DevTools or the DevTools protocol attached, the same real Chrome gave
  different values for a few signals.
- **A fake environment shows.** Run the engine in a simulated DOM and it still works, but the program it
  *generates* is subtly different.
- **Nothing complains.** A wrong value is accepted, encrypted and sent. There is no error message, only a
  lower score that you never see.

The last one is the most effective. It takes away the feedback that reverse engineering depends on.

---

Previous: [2. The BotGuard VM](02-botguard-vm.md) | [All chapters](../README.md#chapters) | Next: [4. The program generator](04-program-generator.md)
