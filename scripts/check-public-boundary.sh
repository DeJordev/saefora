#!/bin/sh
# Fails when a tracked file matches an ignore rule. That is how private
# planning material reaches the public repository: a forced add, or a rename
# into a position that an ignore rule no longer covers.
#
# `.gitignore` stays the single written denylist. This script enumerates no
# pattern of its own, so the two cannot drift apart. It reads no argument and
# no environment.
#
# It reports names, never contents: a private file whose name matches no
# existing pattern passes unnoticed.
set -eu

# `--no-index` is required. Without it Git reports every tracked path as not
# ignored, which is exactly the case under test.
offending="$(git ls-files -z | git check-ignore --no-index --stdin -z | tr '\0' '\n')"

if [ -n "$offending" ]; then
	printf 'Tracked files match a rule in .gitignore:\n%s\n' "$offending" >&2
	printf '%s\n' \
		'Private material must stay out of the public repository. Untrack each' \
		'path with `git rm --cached <path>`, or negate its rule in .gitignore' \
		'if the file is genuinely public.' >&2
	exit 1
fi
