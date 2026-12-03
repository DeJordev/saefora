#!/bin/sh
# Forced command of the restricted backup account on the VPS. sshd runs it for
# every connection authorised by deploy/backup/authorized_keys.example, and it
# writes one consistent PostgreSQL dump in pg_dump's custom format to stdout.
#
# It accepts no input: a connection that requests any command, or a call with
# arguments, is refused before PostgreSQL is touched. The custom archive
# carries the server and pg_dump versions and the goose_db_version table, which
# restore-backup.sh uses to check schema compatibility, so nothing else is sent.
#
# Host contract: the account runs as the operating system user
# `saefora_backup`, which reaches PostgreSQL through local peer authentication
# as a role of the same name with CONNECT on the database and membership in
# pg_read_all_data. It reads no environment file and holds no password, and
# it dumps the `saefora` database of deploy/env/production.env.example.
#
# Exit status: 0 dump written, 1 pg_dump failed, 2 refused invocation.
set -eu

refuse() {
	printf 'vps-export-backup: %s\n' "$1" >&2
	exit 2
}

[ "$#" -eq 0 ] || refuse 'arguments are not accepted'
[ -z "${SSH_ORIGINAL_COMMAND:-}" ] || refuse 'requested commands are not accepted'

pg_dump --format=custom --no-password --dbname=saefora || {
	printf 'vps-export-backup: pg_dump failed\n' >&2
	exit 1
}
