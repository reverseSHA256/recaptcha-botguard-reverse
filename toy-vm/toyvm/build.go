package toyvm

import (
	"encoding/base64"
	"math/rand/v2"
	"slices"
	"strings"
)

const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_$. -"

// seal XORs code with the keystream of a tiny linear congruential generator.
// The seed is one byte on purpose, so that Crack can try them all.
func seal(code []byte, seed byte) []byte {
	out := make([]byte, len(code))
	state := int(seed)
	for i, b := range code {
		state = (1103*state + 71) % 10007
		out[i] = b ^ byte(state)
	}
	return out
}

// name is a register before it has a number.
type name string

// builder assembles code with named registers and labels.
type builder struct {
	rng   *rand.Rand
	regs  map[name]int
	items []item
}

// item is an instruction with an optional jump label, or a label definition.
type item struct {
	in    *Instr
	label string
}

// reg gives each name a random free register.
func (b *builder) reg(n name) int {
	if r, ok := b.regs[n]; ok {
		return r
	}
	for {
		r := b.rng.IntN(2048)
		taken := false
		for _, used := range b.regs {
			taken = taken || used == r
		}
		if !taken {
			b.regs[n] = r
			return r
		}
	}
}

// emit adds an instruction. An empty dest or label means "none".
func (b *builder) emit(op Op, dest name, label string, args ...any) {
	in := &Instr{Op: op, Dest: None, Target: None}
	if dest != "" {
		in.Dest = b.reg(dest)
	}
	for _, a := range args {
		if n, ok := a.(name); ok {
			a = Reg(b.reg(n))
		}
		in.Args = append(in.Args, a)
	}
	b.items = append(b.items, item{in, label})
}

func (b *builder) mark(label string)         { b.items = append(b.items, item{nil, label}) }
func (b *builder) load(dest name, value any) { b.emit(LoadConst, dest, "", value) }
func (b *builder) jump(label string)         { b.emit(JumpEq, "", label, 0, 0) }
func (b *builder) jumpEq(l string, x, y any) { b.emit(JumpEq, "", l, x, y) }

// gate jumps to off unless the flag register holds "1".
func (b *builder) gate(flag name, off string) {
	on := off + "_on"
	b.jumpEq(on, flag, "1")
	b.jump(off)
	b.mark(on)
}

// stringKeys is what it takes to read or write an encrypted string.
type stringKeys struct {
	alphabet string
	xor, mod int
}

// str emits the five instructions that rebuild one string at run time.
func (b *builder) str(dest name, text string, k stringKeys) {
	var hidden strings.Builder
	for _, ch := range text {
		// (c ^ xor) % mod == index has many solutions. Pick one at random.
		index := strings.IndexRune(k.alphabet, ch)
		hidden.WriteRune(rune((index + k.mod*(1+b.rng.IntN(39))) ^ k.xor))
	}
	b.load("hidden", hidden.String())
	b.emit(StrToB, dest, "", name("hidden"))
	b.emit(Xor, dest, "", dest, name("xor"))
	b.emit(Mod, dest, "", dest, name("mod"))
	b.emit(StrDec, dest, "", dest)
}

// assemble makes two passes. Distances have a fixed width, so every size is
// known before any target is.
func (b *builder) assemble() []byte {
	at, labels := 0, map[string]int{}
	for _, it := range b.items {
		if it.in == nil {
			labels[it.label] = at
			continue
		}
		it.in.Offset = at
		at += len(it.in.Encode())
	}
	var out []byte
	for _, it := range b.items {
		if it.in == nil {
			continue
		}
		if it.label != "" {
			it.in.Target = labels[it.label]
		}
		out = append(out, it.in.Encode()...)
	}
	return out
}

// collector is one check. Those without a property listen for clicks instead.
type collector struct {
	slot           int
	object, member string
}

var collectors = []collector{
	{1, "navigator", "language"},
	{2, "screen", "width"},
	{3, "toyFeature", "version"},
	{4, "", ""},
}

func flag(slot int) name { return name("flag" + string(rune('0'+slot))) }

// Session is everything made for one visit.
type Session struct {
	SealedConfig string // what the "server" sends
	Main         []byte // what the generator writes
	Key          int    // what the "server" remembers, to open the signals
}

// Build writes a new program for the seed. Collectors in disabled are switched
// off by the config. The main program does not change.
func Build(seed uint64, disabled ...int) Session {
	rng := rand.New(rand.NewPCG(seed, 0))
	alphabet := []byte(letters)
	rng.Shuffle(len(alphabet), func(i, j int) {
		alphabet[i], alphabet[j] = alphabet[j], alphabet[i]
	})
	keys := stringKeys{
		alphabet: string(alphabet),
		xor:      1 + rng.IntN(255),
		mod:      len(alphabet) + rng.IntN(128-len(alphabet)),
	}
	key := int(rng.Int32())

	config := &builder{rng: rng, regs: map[name]int{}}
	config.load("alphabet", keys.alphabet) // the first string constant
	config.load("xor", keys.xor)
	config.load("mod", keys.mod)
	config.load("key", key)
	for _, c := range collectors {
		value := "1"
		if slices.Contains(disabled, c.slot) {
			value = "0"
		}
		config.load(flag(c.slot), value)
	}

	main := &builder{rng: rng, regs: config.regs}
	writeMain(main, keys)
	return Session{
		SealedConfig: base64.StdEncoding.EncodeToString(seal(config.assemble(), byte(rng.IntN(256)))),
		Main:         main.assemble(),
		Key:          key,
	}
}

func writeMain(b *builder, keys stringKeys) {
	tag := make([]byte, 12)
	for i := range tag {
		tag[i] = "0123456789abcdefghijklmnopqrstuvwxyz"[b.rng.IntN(36)]
	}

	// Prologue. The tag register is empty on the first run, set on the second.
	b.jumpEq("emitters", name("tag"), string(tag))
	b.load("tag", string(tag))

	// Installer: sets things up, reports nothing.
	b.gate(flag(4), "installed")
	b.load("clicks", 0)
	b.emit(NewFunction, "handler", "on_click", name("event"))
	b.str("name", "click", keys)
	b.emit(Listen, "", "", name("name"), name("handler"))
	b.mark("installed")
	b.jump("end")

	// Function body: reached only when the host calls it.
	b.mark("on_click")
	b.emit(Add, "clicks", "", name("clicks"), 1)
	b.jump("end")

	// Emitters: reached only on the second run, through the prologue.
	b.mark("emitters")
	order := slices.Clone(collectors)
	b.rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	for _, c := range order {
		send, ready := "send"+c.object, "ready"+c.object
		b.emit(Null, "sealed", "")
		b.gate(flag(c.slot), send)
		value := name("clicks")
		if c.object != "" {
			value = "value"
			b.emit(Null, "value", "")
			b.str("name", c.object, keys)
			b.emit(GetWindowProp, "object", "", name("name"))
			b.emit(Null, "null", "")
			b.jumpEq(ready, name("object"), name("null"))
			b.str("name", c.member, keys)
			b.emit(GetProp, "value", "", name("object"), name("name"))
			b.mark(ready)
		}
		b.emit(Seal, "sealed", "", value, name("key"), c.slot)
		b.mark(send)
		b.emit(Send, "", "", c.slot, name("sealed"))
	}
	b.mark("end")
}
