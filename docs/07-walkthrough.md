# 7. Walkthrough: one program by hand

Everything so far, done once with real bytes. All values come from the toy VM, build 7, so you can check
each step:

    cd toy-vm
    go run . 7

The toy uses its own opcode numbers, tags and keys. The *method* is the one that works on the real thing.

## Step 1: open the sealed config

The server's text starts with `L+RjR/OP...`. Undo the base64:

```asm
2f e4 63 47 f3 8f 61 1a ...
```

It is XORed with a keystream from a small generator, seeded with one byte. So there are 256
candidates. Try each, and decode the result as instructions:

- 255 seeds fail **at the very first instruction**, with errors like "unknown opcode 14744".
- Seed 207 decodes cleanly to the last byte.

```asm
01 01 d0 ba 08 03 43 7a ...
```

No knowledge of the contents was needed. The format did the checking.

## Step 2: read the config

```asm
0x0000:  LOAD_CONST  R1082, "zdWVvR5wPq9c$lHxT73FYoCbye.Eki_nDUQB0ujS rNIgOZMa4p-6Jfm1AKG8X2Lhts"
0x004a:  LOAD_CONST  R1277, 87
0x0051:  LOAD_CONST  R1403, 121
0x0058:  LOAD_CONST  R929, 1343823201
0x0063:  LOAD_CONST  R676, "1"
0x006b:  LOAD_CONST  R938, "0"
0x0073:  LOAD_CONST  R1838, "1"
0x007b:  LOAD_CONST  R749, "1"
```

By position: the alphabet, two string keys (87 and 121), the session key, and four on/off flags. One
collector is off. We do not know yet which flag belongs to which.

## Step 3: decode instructions by hand

The main program begins:

```asm
02 0a 9a 00 00 00 01 a4 04 03 0c 69 6d 6c 7a 64 35 68 7a 61 74 34 66
```

| Bytes | Meaning |
|---|---|
| `02` | two operands |
| `0a` | opcode 10, jump if equal |
| `9a 00 00 00` | distance 154, little-endian |
| `01` | operand 1 is a register |
| `a4 04` | varint: `0x24 + (0x04 << 7)` = 36 + 512 = **548** |
| `03` | operand 2 is a string |
| `0c` | 12 bytes long |
| `69 6d ... 66` | `imlzd5hzat4f` |

The instruction is 23 bytes long, so the target is 23 + 154 = 177, or `0x00b1`:

```asm
0x0000:  JE  R548, "imlzd5hzat4f", -> 0x00b1
```

There was no `d0` after the opcode. That is the destination tag, and a jump has no destination. A decoder
that insisted on one would go wrong right here. So would one that looks for `d0` after a jump: the distance
itself can start with that byte. The first version of this decoder did, and misread about one build in 100.

The next one does have it:

```text
01 01 d0 a4 04 03 0c 69 6d ...
│  │  │  └─┬─┘ │  │  └─┬──────
│  │  │    │   │  │    └──────── the text
│  │  │    │   │  └───────────── 12 bytes long
│  │  │    │   └──────────────── string
│  │  │    └──────────────────── register 548
│  │  └───────────────────────── destination follows
│  └──────────────────────────── opcode 1, load constant
└─────────────────────────────── one operand
```

```asm
0x0017:  LOAD_CONST  R548, "imlzd5hzat4f"
```

Together: *if this register already holds my tag, skip ahead; otherwise set it.* That is the switch between
first and second run, from [chapter 2](02-botguard-vm.md).

## Step 4: decode one string by hand

At `0x0053`:

```asm
LOAD_CONST  R1742, "\u0d97\u012f\u02a4\u0775\u033c"
STR_TO_B    R1979, R1742
XOR         R1979, R1979, R1277      ; R1277 = 87
MOD         R1979, R1979, R1403      ; R1403 = 121
STR_DEC     R1979, R1979
```

| Character | Code point | XOR 87 | mod 121 | Alphabet |
|---|---|---|---|---|
| `\u0d97` | 3479 | 3520 | 11 | `c` |
| `\u012f` | 303 | 376 | 13 | `l` |
| `\u02a4` | 676 | 755 | 29 | `i` |
| `\u0775` | 1909 | 1826 | 11 | `c` |
| `\u033c` | 828 | 875 | 28 | `k` |

`click`. Look at the two `c`s. One was written as 3479, the other as 1909. Both leave 11. This is why
counting letters gets you nowhere.

## Step 5: read the folded program

After folding, the first part reads almost like source:

```asm
0x0000:  JE            R548, "imlzd5hzat4f", -> L3      ; second run? go to L3
0x0017:  LOAD_CONST    R548, "imlzd5hzat4f"
0x002a:  JE            R749, "1", -> L0                 ; is this collector on?
0x0036:  JE            0, 0, -> L1                      ; no: skip it
L0:
0x0040:  LOAD_CONST    R1800, 0                         ; counter = 0
0x0047:  NEW_FUNCTION  R1182, R1389, -> L2              ; handler = function at L2
0x0053:  STRING        R1979, "click"
0x008b:  LISTEN        R1979, R1182                     ; listen("click", handler)
L1:
0x0093:  JE            0, 0, -> L15                     ; end of first run
L2:
0x009d:  ADD           R1800, R1800, 1                  ; counter += 1
0x00a7:  JE            0, 0, -> L15                     ; return
L3:                                                     ; second run starts here
```

The same thing in Go:

```go
if tag != "imlzd5hzat4f" {
	tag = "imlzd5hzat4f"
	if clicksEnabled == "1" {
		counter = 0
		listen("click", func() { counter++ })
	}
	return
}
report()
```

Now the flags have names too. R749 guards the click collector. Reading on, R938 guards the one that reads
`screen.width`, and it holds `"0"`. That is the collector the server turned off.

## Step 6: run it

```go
== 5. first run installs. signals: 0
```

None, as it should be. Now three clicks happen, and each one runs the two instructions at L2. Then the
second run:

```go
slot 1: f133f9fa86beb4541ae62a   opens to "en-GB"
slot 2: null (switched off by the config)
slot 3: 855f0001541ae640         opens to null
slot 4: af541ae5ab               opens to 3
```

(Your bytes will differ, since the clock is part of the key.)

Slot 3 asked for something that does not exist. It still reports. "Missing" is an answer.

## Step 7: why the bytes always differ

Seal `"en-GB"` with the same key, one clock tick apart:

```asm
clock 1000:  00 96 c9 e7 fe 04 23 | 00 00 03 e8
clock 1001:  4b 8e b5 35 e8 7e d3 | 00 00 03 e9
clock 1002:  96 87 a2 84 d1 f8 83 | 00 00 03 ea
```

The last four bytes are the clock. The server knows the key and the slot, reads the clock, rebuilds the
keystream and subtracts it.

But look at the first column: `00`, `4b`, `96`. Each is 75 more than the last (mod 256). The toy's generator
multiplies by 75, and with nearby seeds that shows. It is a small demonstration of why such a generator is
no real cipher. The real program first spreads the clock with a large multiplier, which hides this
particular pattern without making the cipher strong.

## Things to try

- `toyvm.Build(7, 4)`: which instructions run differently? The program text is the same.
- Change one byte in the middle of `main` and disassemble. How far away does the error appear?
- Make the decoder always read a destination. Where does it break?
- Compare `go run . 7` and `go run . 8` line by line. What stayed?
- Write a rule that finds the session key in *any* build without using a register number.

---

Previous: [6. Signals and the payload](06-signals.md) | [All chapters](../README.md#chapters) | Next: [8. Method](08-method.md)
