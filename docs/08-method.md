# 8. Method

How to study a system like this, and what went wrong along the way.

## An order that works

1. **Capture before reading.** Record one full real session: requests, frames, messages. Everything later
   is checked against it.
2. **Pin a release.** Save the engine with its release ID and stay on it. Otherwise you are comparing notes
   from two programs.
3. **Find the interpreter.** Look for a loop that reads a byte, indexes an array and calls the result. That
   array is the opcode table.
4. **Dump the table while running.** It is filled from several places. Replay the steps, do not read them.
5. **Get operand shapes first, meaning later.** A disassembler only has to know how *long* each instruction
   is. If it stops exactly on the last byte, the shapes are right, even with half the opcodes unnamed.
6. **Fold and label.** [Chapter 3](03-obfuscation.md).
7. **Name the frame.** The tag test, the gates, the shared ending. They repeat 25 times. Once recognised, they
   drop out and the collectors stand alone.
8. **Read collectors from their strings.** `getBattery` or `getCoalescedEvents` tells you the subject before
   you read any logic.
9. **Execute with a fake host** and compare each step with the real engine.

## Checks that catch mistakes

- **Exact end.** Not "almost at the end".
- **Round trip.** Decode, encode, compare bytes. The best single test there is.
- **Two builds.** What holds for only one build is a coincidence until shown otherwise.
- **Count things.** Instructions, distinct registers, sends, empty operands. A total that is off by a few
  points to a bug no single line reveals.
- **Fail loudly.** On an unknown opcode, stop. A guess travels to the end and looks like data.

## Say how you know

The most useful habit was to label every fact with its source:

| Label | Means |
|---|---|
| Derived | computed here from known inputs |
| Observed | given by the server in this session |
| Carried | copied from an old capture, not understood |
| Absent | empty in every real sample |

A result made of several parts takes the *weakest* label among them. This turns "do we understand it?" from
an argument into a count. It also shows the dangerous kind: a copied value that happens to work, and that
everyone soon believes is understood.

## Mistakes that cost time

**Reading an optional field every time.** The error appeared as "unknown opcode 341", dozens of bytes from its
cause. *Lesson: when a decoder fails, look back, not at the failure.*

**Expecting output from the first run.** The program finished cleanly and sent nothing. The code that sends
is only reached on the second run. *Lesson: watch the instruction pointer. Skipped code leaves no other
trace.*

**Placing the VM in the wrong frame.** The encrypted program arrives in the iframe, so it is natural to assume
it runs there. Its strings say otherwise: it reads the site's text and forms. *Lesson: where code arrives is
not where it runs.*

**Assuming a seed was one byte.** It was true for one wrapper. Another used the same generator with a larger
seed. That cost a day. *Lesson: the search space is the generator's state, not your last experience.*

**Comparing objects as text.** Two different objects both become `[object Object]`, so they looked equal.
JavaScript compares identity. A check that needed "different" quietly took the wrong branch.

**Converting big numbers.** JavaScript's bitwise operators wrap to 32 bits. Another language may saturate.
Then a clock value times a large constant gave the same number every time, and all keys were equal.

**Copying opcode meaning from a fake environment.** One vector came from a simulated DOM and showed "multiply"
where real Chrome has "read clock". Every later test inherited the error. *Lesson: a test built on a wrong
capture proves the wrong thing with confidence.*

**Taking one sample for a constant.** A number was the same in every capture of a release, so it was noted as
a release constant. It was a count of global names, and all captures came from similar pages. *Lesson:
"never changed" and "cannot change" are different claims.*

**Believing old notes.** One said "there is no WebAssembly". True when written. *Lesson: put a date and a
release on every note.*

**Blaming detection.** A run of failures looked like being caught. An idle connection had timed out. *Lesson:
test the boring explanation first.*

## Tools

- Browser DevTools: network capture, breakpoints in frames and workers
- A JavaScript formatter, for layout only
- An isolated JS context, such as Node's `vm`, to call single functions
- A disassembler you write yourself, since nothing else knows the format
- Ghidra with a custom processor module, once the format is known. It gives you cross-references and a
  decompiler for a machine that exists nowhere else.

## Staying on the right side

Studying code that is sent to your own browser is one thing. Using the result to get past protection on
someone else's site is another. It can break terms of service and, depending on place and purpose, the law.
Work with your own keys and pages. If you find a real weakness, report it to Google's bug hunter programme.

---

Previous: [7. Walkthrough: one program by hand](07-walkthrough.md) | [All chapters](../README.md#chapters) | Next: [9. Defense](09-defense.md)
