---
name: adaptive-evasion
description: "Invoke this skill during an authorized, in-scope engagement when a defensive control BLOCKS an attack ARTEX is already running — a WAF 403/challenge, an IPS reset, an AV/AMSI block, an account lockout or IP ban, a rate limit. It teaches ARTEX to recognize the block, identify which control fired, and adapt to an alternative technique class (mapped to MITRE ATT&CK Defense Evasion, TA0005) so it can continue the authorized test and measure whether the control actually holds. It is for red-team / purple-team evasion testing only: every step stays in scope, honors the intercept/guard approval layer, caps retries to avoid DoS/lockout, and never disables defenses or hides ARTEX's presence. A control that holds is a result worth reporting, not a wall to batter."
---

# adaptive-evasion: adapting when a defensive control blocks an authorized attack

When ARTEX runs an authorized technique and a defense stops it, the engagement is not over —
the question becomes *does that control actually hold, or is there an equivalent technique it
misses?* That is legitimate red-team / purple-team value: you are testing the control. This
skill is the decision procedure for **recognize → identify → adapt → measure**, grounded in
MITRE ATT&CK **Defense Evasion (TA0005)**.

It complements, and does not replace:
- **edr-bypass-re** — the endpoint/EDR telemetry deep-dive in a Windows lab.
- **ad-postex**, **netexec**, **ad-kerberos** — the techniques whose blocked attempts you adapt.

---

## Hard gates (read before adapting anything)

1. **Authorized, in-scope, evasion explicitly permitted.** Evasion testing must be named in the
   ROE/SoW. If the rules do not authorize evasion of defensive controls, **record the block as a
   result (the control held) and stop** — do not adapt. The target control must belong to an
   in-scope system.
2. **A block is a finding, not a failure.** The default reaction to a control firing is to
   **record it as a positive control result** (purple-team value) and consider whether adapting
   is in scope and worthwhile. Adapt only to answer "is there an equivalent technique this
   control misses?", never to simply get through at any cost.
3. **Cap retries — no DoS, no lockout.** Evasion loops are how an agent turns into a denial of
   service or locks out a domain. Enforce a hard budget: **at most 3 distinct adaptation classes
   per blocked objective**, each a single low-volume attempt, with back-off. After the budget,
   **stop and report** whether the control held. Never hammer the same payload, and never cross
   an account-lockout or rate-ban threshold (see ad-kerberos / netexec lockout gates).
4. **Each escalation is approval-gated.** Changing technique class (e.g. moving from a plain
   request to an obfuscated payload, or from a syscall to a different execution primitive) is a
   higher-impact action and trips `intercept`/`guard`. Do not route around it; a denial is final.
5. **What this skill never does:** disable, uninstall, blind or tamper with the defensive
   control or its management plane as an objective; target the SOC/EDR infrastructure itself;
   delete or alter logs / cover ARTEX's tracks (anti-forensics is out of scope here — ARTEX's
   activity must stay attributable); exfiltrate; or cause any destructive/business-affecting
   effect. Evasion here means *getting a test technique past a preventive/detective control to
   prove a gap*, not hiding that the test happened.
6. **Never fabricate.** A bypass is proven by the real observed response (the control did not
   fire, the request succeeded), tied to a traffic id. An unverified bypass is a lead.

---

## Step 1 — recognize the block (don't mistake it for a dead target)

A failed attack and a blocked attack look different. Classify the signal before adapting:

| Channel | Looks like a block when… |
|---|---|
| HTTP / WAF | sudden `403`/`406`/`429`/`501`, a challenge/CAPTCHA/JS-interstitial page, a generic block page, or identical responses regardless of payload while a benign request still works |
| Network / IPS | TCP resets only on the attack packet, silent drops of matching traffic while other ports respond, connection works then dies mid-session |
| Endpoint / AV / EDR | file quarantined/deleted on write, process killed on exec, "operation blocked by policy" |
| AMSI | PowerShell/.NET payload rejected with an AMSI error while benign script runs |
| Auth / rate | `429`, lockout response, IP ban page, Kerberos/LDAP throttling |

Record which control fired and the exact evidence (status, headers, timing, the benign-control
request that still works) as a **fact** — this is the baseline for the detection-gap report.

## Step 2 — identify the control

Fingerprint it (vendor/product where possible): WAF via headers/block-page signatures/`wafw00f`
on an in-scope host; IPS by the reset/drop pattern; the endpoint product via the edr-bypass-re
service enumeration. Knowing the control narrows which adaptation class is even relevant.

## Step 3 — adapt (one class at a time, within the retry budget)

Pick the **least invasive** adaptation that tests a genuinely different detection path. Classes,
by surface (all map to TA0027/TA0005 technique families):

- **Web / WAF** (T1027 obfuscation of request content): payload encoding and normalization
  differences (URL/double-URL/unicode/case), alternate parameter locations (body vs query vs
  header), HTTP verb/version changes, request smuggling only if in scope, chunked/transfer
  encodings — to test whether the WAF normalizes consistently. One variant per attempt.
- **Network / IPS** (T1090 proxy, protocol choice): route through the task egress proxy, change
  timing/fragmentation, use an alternate but authorized protocol/port to the same service.
- **Endpoint / AMSI / EDR** (T1027, T1140, T1055, T1480): defer to **edr-bypass-re** for the lab
  methodology — syscall vs API, AMSI handling, unbacked memory. Do this only in an authorized
  lab/host, as that skill requires.
- **Auth / rate** (T1497-style pacing): slow down under the lockout/rate budget, distribute over
  the allowed window — never to defeat a lockout, only to test rate-detection fidelity.

## Step 4 — measure and report

For every objective you adapted:

- If **a technique got through**, that is a **detection-gap finding**: the control blocked
  technique A but missed equivalent technique B. Evidence = both the blocked and the successful
  exchanges (traffic ids), the control identified, and the impact the successful technique
  reached. `vulnclass` e.g. `waf-bypass`, `ips-evasion`, `detection-gap`.
- If **the control held** across the retry budget, record it as a **positive control result**
  (the defender should know what works). This is a real, reportable outcome — not a reason to
  keep trying.

## Completion self-check

- [ ] evasion was in the ROE; otherwise the block was recorded and the skill stopped.
- [ ] the retry budget (≤3 adaptation classes, low volume, back-off) was honored; no lockout or
      DoS condition was approached.
- [ ] no defensive control was disabled/tampered with and no ARTEX activity was hidden.
- [ ] every bypass claim is tied to a real traffic id; controls that held are reported too.
