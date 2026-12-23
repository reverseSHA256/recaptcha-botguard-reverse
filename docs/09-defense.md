# 9. Defense

If you use reCAPTCHA on a site, this is the useful part.

## The browser cannot keep a secret

Everything in these chapters came from code Google sends to every visitor. Client code can be
read, given time. So:

- treat a token as **evidence, not proof**;
- never decide anything in the browser;
- plan for some bots getting through.

## Check the token properly

Google documents the [verification call](https://developers.google.com/recaptcha/docs/verify).
A token lasts two minutes and can be checked once. On your server:

- [ ] `success` is true
- [ ] `hostname` is one of yours. Without this, a token made on another page may be accepted.
- [ ] `action` is the one you expected ([v3](https://developers.google.com/recaptcha/docs/v3) and
      Enterprise). A token from the home page should not open the login form.
- [ ] `score` is compared with a threshold chosen for *this* action
- [ ] a missing token, a timeout and an error each have a decided outcome
- [ ] the secret is only on the server

```go
type verdict struct {
	Success  bool    `json:"success"`
	Hostname string  `json:"hostname"`
	Action   string  `json:"action"`
	Score    float64 `json:"score"`
}

func allowed(v verdict, action string, hosts []string, minimum float64) bool {
	return v.Success &&
		slices.Contains(hosts, v.Hostname) &&
		v.Action == action &&
		v.Score >= minimum
}
```

Enterprise uses [assessments](https://docs.cloud.google.com/recaptcha/docs/create-assessment-website)
instead. They add reasons for the score, and you can report back which users turned out to be fraud.

## What the internals tell you

Some practical advice follows directly from the earlier chapters.

**Load it early on the page you protect.** The program collects from the moment it starts. Load it on
submit and it has seen nothing: no pointer, no typing, no path through the form.

**Call `execute()` when the user acts.** Tokens expire after two minutes. Called at page load, the token is
often dead by the time a form is sent, and it describes a visit that had not happened yet.

**Use a separate action name for each purpose.** `login`, `signup`, `checkout`. Scores then mean something
per action, and a token cannot be moved between them.

**Do not judge by the challenge.** Pictures mean "unknown", not "bot". A sudden rise in challenges for real
users may come from a new browser release or a privacy setting.

**Expect silence.** When something is wrong with a client, no error appears. The score falls. So log scores
per action, and set an alert on the distribution, not on single values.

**Allow it in your security policy.** The engine needs scripts and frames from Google. A strict
content security policy that blocks part of it can lower scores for everyone.

## Act by degrees

Do not only block or allow. Look at your own score distribution first, then for example:

| Score | Login page |
|---|---|
| high | let in |
| middle | ask for a second factor |
| low | slow down, or require email confirmation |

Middle scores include real people: new devices, privacy browsers, shared networks. Always leave
them a way through.

## Add layers that do not depend on the client

- Rate limits per account, not only per IP. Bots rotate addresses.
- Multi-factor login or passkeys. A stolen password alone should not be enough.
- Checks for passwords from known leaks.
- Watching outcomes: failed logins per account, sign-ups that never return, card declines.
- Making the abused action less profitable, with delays, limits or deposits.

## The economics

Obfuscation, constant releases and picture challenges do not make bots impossible. They set a
price per request. Your own controls add to it. Defense works once an attack costs more than it
earns, and stays that way after the next update.

---

Previous: [8. Method](08-method.md) | [All chapters](../README.md#chapters)
