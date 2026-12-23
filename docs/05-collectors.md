# 5. The collectors

The main program has 25 collectors. This chapter says what they look at and how. It is our reading of the
bytecode of a few releases from late 2026. Signal numbers, limits and formats are left out. What the
server *does* with a value is unknown, so where the text gives a purpose, that is inference.

## First, trust nothing

A bot can redefine browser functions. `navigator.webdriver` can be made to say anything. So before
collecting, the program gets itself tools it can rely on.

### A clean room

It creates an iframe, hides it, adds it to the page, and takes its `contentWindow`. A new frame has its
own complete set of built-in functions. Whatever a script did to the page's `Object` or `Reflect`, the
frame has fresh ones. The program keeps what it needs and removes the frame.

### Is this function native?

A built-in function turned into text looks like this:

```js
function get webdriver() { [native code] }
```

A replacement shows its source. So the program tests with a regular expression. An obvious counter is to
replace `toString` as well. The program expects that: it uses the clean room's `toString`, bound so that
the page's copy is never involved.

### Do not read properties, look them up

Reading `event.screenX` would trust whatever is there. The program does this instead:

```text
       ┌─────────────────────┐
       │ start at the event  │
       └──────────┬──────────┘
                  ▼
 ┌─────────────────────────────────┐   no    ┌───────────────────────────┐
 │ getOwnPropertyDescriptor:       ├────────▶│ getPrototypeOf:           │
 │ is "screenX" defined here?      │◀────────┤ go one level up           │
 └────────────────┬────────────────┘  again  └───────────────────────────┘
                  │ yes
                  ▼
 ┌─────────────────────────────────┐   no    ┌───────────────────────────┐
 │ take its getter.                ├────────▶│ reject, and mark it       │
 │ Is the getter native?           │         └───────────────────────────┘
 └────────────────┬────────────────┘
                  │ yes
                  ▼
 ┌─────────────────────────────────┐
 │ getter.call(event)              │
 └─────────────────────────────────┘
```

It climbs the prototype chain to where the property is really defined, takes the getter, checks it, and
calls it directly. A value planted on the event itself is noticed, because the search finds the wrong
kind of thing first.

This one motif, written out again and again, is a good part of the program's length. The pointer
collector alone does it for eleven properties.

### Is this event real?

Browsers mark events caused by a user with `isTrusted`. Events made by a script say `false`. Each handler
checks that:

- `isTrusted` comes from a native getter;
- it is true;
- the event's prototype is the real `PointerEvent` or `KeyboardEvent`.

A failed event is not simply ignored by the pointer collector. It is **counted**. A page with rejected
events is a finding.

### If setup fails

When the clean lookups fail, the collector installs handlers that do nothing and raises a "degraded" flag.
It reports that it could not work, which says something too.

## Behaviour

### Pointer

The largest. Three handlers on the page's body:

- **Move** adds up distance travelled.
- **Press and release** write a record: how long, where inside the element, size of the element, pressure
  and contact size. Records go in a ring of sixteen, so only recent ones are kept.
- **Move, again**, now for timing.

The timing part is clever. A mouse reports at a fixed rate, often every 8 ms. The browser delivers events
less often, once per frame, but lists the reports in between as *coalesced events*. The collector takes
the gaps between those and keeps a running average and its spread. In effect it **measures the mouse's
hardware clock**. Real hardware has a steady rate with a little jitter. Events from a script have no
hardware behind them.

It also counts how many events came from a mouse, and which element was hit, by looking for the nearest
focused element or label.

### Keyboard

This collector is about rhythm, not text. For each key it measures:

- press to next press;
- press to release (how long a key is held);
- release to the next press, and press to the next release, which show how keys overlap;
- a running average and spread of the first.

It does not store times. Each gap goes into one of 25 **buckets on a logarithmic scale**, and only the
counts are kept. On such a scale, 80 against 110 ms is a clear difference while 1,000 against 1,030 is not,
which suits human timing. Four small histograms describe a person's typing without a record of it. Long
pauses are thrown away.

Which keys were pressed is used internally to pair each release with its press. The report we read holds
the histograms, not the text.

### Focus and fields

When a field gets focus, the collector builds an identity for it: tag, ID, name, type, autocomplete, and
the same for a few ancestors, hashed to a number. For each field it stores this hash and a few *lengths*,
not contents.

The order of focus gives a path through the form, folded into a checksum. If the paste switch is on, it
counts pastes per field. At report time it also checks attributes on each field, which can show autofill.

People go through a form in an order, with pauses. Scripts often set values without ever giving focus.

### Scroll and visibility

A scroll sampler checks position every 100 ms. It records only changes, whether the direction flipped, and
drops old entries.

Another reads the browser's own history of when the tab was visible or hidden. A tab that was never visible
is unusual for a person.

## The page

These are the least expected ones. They read **what is on the site's page**. They run only in the main
mode.

| Looks at | How |
|---|---|
| Form fields | names, types and labels of the first few inputs |
| Login intent | do the fields and the page text match certain words? Sends only true or false |
| Error states | is a field marked invalid, or *coloured red*? |
| Text changes | counts matches of a pattern in the first 5,000 characters, over time |
| Checkout total | finds the word "total" near a currency amount and keeps the amount |
| Address forms | sorts fields into postcode, country, shipping, billing, "same as" checkbox |
| Labelled lines | finds lines matching a pattern, using the lines around them as context |

The error check shows how much thought went in. Not every site uses the `aria-invalid` attribute. So the
program takes the computed border and background colour of the field and its parent, pulls out the red,
green and blue values, and decides whether red dominates. It looks at the page as a person would.

Why would a bot detector do this? A likely answer is that it wants to know *what is being attempted*. Ten
failed logins in a row look like password guessing. A small total with card errors looks like testing of
stolen cards. The page's error messages show the outcome, and the outcome can say more than the mouse.

It is also the part site owners should know about. The amount in a checkout, and choices in an address
form, can be read by this code. See the privacy notes in [chapter 6](06-signals.md).

## The machine

- **Graphics.** Makes a canvas, asks WebGL for the vendor and model of the GPU, and counts supported
  extensions. Virtual machines often have a software renderer that says so.
- **Processor and memory.** Number of cores, rough memory size, storage quota.
- **Battery.** Level, charging state, times. Desktops and servers report a constant.
- **API surface.** Takes a fixed list of speech, media and network interfaces and counts the properties on
  each prototype. A count is a compact fingerprint of the browser *version*: new properties come with
  almost every release. A missing interface reports a marker, so the length never changes.
- **`navigator.webdriver`.** The official "I am automated" flag. Still read, though every bot hides it.
- **Android bridge.** Is there an object that apps inject into a web view?

## Time

- **Page timing**: when the document was ready, when it finished loading, when the first input came.
- **A clock** in hundredths of a second.
- **The collectors' own durations**, as in [chapter 2](02-botguard-vm.md).

## From outside

Two collectors wait for something from others:

- One attaches to a promise that the host may provide, and yields until the value arrives.
- One puts a function on `window`. If it is called with a media stream, it reads the video track's label,
  device ID and facing direction. It does **not** open a camera. It only looks at a stream the page
  already has and hands over. It runs in the second mode only.

## Patterns that repeat

**Report changes, not samples.** Every scanner compares with its last result and stores only a difference.

**Back off.** Page scanners run after 500 ms, then 1,000, then 1,500. Early changes matter most, and later
ones should not cost battery.

**Bounded memory.** Every list has a limit and drops its oldest entries. The signal cannot grow, however
long the tab is open.

**Missing is a value.** `-1`, `-2` and the text `"null"` stand for different kinds of missing: not there,
there but empty, refused. The distinction is itself a fingerprint.

**Same shape always.** Off, broken or absent, each collector sends one signal.

---

Previous: [4. The program generator](04-program-generator.md) | [All chapters](../README.md#chapters) | Next: [6. Signals and the payload](06-signals.md)
