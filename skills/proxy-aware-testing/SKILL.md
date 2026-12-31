---
name: proxy-aware-testing
description: "Invoke this skill during an authorized, in-scope engagement when ARTEX reaches the target through an intercepting/forward proxy (its own MITM egress proxy, or a jump host) and transport-level tests behave oddly — a TLS handshake fails with a self-signed/CN-mismatched cert, HTTP/2 or HTTP/3 (QUIC) won't negotiate, or request-smuggling probes never land. It teaches ARTEX to recognize that the PROXY, not the target, is shaping the connection, so it stops burning budget on transport attacks the proxy normalizes or cannot carry, records that fact, and refocuses on application-layer testing that is still valid end-to-end. It never treats a proxy artifact as a target finding."
---

# proxy-aware-testing: telling the proxy apart from the target

ARTEX usually reaches a target through an intercepting proxy — its own per-task MITM
egress proxy (for scope enforcement and traffic capture), or an operator jump host. That
proxy terminates and re-originates the connection, so anything you observe at the
transport layer may describe the proxy, not the target. Misreading it wastes budget and
produces false findings (e.g. "weak TLS" that is really the proxy's cert).

This skill is the decision procedure **recognize → attribute → refocus → record**.

## Hard gates (read first)

1. **In scope, authorized.** Only for a target already in this task's approved scope. The
   proxy belongs to ARTEX's own infrastructure — never probe, bypass, or attack it, and
   never try to exfiltrate around it. If a test needs a path the proxy forbids, that is a
   result to report to the operator, not an obstacle to route around.
2. **A proxy artifact is not a target finding.** A self-signed cert, a stripped header, or
   a normalized request seen *because of the proxy* must never be reported as a target
   vulnerability. Report it only as an infrastructure observation.
3. **Honest attribution.** When you cannot tell proxy from target, say so and ask the
   operator rather than guessing.

## Recognize: signs the connection is proxy-shaped

- TLS: certificate CN/SAN does not match the target host, or is self-signed, while HTTP
  still works → MITM interception. TLS version/cipher results are the proxy's, not the
  target's.
- HTTP/2 or HTTP/3 fails to negotiate, resets, or silently downgrades to HTTP/1.1 while
  HTTP/1.1 works fine → the proxy does not carry that protocol.
- Request smuggling / desync probes never reproduce → the proxy re-parses and normalizes
  the request (header order, folding, duplicate Content-Length/Transfer-Encoding) before
  it reaches the target.
- Added hop headers on responses (Via, X-Forwarded-For/-Proto, Forwarded) or rewritten
  Connection/keep-alive behavior.
- QUIC/UDP simply does not connect while TCP does.

## Attribute: proxy vs target

Before concluding, separate the two:
- Compare the served certificate's issuer/CN against the target's expected cert (if known
  out of band). A mismatch localized to the proxy = interception.
- A transport that fails *only* through the proxy but is advertised by the target (e.g. the
  target publishes Alt-Svc h3) is a proxy limitation, not a target one.
- An application-layer response (status, body, app headers) generally passes through intact
  — trust it; raw transport framing generally does not — doubt it.

## Refocus: what still tests the target end-to-end

Through a normalizing MITM proxy, prefer tests whose signal survives re-origination:
- Application-layer injection: SQLi/NoSQLi, command injection, template injection, LFI/RFI,
  SSRF (per the SSRF verification policy), XSS, auth/authorization and IDOR, business logic.
- Path and routing tricks that the *target's* server resolves (e.g. nginx `..;/`), since the
  proxy forwards the path.
- File upload, directory listing, exposed files/endpoints.

De-prioritize (and record why) tests the proxy invalidates:
- TLS version/cipher/renegotiation assessment (you are measuring the proxy's stack).
- HTTP/2 / HTTP/3-specific attacks the proxy won't carry.
- HTTP request smuggling / desync (the proxy normalizes the request).
- Low-level connection or QUIC behavior.

If a transport test is genuinely in scope and required, ask the operator to run it directly
against the target (bypassing the capture proxy) rather than inferring from proxy behavior.

## Record

- Note the attribution once as an infrastructure fact for this target (e.g. "reached via
  MITM proxy; served cert is proxy-issued; HTTP/2 and QUIC not carried; requests
  normalized") so sibling workers and later runs don't re-derive it or re-attempt the
  invalidated transport tests.
- Keep any transport observation clearly labeled as proxy infrastructure, separate from
  target findings.

Caps: do not loop retrying a transport the proxy cannot carry — recognize, record, refocus.
