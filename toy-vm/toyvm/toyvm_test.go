package toyvm

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"
)

var window = map[string]any{
	"navigator": map[string]any{"language": "en-GB"},
	"screen":    map[string]any{"width": 1512},
}

func fixedClock() uint32 { return 1000 }

// visit plays a whole session and returns the opened signals of both runs.
func visit(t *testing.T, seed uint64, clicks int, disabled ...int) (first, second map[int]string) {
	t.Helper()
	s := Build(seed, disabled...)
	_, config, err := Crack(s.SealedConfig)
	if err != nil {
		t.Fatalf("build %d: %v", seed, err)
	}
	vm := NewVM(window, fixedClock)
	run := func(code []byte) map[int]string {
		signals, err := vm.Run(code)
		if err != nil {
			t.Fatalf("build %d: %v", seed, err)
		}
		opened := map[int]string{}
		for slot, data := range signals {
			opened[slot] = "off"
			if data != nil {
				if opened[slot], err = OpenSignal(data, s.Key, slot); err != nil {
					t.Fatalf("build %d slot %d: %v", seed, slot, err)
				}
			}
		}
		return opened
	}
	run(config)
	first = run(s.Main)
	for range clicks {
		if err := vm.Dispatch("click"); err != nil {
			t.Fatal(err)
		}
	}
	return first, run(s.Main)
}

func listings(t *testing.T, s Session) (config, main []Instr) {
	t.Helper()
	_, code, err := Crack(s.SealedConfig)
	if err != nil {
		t.Fatal(err)
	}
	if config, err = Disassemble(code); err != nil {
		t.Fatal(err)
	}
	if main, err = Disassemble(s.Main); err != nil {
		t.Fatal(err)
	}
	return config, main
}

func TestEveryBuildDiffersButBehavesTheSame(t *testing.T) {
	want := map[int]string{1: `"en-GB"`, 2: "1512", 3: "null", 4: "3"}
	seen := map[string]bool{}
	for seed := range uint64(1000) {
		first, second := visit(t, seed, 3)
		if len(first) != 0 {
			t.Fatalf("build %d: first run sent %v", seed, first)
		}
		if !maps.Equal(second, want) {
			t.Fatalf("build %d: got %v, want %v", seed, second, want)
		}
		seen[string(Build(seed).Main)] = true
	}
	if len(seen) != 1000 {
		t.Errorf("only %d of 1000 programs are different", len(seen))
	}
}

func TestDisabledCollectorsStillSend(t *testing.T) {
	_, got := visit(t, 5, 3, 2, 4)
	want := map[int]string{1: `"en-GB"`, 2: "off", 3: "null", 4: "off"}
	if !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if !bytes.Equal(Build(5).Main, Build(5, 2, 4).Main) {
		t.Error("switching collectors off changed the main program")
	}
}

func TestSealDependsOnTheClock(t *testing.T) {
	a, _ := SealSignal("same", 123, 1, 1000)
	b, _ := SealSignal("same", 123, 1, 1001)
	if bytes.Equal(a[:len(a)-4], b[:len(b)-4]) {
		t.Error("equal ciphertext at different times")
	}
	for _, data := range [][]byte{a, b} {
		if got, err := OpenSignal(data, 123, 1); err != nil || got != `"same"` {
			t.Errorf("got %s, %v", got, err)
		}
	}
	if _, err := OpenSignal([]byte{1, 2, 3}, 123, 1); err == nil {
		t.Error("a short signal must be an error")
	}
}

func TestEncodeReversesDisassemble(t *testing.T) {
	_, list := listings(t, Build(3))
	var got []byte
	for _, in := range list {
		got = append(got, in.Encode()...)
	}
	if !bytes.Equal(got, Build(3).Main) {
		t.Error("round trip changed the program")
	}
}

func TestFoldRevealsEveryString(t *testing.T) {
	for seed := range uint64(1000) {
		s := Build(seed)
		text := strings.Join(Fold(listings(t, s)), "\n")
		for _, word := range []string{"navigator", "language", "screen", "width", "toyFeature", "version", "click"} {
			if bytes.Contains(s.Main, []byte(word)) {
				t.Fatalf("build %d: %q is readable in the bytecode", seed, word)
			}
			if !strings.Contains(text, fmt.Sprintf("%q", word)) {
				t.Fatalf("build %d: %q is missing from the listing", seed, word)
			}
		}
		if strings.Contains(text, "STR_DEC") || strings.Contains(text, "-> 0x") {
			t.Fatalf("build %d: the listing is not fully folded:\n%s", seed, text)
		}
	}
}

func TestBadBytecodeIsAnError(t *testing.T) {
	main := Build(1).Main
	for name, code := range map[string][]byte{
		"cut short":      main[:len(main)-1],
		"unknown opcode": {0, 99},
		"unknown tag":    {1, byte(Send), 0x77},
	} {
		if _, err := Disassemble(code); !errors.Is(err, ErrDecode) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestMissingDestinationDoesNotDesync(t *testing.T) {
	code := Instr{Op: Send, Dest: None, Target: None, Args: []any{1, Reg(5)}}.Encode()
	code = append(code, Instr{Op: Null, Dest: 9, Target: None}.Encode()...)
	list, err := Disassemble(code)
	if err != nil || len(list) != 2 || list[0].Dest != None || list[1].Dest != 9 {
		t.Errorf("got %v, %v", list, err)
	}
}

func TestJumpDistanceIsNotMistakenForADestination(t *testing.T) {
	in := Instr{Op: JumpEq, Dest: None, Args: []any{0, 0}}
	in.Target = len(in.Encode()) + tagDest // the distance starts with byte 0xd0
	list, err := Disassemble(in.Encode())
	if err != nil || len(list) != 1 || list[0].Dest != None || list[0].Target != in.Target {
		t.Errorf("got %v, %v", list, err)
	}
}

func TestApplyReturnsThroughTheArgumentRegister(t *testing.T) {
	b := &builder{regs: map[name]int{"fn": 1, "out": 2, "arg": 7}}
	b.emit(NewFunction, "fn", "body", name("arg"))
	b.emit(Apply, "out", "", name("fn"), 41)
	b.jump("end")
	b.mark("body")
	b.emit(Add, "arg", "", name("arg"), 1)
	b.mark("end")
	vm := NewVM(nil, fixedClock)
	if _, err := vm.Run(b.assemble()); err != nil || vm.regs[2] != 42 {
		t.Errorf("got %v, %v", vm.regs[2], err)
	}
}

func TestEndlessLoopStops(t *testing.T) {
	loop := Instr{Op: JumpEq, Dest: None, Args: []any{0, 0}, Target: 0}.Encode()
	if _, err := NewVM(nil, fixedClock).Run(loop); !errors.Is(err, ErrSteps) {
		t.Errorf("got %v", err)
	}
}

func TestBadModulusIsAnError(t *testing.T) {
	for _, key := range []any{0, "text"} {
		b := &builder{regs: map[name]int{"x": 1}}
		b.load("x", "alphabet")
		b.load("x", "abc")
		b.emit(StrToB, "x", "", name("x"))
		b.emit(Mod, "x", "", name("x"), key)
		if _, err := NewVM(nil, fixedClock).Run(b.assemble()); err == nil {
			t.Errorf("modulus %v was accepted", key)
		}
	}
}

// The numbers printed in docs/07-walkthrough.md. If this fails, update both.
func TestWalkthroughValues(t *testing.T) {
	s := Build(7, 2)
	seed, _, err := Crack(s.SealedConfig)
	if err != nil {
		t.Fatal(err)
	}
	config, main := listings(t, s)
	text := strings.Join(Fold(config, main), "\n")
	for _, want := range []string{
		`0x0000:  JE               R548, "imlzd5hzat4f", -> L3`,
		`0x0053:  STRING           R1979, "click"`,
		`0x009d:  ADD              R1800, R1800, 1`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the listing lacks %s", want)
		}
	}
	if !strings.HasPrefix(s.SealedConfig, "L+RjR/OP") {
		t.Errorf("sealed config starts with %s", s.SealedConfig[:8])
	}
	if got := fmt.Sprintf("% x", s.Main[:11]); got != "02 0a 9a 00 00 00 01 a4 04 03 0c" {
		t.Errorf("the main program starts with %s", got)
	}
	if got := fmt.Sprintf("%+q", main[6].Args[0]); got != `"\u0d97\u012f\u02a4\u0775\u033c"` {
		t.Errorf("the encrypted click is %s", got)
	}
	signal, err := SealSignal("en-GB", s.Key, 1, 1000)
	if got := fmt.Sprintf("% x", signal); err != nil || got != "00 96 c9 e7 fe 04 23 00 00 03 e8" {
		t.Errorf("the signal at clock 1000 is %s, %v", got, err)
	}
	if seed != 207 || s.Key != 1343823201 || len(s.Main) != 870 || len(main) != 80 {
		t.Errorf("seed %d, key %d, %d bytes, %d instructions", seed, s.Key, len(s.Main), len(main))
	}
}

// No input may crash the disassembler, the folder or the VM.
func FuzzUntrustedBytecode(f *testing.F) {
	f.Add(Build(7).Main)
	f.Add([]byte{0, 99})
	f.Fuzz(func(t *testing.T, code []byte) {
		if list, err := Disassemble(code); err == nil {
			Fold(nil, list)
		}
		vm := NewVM(window, fixedClock)
		vm.MaxSteps = 2000
		vm.Run(code)
		vm.Dispatch("click")
	})
}
