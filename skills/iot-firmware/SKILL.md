---
name: iot-firmware
description: "Invoke this skill for authorized analysis of IoT/embedded firmware images you are permitted to assess: unpacking and extracting filesystems (binwalk/unblob), inventorying components and versions, finding hardcoded credentials/keys/certificates, world-writable or backdoor accounts, insecure update mechanisms, and vulnerable services, and reversing interesting binaries (hands off to the ghidra/rea skills) — turning each into an evidence-backed finding. Static, lab-only analysis by default; interacting with a live device or deploying modified firmware requires explicit written authorization and trips the approval layer."
---

# iot-firmware: embedded firmware analysis under program-policy gates

Use this skill when the scope includes a firmware image or an embedded/IoT device you may assess.
It is primarily **static, lab-only** analysis of an image the engagement provides; it complements
the `ghidra` and `rea` reverse-engineering skills (hand individual binaries to them).

## Hard gates (read before running ANYTHING)

1. **Scope and ROE.** Only images/devices the engagement authorizes. Firmware often contains
   third-party and proprietary code; findings about out-of-scope components are intel, not
   findings.
2. **Static by default.** Unpacking and analyzing an image in the isolated worker is low risk.
   **Flashing a device, interacting with a live unit over the network/JTAG/UART, or deploying
   modified firmware is post-exploitation** and requires written authorization; it trips the
   approval layer.
3. **Handle images as untrusted data.** Extract into a dedicated directory; never execute
   extracted binaries on the host or import code from the image. Pass paths as arguments.
4. **Evidence first.** A string that looks like a password is a lead; the finding exists once you
   have the file path, the exact value's location, and why it is reachable, bound as evidence.

## Recommended tooling

`binwalk`, `unblob`, `firmware-mod-kit`, `sasquatch` (SquashFS), `jefferson` (JFFS2), `cpio`/`dd`
for extraction; `trufflehog`/`gitleaks` and `grep`/`strings` for secrets; `checksec`, `nm`,
`readelf` for binary posture; the `ghidra`/`rea` skills for deep reversing. If a tool is not in
the task image, record the gap as a fact and proceed with what is available.

## Methodology

1. **Triage the image.** `binwalk`/`unblob` to identify sections (bootloader, kernel, rootfs,
   overlays), compression and filesystem types. Extract the root filesystem into its own dir.
2. **Component inventory.** Enumerate the OS, busybox/toolchain versions, installed packages and
   services; match versions to known-exploitable CVEs. Note the init scripts and what starts at
   boot.
3. **Secrets & accounts.** Hunt hardcoded credentials, API keys, private keys, TLS certs,
   WPA PSKs; `/etc/passwd`+`/etc/shadow` for weak/backdoor accounts and crackable hashes (hand
   hashes to an offline cracking step within the impact budget).
4. **Update & boot security.** Is firmware signed/verified? Is the update channel authenticated
   (insecure OTA = remote compromise)? Secure boot present? These are high-impact findings on
   their own.
5. **Service exposure.** Default-listening services (telnet, dropbear, UPnP, custom daemons) and
   their configs; interesting binaries get handed to `ghidra`/`rea`.
6. **Qualify.** Reproduce the extraction path, bind evidence, state real impact (local vs remote,
   one device vs fleet), declare attack-path links.

## Non-goals

Never deploy modified or malicious firmware, never brick or persist on a device, never interact
with a live unit without its own authorization, and never redistribute proprietary firmware. This
skill finds and proves weaknesses in an image; it does not weaponize them.
