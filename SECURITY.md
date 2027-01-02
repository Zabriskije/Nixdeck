# Security policy

## Report a vulnerability

Please do not open a public issue. [Report it privately on GitHub](https://github.com/zabriskije/nixdeck/security/advisories/new).

Say which version you use (Settings, About), what an attacker could do, and how to reproduce it. We will answer there, and publish an advisory once a fix is out. You will be credited, unless you prefer not to be.

## Supported versions

Security fixes only go into the latest release, so please update before reporting.

## What Nixdeck can do on your machine

Nixdeck does not run as root, but whoever signs in has a lot of power:

- It uses the Docker or Podman socket, which is equivalent to root access.
- With the stack editor on, it can rewrite the containers' Nix files and rebuild the system.

So keep it behind HTTPS or a VPN, and use `auth = "none"` only where something else already controls who gets in.

These are by design, not vulnerabilities. Getting any of this **without** signing in is one, and so is reading a secret through the app.
