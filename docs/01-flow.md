# 1. The flow

From a script tag to a verified token, and which piece of code does what.

## Two places, not one

The most common picture of reCAPTCHA is "an iframe that watches you". That is half right. The same
engine file runs in **two** places, and they do different jobs.

| | In the site's page | In the anchor frame |
|---|---|---|
| Origin | the site's | Google's |
| Can see | the page: text, forms, pointer, keyboard, scripts | Google's cookies and storage |
| Does | runs the BotGuard programs, reads the page | talks to Google, keeps history, builds the request |
| Cannot | read Google's cookies | read the page |

Neither side is enough alone. An iframe on another origin cannot see a pointer moving over the
page around it. The page cannot send a request that looks like it came from Google's own frame. So
the design splits the work and joins it with a private message channel.

This is easy to get wrong, because the frame is the visible part and the encrypted program arrives
there. What settles it is what the program reads: the page's text and its form fields. Only code
in the page can do that.

## Step by step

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
      ├── timeline of the steps ───┼───────────────────────────▶│                       │
      │                            ├── follow-up, ~2 s later ──▶│                       │
      │                            │                            │                       │
      ├─────── form + token ───────┼────────────────────────────┼──────────────────────▶│
      │                            │                            │◀── token + secret ────┤
      │                            │                            ├─── verdict, score ───▶│
      │                            │                            │                       │
```

### 1. The loader

`api.js` is tiny. It names the current **release**, a random-looking ID that appears in the path of
the engine file, sets some timeouts, and inserts the engine's script tag.

This small file is a powerful switch. Release files are cached and never change, but the loader is
short-lived. By changing one line in it, Google moves every site in the world to a new engine
within minutes. No site owner does anything.

### 2. The engine

`recaptcha__en.js` is one minified file, over half a megabyte. It holds everything: the badge and
checkbox, the network code, the page-side client, the frame-side code, the BotGuard interpreter
and a generator that writes BotGuard programs. Which part runs depends on where it was loaded.

There is a separate build for each language, and the builds are not identical inside. Facts
learned from the English file do not all hold for the French one.

### 3. The anchor

The engine builds an iframe URL. It carries the site key, the page's origin, the language, the
release, the widget size and a random callback ID.

The HTML that comes back has one call that matters, `recaptcha.anchor.Main.init(...)`. Its argument
is a JSON array, escaped to survive inside a script tag. In it:

- **A session token.** Not the answer, just an ID that ties later requests to this one.
- **`bgdata`.** The encrypted *config program* ([chapter 2](02-botguard-vm.md)).
- **The site key's settings.** Among them is a list of plain integers. Each is a feature switch. The
  engine asks "is this number in the list?" in various places and behaves differently.

Those switches are worth a pause. They mean two sessions with the same engine can run different
code. One of them, for example, decides whether the generated program contains a paste listener at
all. When a capture disagrees with another, a switch is often why.

### 4. The channel

One side creates a `MessageChannel` and passes one end across with a single `postMessage`. From
then on, messages use the channel. Other scripts that listen for `message` events on the window
see the handover and nothing after it.

Messages are also encrypted. Each is an array of three: the ciphertext, a tag and an ID. The key is
derived from the tag and the ID, which sit right beside it, so this is not secrecy. It stops
someone who hooks the port from reading along without work.

The programs cross here too, sealed a second time inside the message.

### 5. The first run

The page side opens the programs and runs them: config first, then main. Main builds a hidden
iframe to get clean copies of browser functions, attaches listeners, starts timers and stops. It
reports **nothing** yet.

### 6. Collection

`execute()`, or a click on the box, starts the real work. The frame asks the page side for what it
has. The program runs a second time and this time takes a different path, straight to the code that
reports. Each value is encrypted on its own.

Around the BotGuard signals sits another layer: some eighty values collected by ordinary engine
code, some in the page and some in the frame. [Chapter 6](06-signals.md) describes them.

### 7. Reload

The frame sends a `POST` to `reload`. The body is protobuf: numbered fields with no names, most of
them optional. Broadly it holds:

- the session token and the release;
- the action name and the reason for the call;
- the encrypted payload;
- a summary of which DOM events happened and how often;
- a compressed picture of the global namespace;
- timings, including how the VM itself performed;
- anything stored from an earlier visit.

The answer starts with `)]}'`, an old trick that makes the response invalid as a script so that no
other site can load it with a script tag. After that comes JSON. It has either a token or a
request for a challenge, plus values for the frame to store for next time.

### 8 and 9. After the token

The page has its token, but the engine is not done. Two more requests go out:

- **A timeline**, sent from the *page*, without cookies. It lists when each step happened: loader,
  engine, anchor, execute, reload, with durations.
- **A follow-up**, sent from the *frame* about two seconds later. It is a whole new payload: the
  collectors run again.

The second one is interesting. It shows what happened *after* the token was given. A person's pointer
keeps moving after a click. In one real session the pointer count was 207 at the reload and 216 in
the follow-up.

### 10. Verification

The page passes the token to its own server, and that server asks Google. Until then nothing has
been decided. See [chapter 9](09-defense.md).

## When there is a challenge

The picture grid lives in a second iframe, the `bframe`. For widgets it is loaded early, before
anyone knows whether it will be needed.

1. The reload answer asks for a challenge and describes it: type, grid, target.
2. The frame loads the picture as **one image**. The tiles are cut in the browser.
3. The user picks tiles. In the "until there are none left" kind, each picked tile is replaced by a
   new one, which has its own token and arrives after a set delay.
4. The answer goes to `userverify` with the selected cells and timings.
5. The result is a token, or another challenge.

A wrong answer does not come back as an error. It comes back as a normal response holding the next
challenge. Code that only checks "did I get a string?" takes that for success.

The answer also carries evidence about *how* the box was used: time since the challenge appeared,
and which buttons were pressed. The pictures are only part of the test.

## The products are one machine

| Product | What the user sees | What the site gets |
|---|---|---|
| v3 | nothing | score from 0.0 to 1.0, action name |
| v2 checkbox | a box, sometimes pictures | pass or fail |
| v2 invisible | nothing, sometimes pictures | pass or fail |
| Enterprise | any of these | assessment with score and reasons |

On the wire, Enterprise uses different paths but the same message with the same field numbers. The
invisible widget is the checkbox flow with a different size parameter. The BotGuard program is
shared too: programs captured from both families matched in structure, instruction for instruction.

## Easily missed

**A token is not a pass.** v3 gives nearly everyone a token. The score stays on the server, and the
browser never sees it.

**A challenge is not proof of being caught.** Real Chrome with a new profile and real clicks got
pictures 4 times out of 4 in one test. A profile with history got the tick at once. Being unknown is
enough.

**History counts.** The frame stores data from each answer and sends it next time. That is why it
needs Google's origin: the same history then follows a browser across every site using reCAPTCHA.

---

[All chapters](../README.md#chapters) | Next: [2. The BotGuard VM](02-botguard-vm.md)
