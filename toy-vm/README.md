# The toy VM

A small virtual machine that works the way BotGuard does: a sealed config, encrypted strings, random
registers, two runs, collectors that can be switched off, and signals sealed with the clock.

Its opcodes, keys and formats are invented. It cannot read a real BotGuard program or make a token.

## Run it

Pure Go, standard library only. Needs Go 1.24 or newer.

```sh
go run . 7        # crack, disassemble, fold, run, open the signals
go run . 8        # same logic, different bytes
go test ./...
go test ./toyvm -fuzz Fuzz -fuzztime 30s
```

The [walkthrough](../docs/07-walkthrough.md) explains the output of build 7 step by step.

## Files

| File | Role |
|---|---|
| `main.go` | runs everything in order and prints each stage |
| `toyvm/isa.go` | instruction format, encoder, disassembler |
| `toyvm/build.go` | the generator: writes a new program for each seed |
| `toyvm/vm.go` | the interpreter |
| `toyvm/signal.go` | seals and opens one signal |
| `toyvm/analyze.go` | the analyst's side: cracks the seal, folds the strings |
| `toyvm/toyvm_test.go` | tests over 1,000 builds, the walkthrough's values, and a fuzz test |
