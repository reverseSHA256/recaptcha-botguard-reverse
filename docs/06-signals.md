# 6. Signals and the payload

BotGuard's 25 signals are one part of what is sent. This chapter covers the rest, and how the pieces
support each other. Field maps, keys and expected values are left out.

## The payload around the VM

The main payload is an array of about eighty positions. Some are filled by ordinary engine code in the
page, some in the frame, and one group holds the BotGuard output.

Many positions are three things together: the encrypted value, the number its key comes from, and how
long it took to get. The value goes through an XOR and then a **shuffle**. The shuffle explains a typical
false start. With short values it changes little, so decoding seems to work, and only longer ones come
out as noise.

Not every position holds data. Some are always empty, some are the same for everyone. They may be for
other products or may be noise.

### What else is in there

- **How the visitor arrived**: referrer, new load or reload, came from the same site.
- **The document**: scripts on the page, title, which element is active.
- **Changes to the page**: a mutation observer samples which attributes and tags change.
- **Storage**: which cookies the frame sees, by name; values stored by earlier answers.
- **Window geometry**: inner and outer size, position. Docked DevTools are visible here.
- **Integrity**: the engine's own hash.

## Every read is guarded

The engine expects reads to fail, and learns from *how*. It has a list of about 35 accessors. Each is
called inside a wrapper that records two things:

- **how it ended**: normally, with an exception, out of time, or with a special type;
- **a two-character digest** of the result.

A two-character digest cannot be turned back into a value. It can answer "is this the usual answer?" That
is enough. If a browser that claims to be Chrome throws where Chrome returns an empty string, the
mismatch is plain, and the true value does not matter.

Reads have a time budget too. A slow machine and a hooked function can both run out of it.

## The global namespace as a Bloom filter

One field describes *all* names on `window` and `document`. That is over five hundred names, too many to
send. The engine uses a Bloom filter.

1. Start with a row of zero bits.
2. For each name, compute a hash and set that bit.
3. Hash the hash, set another bit. Repeat a fixed number of times.

To ask "was `foo` there?", compute the same bits. If one is zero, the answer is **certainly not**. If all
are one, **probably**.

This fits the purpose very well:

- The size is fixed, whatever the page.
- A leftover from an automation tool is one extra name, and can be tested for by name.
- A standard name that is *missing* is certain, not just probable.
- The filter cannot be read as a list, so a sender does not see what it gives away.

The engine separately sends how many names went in, and how long the scan took. So the filter, the count
and the claimed browser version all have to fit together.

## Events, counted

Another field lists DOM events by type, with a count for each: so many pointer moves, so many key presses.
Types are written as short hashes of their names.

This overlaps with what the pointer collector reports. That is the point.

## The VM reports on itself

One group in the clear describes how the interpreter ran: number of slices, average, worst, share of total
time. It also lists the browser's "long tasks", moments when the page was blocked. These numbers come from
the real machine, the real page and the real load at that moment.

## The same fact, many times

Look at how often one fact turns up:

| Fact | Appears in |
|---|---|
| Pointer moves | pointer signal, event counts, VM run times, follow-up payload |
| Session length | clock signal, page timing, timeline, server's own clock |
| Browser version | user agent, client hints, API counts, namespace filter, TLS handshake |
| Location | time zone, language, IP address |
| First visit or not | cookies, stored values, cached files, arrival data |

This is the heart of the design. **No value is trusted, but all have to agree.** One lie is easy. A lie
about pointer moves has to be told in four places, by code in two origins, with matching times. And the
last column always has something the browser does not control, like the server's clock or the network
handshake.

```text
                      ┌───────────────────┐
                  ┌──▶│ pointer signal    ├───┐
                  │   └───────────────────┘   │
                  │   ┌───────────────────┐   │
┌───────────────┐ ├──▶│ DOM event counts  ├───┤   ┌────────────────┐
│ pointer moves ├─┤   └───────────────────┘   ├──▶│ do they agree? │
└───────────────┘ │   ┌───────────────────┐   │   └────────────────┘
                  ├──▶│ VM run times      ├───┤
                  │   └───────────────────┘   │
                  │   ┌───────────────────┐   │
                  └──▶│ follow-up payload ├───┘
                      └───────────────────┘
```

It also explains why an odd but honest browser can pass. Being unusual is not a contradiction.

## Below JavaScript

Some evidence is never touched by page code:

- **TLS and QUIC.** The opening message of a connection lists supported ciphers, extensions and their
  order. Each browser version has its own shape.
- **HTTP.** Header order, connection reuse, which requests share a connection.
- **Browser integrity headers.** Recent Chrome versions add headers of their own on requests to Google.
  Page code neither creates them nor sees them.
- **WebAssembly in a worker.** Some sessions of newer releases compute a value in a WASM module, off the
  main thread.

The direction is clear: away from what a script *says*, toward what the platform *shows*.

## Continuity

The answer to each request includes values to store. The next visit sends them back. Over time, a
browser builds a history that is hard to make up, because only Google can issue it.

It explains a common experience. A new private window gets pictures. Your daily browser does not.

## Privacy

Taken together, this is a lot of data: behaviour, device, storage, and parts of the page's content. Some
fair points on the other side: typing is reduced to histograms, field contents to lengths, and much of
the rest to digests and counts.

Still, page text is scanned, and in some cases an amount or a choice in a form is included. If you run
reCAPTCHA:

- say so in your privacy notice, in terms a visitor understands;
- find out whether you need consent where you operate;
- load it only on pages that need it. Google recommends loading v3 widely for better scores, so this is a
  real trade-off to decide, not to ignore;
- think twice about pages with health, financial or other sensitive content.

---

Previous: [5. The collectors](05-collectors.md) | [All chapters](../README.md#chapters) | Next: [7. Walkthrough: one program by hand](07-walkthrough.md)
