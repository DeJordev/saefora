# Public code vs. private planning

[Galego](../../explanation/public-boundary.md)

This repository holds runnable code, executable contracts, and docs for behavior that already exists. Design reasoning is written here from scratch without internal planning filenames or tracking IDs, so every public claim can be checked against the code.

`make check-boundary` scans tracked paths and contents for private planning markers and credentials. `make check-docs` verifies relative Markdown links and checks that schema ER diagrams match the migration tables. Both run inside `make check`, though human review still catches meaning issues that scripts cannot see.

See [Make targets and quality gates](../reference/make-and-quality.md) for what each command checks.
