---
name: netexec
description: "Invoke this skill for authorized, in-scope network enumeration and credential validation across SMB (445), LDAP (389/636), WinRM (5985/5986), MSSQL, SSH and RDP using NetExec (nxc). It covers host/share/user enumeration, checking one credential across many hosts, and — only under explicit authorization and a strict lockout budget — password spraying. It gives the exact nxc invocations, routes them through the task network, and turns results into facts and evidence-backed findings. Spraying can lock out a whole domain; this skill enforces a per-window attempt budget below the lockout threshold and never overrides scope, the intercept/guard approval layer, or target safety."
---

# netexec: breadth enumeration & credential validation (nxc)

NetExec (`nxc`, the maintained successor to CrackMapExec) checks one thing across **many**
hosts: which hosts a credential is valid on, which shares are readable, which users exist. It is
how you turn a single cracked credential (from ad-kerberos / ad-postex) into a map of where it
actually works — before you reach for anything loud.

Protocols available: `nxc smb|ldap|winrm|mssql|ssh|rdp`.

---

## Hard gates (read before running anything)

1. **Authorization & scope.** Every host in your target list must be in the authorized scope.
   Pass an explicit in-scope list or CIDR you wrote; never scan the whole network "to see."
   One intent = one named pass (one protocol, one credential or one check) over an in-scope set.
2. **Spraying is destructive — treat it as its own gate.** A password spray can lock out every
   account in the domain. **Do not spray without explicit written permission.** Before any
   spray:
   - Read the domain lockout policy first: `nxc ldap "$DC" -u "$USER" -p "$PASS" -M get-desc-users`
     or `ldapsearch ... lockoutThreshold lockoutObservationWindow`. If you cannot read it, **do
     not spray.**
   - Stay **at least one attempt below `lockoutThreshold` per `lockoutObservationWindow`**, and
     wait out the window between rounds. Record the threshold, the window, and the budget you used.
   - One password across many users (spray), **never** many passwords against one user
     (that is brute force and is not authorized here).
3. **`--continue-on-success` off for spraying.** Stop at the first hit per user so you do not
   burn attempts. Use it only for read-only validation passes where lockout is not a risk.
4. **Credentialed execution is gated.** `nxc ... -x`/`-X` (command execution), `--sam`, `--lsa`,
   `--ntds`, `--dpapi` are high-impact and trip `intercept`/`guard`. They belong to ad-postex
   discipline (authorization, cleanup, impact measurement) — do not run them as a casual add-on.
5. **Routing.** Reach targets only on the per-task network / egress proxy, by in-scope host/IP.
   Through the SOCKS proxy, run nxc under `proxychains -q`. No direct out-of-scope connections.

---

## Enumeration (read-only, low risk)

```bash
# Host/SMB posture across an in-scope list (signing, SMBv1, OS, domain) — no creds needed.
nxc smb /workspace/hosts.txt

# With one valid credential: where is it valid, and what shares can it read?
nxc smb /workspace/hosts.txt -u "$USER" -p "$PASS" -d "$DOMAIN" --shares

# LDAP: enumerate users / describe accounts (also surfaces lockout policy and AS-REP-ables).
nxc ldap "$DC" -u "$USER" -p "$PASS" -d "$DOMAIN" --users
```

`(Pwn3d!)` in nxc output means the credential is **local admin** on that host — a high-value
fact; record which hosts, with the credential identity (not the secret).

## Credential validation across hosts (the main use)

```bash
# One credential, many hosts: map the real reach of a cracked/sprayed credential.
nxc smb /workspace/hosts.txt   -u "$USER" -p "$PASS" -d "$DOMAIN"
nxc winrm /workspace/hosts.txt -u "$USER" -p "$PASS" -d "$DOMAIN"   # where WinRM is usable
```

## Password spraying (GATED — see hard gate 2)

```bash
# ONE password, many users, lockout-aware. --continue-on-success omitted on purpose.
nxc smb "$DC" -u /workspace/users.txt -p 'Spring2026!' -d "$DOMAIN"
# Honor lockoutThreshold/Window: budget attempts below the threshold, wait out the window.
```

Hash spraying (pass-the-hash) uses `-H <NTLM>` in place of `-p`; the same lockout budget and
authorization apply.

---

## Turning results into facts and findings

Follow the **finding-evidence** skill.

- **Facts** (`record_fact`): SMB signing/SMBv1 posture per host, where a credential is valid,
  `(Pwn3d!)` hosts (local-admin reach), readable shares, enumerated users, the lockout policy
  and the spray budget you used. `source=tool_output`.
- **Finding** (`report_finding`) when a validated credential reaches something it should not
  (e.g. one low-priv credential is local admin across many hosts → credential-reuse / excessive
  local admin), or a readable share exposes secrets. Evidence = the specific hosts/shares and
  the identity, with the **credential identity, never the plaintext/hash** in the body. Severity
  follows the reach.
- A successful spray result is a **lead**: validate the credential's reach (above) and measure
  impact before reporting. SMBv1 or signing-disabled alone is a configuration finding, not proof
  of compromise.

## What does NOT belong here

- Out-of-scope or whole-network scanning, brute force (many passwords vs one user), and spraying
  without the lockout budget or written permission.
- Command execution / secret dumping (`-x`, `--sam`, `--lsa`, `--ntds`) — that is post-
  exploitation; use **ad-postex** with its gates.
- Never fabricate a host result, a `(Pwn3d!)`, or a traffic id.
