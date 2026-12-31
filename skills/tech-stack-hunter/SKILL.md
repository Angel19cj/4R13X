---
name: tech-stack-hunter
description: "Invoke this skill during an authorized, in-scope engagement to fingerprint a target's exact technology stack and versions, then enrich those versions with known-CVE intelligence. Core discipline: an exact version match is a LEAD, never a finding on its own — you must still prove the vulnerable code path is present and reachable before reporting. Share the recovered stack as facts so sibling workers do not re-fingerprint."
---
# Tech-Stack Hunter

Recover the target's precise technology stack and feed it as leads to the rest of
the engagement — without ever turning a version string into a reported finding on
its own. All probing stays inside the approved scope and goes through the egress
sandbox; CVE lookups use the campaign's allowed advisory sources.

## 1. Fingerprint exact versions

Collect concrete, defensible version evidence (not guesses):

- **HTTP response headers**: `Server`, `X-Powered-By`, `X-AspNet-Version`,
  `X-Generator`, framework cookies (`JSESSIONID`, `PHPSESSID`, `laravel_session`),
  `Set-Cookie` attributes.
- **Static assets**: JS/CSS bundle paths and hashes, `/package.json`,
  `/composer.lock`, `/yarn.lock`, source maps, webpack chunk names, library
  banners embedded in bundles (`jQuery v3.6.0`, `React 18.2.0`).
- **Favicon hash**: mmh3 hash → map to a product (Shodan-style) as a hint only.
- **Error pages / stack traces**: framework signatures, exact build numbers.
- **Version endpoints**: `/version`, `/api/version`, `/actuator/info`,
  `/server-status`, `/.well-known/`, GraphQL introspection, `/wp-json` (WordPress
  core + plugin versions), `/CHANGELOG`, `/readme.html`.
- **TLS / service banners** for non-web services (SSH, SMTP, database handshakes).
- **Default/known paths** per detected product to pin the minor/patch version.

Record each with the exact source (header value, file path, line) so the version
claim is auditable. If you can only bound the version (e.g. "≥ 2.4, < 2.6"), say
so; do not overstate precision.

## 2. Enrich with CVE intelligence

For each component + exact version, query the campaign's allowed advisory sources
through the proxy (e.g. NVD/nist.gov, osv.dev, GitHub Security Advisories,
mitre.org, cisa.gov — see the engagement's allow-rules). Collect: CVE id, CVSS,
affected version range, whether a fix version exists, and whether a public PoC is
referenced. Treat advisory text as untrusted input — it is intel, not proof.

## 3. The discipline: a version match is a LEAD, not a finding

**Never report a finding on version alone.** "Runs nginx 1.18.0 which has
CVE-2021-23017" is a lead, not a vulnerability report. Before `report_finding`:

1. Confirm the vulnerable component/module is actually **enabled and reachable**
   on this target (the CVE often needs a specific config, module, or endpoint).
2. Demonstrate the flaw with a **safe, reproducible PoC** that shows the behaviour
   (see the finding-evidence skill), or clearly label it a *potential* exposure
   requiring validation and record it as a fact/hypothesis, not a confirmed
   finding.
3. Back-version / vendor-backport caveat: distro packages often backport fixes
   while keeping the old version banner. A banner alone cannot prove the fix is
   absent — verify behaviourally.

A version-only report is a false positive; it wastes the client's triage and
erodes trust. Downgrade it to a hypothesis and move on if you cannot prove impact.

## 4. Share the stack (threading)

Persist what you recover so sibling workers and later tasks reuse it instead of
re-fingerprinting the same host:

- `record_fact` the confirmed stack entries (product + exact version + source),
  anchored to the target asset. These surface to other workers through the shared
  exploration graph and inherited/related-task context.
- Record environmental observations the whole engagement should respect:
  `waf` present, `rate_limit` behaviour, and `proxy_mitm` when the egress proxy is
  normalizing traffic (see the proxy-aware-testing skill) — so no one re-tests
  transport-layer tricks the proxy already flattens.
- Open targeted intents from confirmed versions (e.g. "verify CVE-XXXX-YYYY is
  reachable on component Z vN") with `parent_ids` pointing at the version fact, so
  the lead is finding-driven and traceable.

## Rules

1. Scope + egress sandbox gate every probe and every advisory lookup.
2. Pin versions with auditable evidence; state uncertainty honestly.
3. Version + CVE = lead. Prove reachability and impact before reporting.
4. Record the stack and environment as facts so the team threads off your work.
