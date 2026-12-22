# Security Policy

## Supported Versions

Only the latest commit on `main` and the currently deployed release of Sae Fora receive security updates.

## Reporting a Vulnerability

Please report security vulnerabilities privately using GitHub Private Vulnerability Reporting:

https://github.com/DeJordev/saefora/security/advisories/new

Do not open a public issue, pull request, or discussion for a security vulnerability.

Include a clear description of the issue, steps to reproduce it, and the potential impact if known.

## Scope

In scope:

- The Go API, worker, and admin binaries under `cmd/` and `internal/`
- The static web client under `web/`
- Deployment hardening, edge routing, backup, and automation configs under `deploy/`

Out of scope:

- Third-party upstream data providers (MeteoSIX, MeteoGalicia, OpenStreetMap, CartoCiudad, NGBE, Xunta de Galicia)
- Issues requiring physical access or compromised operator credentials
