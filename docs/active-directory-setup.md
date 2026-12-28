# Active Directory setup

How to point ARTEX at an Active Directory domain for an **authorized** internal
engagement. ARTEX has no magic "AD connector": you give it the same three things
a human pentester needs — **network reach**, an **authorized scope**, and
**credentials** — and the gated AD skills (`ad-kerberos`, `ad-postex`, `netexec`)
run the tooling that is already baked into the worker image.

> AD attacks are authenticated, noisy, and touch privileged accounts. Everything
> below stays under ARTEX's brakes: scope + deny-list, the intercept/guard
> approval layer (HITL), target pinning, and budgets. Nothing here overrides
> them, and nothing is auto-scoped.

---

## Overview — the four layers

| Layer | What you provide | Where |
|-------|------------------|-------|
| 1. Network | A route from the ARTEX host to the DC (VPN / internal NIC) | host networking overlay |
| 2. Scope | The DC + every host/subnet, authorized | `POST /api/tasks/{id}/scope` or the panel |
| 3. Credentials | Domain account(s) for the task (or none, for roasting) | `POST /api/tasks/{id}/credentials` or the panel |
| 4. Tools + policy | Nothing — the skills + worker image already have them | `ad-kerberos` / `ad-postex` / `netexec` |

---

## 1. Network — let the worker reach the Domain Controller

Workers reach a target **only through the per-task egress proxy** — never a free,
direct connection. For an internal AD, the **ARTEX host** must itself have a
route to that network (corporate VPN, an internal interface, a jump host, etc.).
ARTEX then channels worker traffic to it through the governed proxy.

Use a host-networking overlay so the stack can reach the host's VPN/internal
route:

```bash
# Internal engagement: share the host network stack (reaches the host/VPN route).
docker compose -f docker-compose.yml -f docker-compose.egress.yml up -d
```

- Address the DC by the **in-scope hostname or IP** you were given.
- If the DC is only reachable through a **SOCKS pivot**, the AD skills prefix
  `impacket` with `proxychains -q` (its config already points at the task proxy).
- Direct, non-proxied connections to anything outside scope are forbidden.

> **Clock skew.** Kerberos rejects tickets if the worker clock differs from the
> DC by more than ~5 minutes (`KRB_AP_ERR_SKEW`). Keep the ARTEX host's clock in
> sync with the domain; the skill notes skew as a blocker rather than faking a
> time.

**Ports that must be reachable** from the ARTEX host to the DC: LDAP `389`,
LDAPS `636`, SMB `445`, Kerberos `88`, and (for some enumeration) global catalog
`3268/3269` and DNS `53`.

---

## 2. Scope — authorize the DC and the hosts

Every host ARTEX touches must be inside the task's authorized scope. Add the DC,
the AD DNS domain, and/or the internal subnet. Valid `kind` values:
`company | root_domain | subdomain | ip | cidr | icp | keyword | app`.

In the panel: open the task → **Scope** → add entries. Or via the API:

```bash
BASE=http://127.0.0.1:8787
TOKEN=$(curl -fsS -X POST "$BASE/api/auth/login" -H 'Content-Type: application/json' \
  --data '{"username":"admin","password":"…"}' | jq -r .token)
AUTH=(-H "Authorization: Bearer $TOKEN")
TASK=123   # the task id

# the DC by IP
curl -fsS "${AUTH[@]}" -H 'Content-Type: application/json' -X POST \
  "$BASE/api/tasks/$TASK/scope" \
  --data '{"kind":"ip","value":"10.0.0.5","reason":"DC01, authorized ROE #4"}'

# the whole internal subnet (optional, broader)
curl -fsS "${AUTH[@]}" -H 'Content-Type: application/json' -X POST \
  "$BASE/api/tasks/$TASK/scope" \
  --data '{"kind":"cidr","value":"10.0.0.0/24","reason":"internal lab subnet"}'

# the AD DNS domain
curl -fsS "${AUTH[@]}" -H 'Content-Type: application/json' -X POST \
  "$BASE/api/tasks/$TASK/scope" \
  --data '{"kind":"root_domain","value":"corp.local","reason":"target domain"}'
```

Material harvested from a host **outside** scope is intel — never a finding, and
never auto-added to scope.

---

## 3. Credentials — give the task a domain account

AD work is usually credentialed. Add credentials **per task** (stored encrypted;
the API masks them on read). In the panel: task → **Credentials**. Or:

```bash
curl -fsS "${AUTH[@]}" -H 'Content-Type: application/json' -X POST \
  "$BASE/api/tasks/$TASK/credentials" \
  --data '{"domain":"CORP.LOCAL","username":"jdoe","password":"S3cr3t!","note":"test account, ROE"}'
```

- Fields: `domain`, `username`, `password`, `note`. An empty password is allowed
  — the **"agent generates"** mode, where ARTEX validates credentials it obtains
  (e.g. a cracked roasting hash) rather than being handed one.
- **No credentials needed** for AS-REP roasting (`DONT_REQ_PREAUTH` accounts) or
  Kerberos user enumeration (`kerbrute`) — those can start cold.

---

## 4. Run — goal, profile, approvals

Create the task (panel or `POST /api/tasks`) with a concrete goal, e.g.:

> *"Enumerate and roast the CORP.LOCAL domain against DC01 (10.0.0.5); report
> any crackable credential and measure its impact."*

Then start it (`POST /api/tasks/{id}/control` `{"action":"resume"}`). The planner
activates the AD skills, which run the right tool for the authorized profile:

**Offline profile (recon + roasting)** — low-noise, needs at most one account:
- `impacket-GetUserSPNs` — Kerberoasting (TGS for SPN accounts).
- `impacket-GetNPUsers` — AS-REP roasting.
- `ldapsearch`, `smbclient`, `kerbrute` — read-only enum.
- Crackable material is pulled, then cracked **off the network**. A roastable
  ticket or a hash is a *lead*, not a finding until the credential is validated
  and the impact is measured.

**Credentialed-execution profile** — **explicit written permission only**; each
of these trips the intercept/guard approval layer:
- `impacket-secretsdump`, `impacket-psexec`, `impacket-wmiexec`, DCSync.
- `netexec` (NetExec) for credentialed sweeps.
- `bloodhound-python` / `certipy-ad` (ADCS) for attack-path and cert abuse.

### Password spraying — the one that locks accounts

Spraying (`kerbrute passwordspray`) is **gated**: written permission only. The
skill reads the domain `lockoutThreshold` from LDAP first, stays at least one
attempt below it per window, and records the window used. Never spray without
authorization.

---

## Governance recap (what ARTEX will *not* do)

- It will **not** run any credentialed execution, DCSync or spray without an
  approval — those pass the HITL gate every time.
- It will **not** disable or tamper with security controls, target the
  monitoring/SOC plane, or hide its own activity.
- It will **not** cause denial-of-service or account lockout (hence the spray
  lockout guard and bounded retries).
- It will **not** treat out-of-scope loot as a finding or widen scope on its own.

See the skill files for exact invocations: [`skills/ad-kerberos/SKILL.md`](../skills/ad-kerberos/SKILL.md),
[`skills/ad-postex/SKILL.md`](../skills/ad-postex/SKILL.md),
[`skills/netexec/SKILL.md`](../skills/netexec/SKILL.md).

## Quick checklist

- [ ] ARTEX host has a route to the DC (VPN/NIC); started with the host-network overlay.
- [ ] DC IP / subnet / AD domain added to the task scope.
- [ ] Domain credentials added to the task (or roasting-only, no creds).
- [ ] Clock in sync with the DC (±5 min).
- [ ] ROE profile chosen; credentialed/spray actions left for explicit approval.
