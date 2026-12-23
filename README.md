# reCAPTCHA BotGuard reverse engineering

A technical write-up of how reCAPTCHA and its BotGuard virtual machine work: the request flow, the bytecode
format, the obfuscation, and what the 25 collectors read. It comes with a small VM you can run and take apart.

[Chapters](#chapters) | [Toy VM](toy-vm/) | [Walkthrough with real bytes](docs/07-walkthrough.md) | [Advice for site owners](docs/09-defense.md) | [Contact](#questions-and-support)

> [!NOTE]
> This is a study of the design, not a solver. It has no token generator, fingerprint data, payload field map,
> cipher keys, or copy of Google's code.

## Main findings

- **BotGuard runs in the site's page, not in the iframe.** The iframe receives the encrypted program, but only
  the page can see the pointer, the keyboard and the forms.
- **The program runs twice.** The first run installs listeners and sends nothing. The second run reports.
- **There is no fixed bytecode file.** A compiler inside the engine writes a new program for each session, with
  new registers and new string encodings.
- **More than half of the bytecode hides things.** Of 5,904 instructions, over a third decode strings and about
  a fifth encrypt signals.
- **Agreement matters more than any single value.** The same fact is reported in several places, and the copies
  have to match.

## Request flow

```text
┌───────────┐              ┌───────────────┐               ┌─────────┐           ┌─────────────┐
│ site page │              │ anchor iframe │               │  Google │           │ your server │
└─────┬─────┘              └───────┬───────┘               └────┬────┘           └──────┬──────┘
      ├──── GET api.js, engine ────┼───────────────────────────▶│                       │
      ├────── create iframe ──────▶│                            │                       │
      │                            ├──────── GET anchor ───────▶│                       │
      │                            │◀──── encrypted config ─────┤                       │
      │◀─ both programs, sealed ───┤                            │                       │
      │                            │                            │                       │
      ● run 1: add listeners       │                            │                       │
      ● user moves, types, scrolls │                            │                       │
      │                            │                            │                       │
      ├──────── execute() ────────▶│                            │                       │
      │◀── ask for the payload ────┤                            │                       │
      ● run 2: report 25 signals   │                            │                       │
      ├───────── payload ─────────▶│                            │                       │
      │                            ├──── payload + history ────▶│                       │
      │                            │◀─ token, or a challenge ───┤                       │
      │◀───────── token ───────────┤                            │                       │
      │                            │                            │                       │
      ├─────── form + token ───────┼────────────────────────────┼──────────────────────▶│
      │                            │                            │◀── token + secret ────┤
      │                            │                            ├─── verdict, score ───▶│
      │                            │                            │                       │
```

A token only means that the flow finished. The decision comes from the last two steps, on the server.
Details: [chapter 1](docs/01-flow.md).

## The VM

BotGuard is a register machine with 42 opcode slots, written in JavaScript. Each session runs two programs on the
same registers: a **config program** from Google with keys and on/off flags, and a **main program** with the
collectors.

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

The heart of any such interpreter is one small loop. This is the toy's:

```go
func (m *VM) loop(code []byte, ip int) error {
	r := reader{code: code, ip: ip}
	for r.ip < len(code) {
		if m.steps++; m.steps > m.MaxSteps {
			return ErrSteps
		}
		in, err := r.instr()
		if err != nil {
			return err
		}
		next, err := m.exec(in, code)
		if err != nil {
			return fmt.Errorf("0x%04x %s: %w", in.Offset, in.Op, err)
		}
		if next != None {
			r.ip = next
		}
	}
	return nil
}
```

If you write your own interpreter and run the program once, it ends cleanly with no output. That is run 1 working
as intended. Details: [chapter 2](docs/02-botguard-vm.md).

## String encryption

Every string is rebuilt at run time by five instructions. This one is from the toy VM, build 7:

```text
 LOAD_CONST        "\u0d97 \u012f \u02a4 \u0775 \u033c"
     │
     ▼
 ┌──────────┐
 │ STR_TO_B │        3479    303    676   1909    828      text to numbers
 └───┬──────┘
     ▼
 ┌──────────┐
 │ XOR 87   │        3520    376    755   1826    875      undo the first key
 └───┬──────┘
     ▼
 ┌──────────┐
 │ MOD 121  │          11     13     29     11     28      what remains is an index
 └───┬──────┘
     ▼
 ┌──────────┐
 │ STR_DEC  │           c      l      i      c      k      look it up in the alphabet
 └──────────┘
```

In the bytecode:

```asm
LOAD_CONST  R1742, "\u0d97\u012f\u02a4\u0775\u033c"
STR_TO_B    R1979, R1742
XOR         R1979, R1979, R1277      ; R1277 = 87
MOD         R1979, R1979, R1403      ; R1403 = 121
STR_DEC     R1979, R1979
```

Both keys are constants, so an analyst can fold the five lines into one:

```diff
- LOAD_CONST  R1742, "\u0d97\u012f\u02a4\u0775\u033c"
- STR_TO_B    R1979, R1742
- XOR         R1979, R1979, R1277
- MOD         R1979, R1979, R1403
- STR_DEC     R1979, R1979
+ STRING      R1979, "click"
```

Many numbers leave the same remainder, so each letter has many valid encodings. Above, `c` is stored once as 3479
and once as 1909. Details: [chapter 3](docs/03-obfuscation.md).

## What the collectors read

| Area | Examples |
|---|---|
| Behaviour | pointer path and hardware poll rate, typing rhythm, focus order, scroll, tab visibility |
| Page | form fields, error states, text patterns, checkout total, address form layout |
| Machine | GPU name, CPU cores, memory, battery, storage quota |
| Browser | API counts per prototype, `navigator.webdriver`, whether native functions are still native |
| Time | page load timing, first input, how long each collector took |

Details: [chapter 5](docs/05-collectors.md).

## Chapters

| # | Chapter | Covers |
|---|---|---|
| 1 | [The flow](docs/01-flow.md) | loader, iframe, message channel, reload, challenge, verification |
| 2 | [The BotGuard VM](docs/02-botguard-vm.md) | registers, instruction format, opcodes, functions, signal encryption |
| 3 | [Obfuscation](docs/03-obfuscation.md) | six layers, what each costs, how each comes off |
| 4 | [The program generator](docs/04-program-generator.md) | register allocation, assembly, what changes between builds |
| 5 | [The collectors](docs/05-collectors.md) | what is read, and how tampering is noticed |
| 6 | [Signals and the payload](docs/06-signals.md) | guarded reads, Bloom filter, cross-checks, privacy |
| 7 | [Walkthrough](docs/07-walkthrough.md) | one program decoded by hand, byte by byte |
| 8 | [Method](docs/08-method.md) | how to study such a system, and mistakes made |
| 9 | [Defense](docs/09-defense.md) | verifying tokens correctly, thresholds, extra layers |

## Run the toy VM

Pure Go, standard library only. Needs Go 1.24 or newer.

```sh
git clone https://github.com/reverseSHA256/recaptcha-botguard-reverse.git
cd recaptcha-botguard-reverse/toy-vm
go run . 7
```

The demo builds a program, breaks its seal, disassembles it, folds the strings, runs it twice and opens the
signals:

```go
== 5. first run installs. signals: 0
== 6. three clicks happen, then the second run reports:
   slot 1: f133f9fa86beb4541ae62a   opens to "en-GB"
   slot 2: null (switched off by the config)
   slot 3: 855f0001541ae640         opens to null
   slot 4: af541ae5ab               opens to 3
```

Its opcodes, keys and format are invented, so it cannot read a real BotGuard program.

## Limits

- The facts come from releases studied in late 2026. Google ships new ones often, so counts and details change.
- Statements about *why* something exists are inference.
- Google's scoring runs on its servers. It was not visible and is not described.

## Questions and support

**Questions? Telegram: [@Azurecap](https://t.me/Azurecap)**

**Like the work, or want to say thanks?** Tips are welcome:

| coin | address |
| --- | --- |
| Bitcoin (BTC) | `128KFeCCAFy3umezUrgRLWyTjC4TAmHFdF` |
| Ethereum (ERC-20) | `0x15833f285f0f79aba39a19b42fb63ff282fc26f0` |
| Solana (SOL) | `7ohjp3Cb4NYVG5bNMsojuCUeEnXZgQsEa4AsQHoM4WJc` |
| Litecoin (LTC) | `LYmn6RE6tTUsbZU1PDANd41QVkiZyPh1bK` |

## Sponsors

<a href="https://t.me/azuresolvess_bot"><img src="docs/img/sponsor-azuresolver.png" alt="Azuresolver" width="120"></a>

**Solve reCAPTCHA in less than 2 seconds**

**Azuresolver** delivers fast, reliable
CAPTCHA solving built for automation at scale.

With simple API integration, consistent performance, and competitive pricing,
it's an easy way to keep your workflows moving without delays.

**Telegram bot: [@azuresolvess_bot](https://t.me/azuresolvess_bot)**

---

<a href="https://vaultproxies.net/"><img src="docs/img/sponsor-vaultproxies.gif" alt="VaultProxies.com, $1/GB" width="400"></a>

| Service | Pricing | Features |
| --- | --- | --- |
| 🔮 VaultProxies | $1.00/GB residential | Residential · IPv6 · Residential Unlimited · Datacenter |
| 🌑 NullProxies | $0.75/GB residential | Residential · Residential Unlimited · DC Unlimited · Mobile Proxies |
| ⚡ StrikeProxy | $0.75/GB residential | Residential · Residential Unlimited · DC Unlimited · Mobile Proxies |

**Get proxies: [vaultproxies.net](https://vaultproxies.net/)**

## License

[BSD 3-Clause](LICENSE).
