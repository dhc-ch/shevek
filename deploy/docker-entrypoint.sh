#!/bin/sh
# Entrypoint of the all-in-one image. With SHEVEK_ADMIN_PASSWORD set, the
# superuser (SHEVEK_ADMIN_USER, default admin) is created before the server
# starts, and its password is reset to that value on every start. A password
# the LOCAL_PASSWORD_MIN_* rules refuse is reported, and the server starts.
set -e
if [ "$1" = "serve" ] && [ -n "$SHEVEK_ADMIN_PASSWORD" ]; then
	shevek createsuperuser --username "${SHEVEK_ADMIN_USER:-admin}" ||
		echo "shevek: the superuser was not created or updated; starting anyway" >&2
fi
exec shevek "$@"
