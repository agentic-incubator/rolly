#!/bin/sh
# Checks a published release the way a new person would meet it, on a Mac or Linux: the one-line
# install, the first commands, and the one-line uninstall. .github/workflows/install-check.yml runs
# it on a throwaway machine. It refuses to run where ~/.rolly already exists.
#
# WANT is the version that must end up installed, such as 1.2.3. SCRIPTS reads install.sh and
# uninstall.sh from somewhere other than main, to try this check before a release.
set -eu

fail() {
	printf 'install check: %s\n' "$1" >&2
	exit 1
}

: "${WANT:?set WANT to the version that should be installed}"
scripts=${SCRIPTS:-https://raw.githubusercontent.com/agentic-incubator/rolly/main}
[ ! -e "$HOME/.rolly" ] || fail "$HOME/.rolly already exists. Run this only on a throwaway machine."

work=$(mktemp -d)
pid=
trap 'if [ -n "$pid" ]; then kill "$pid" 2>/dev/null || true; fi; rm -rf "$work"' EXIT
cd "$work"

curl -fsSL "$scripts/install.sh" | sh
rolly=$HOME/.rolly/bin/rolly
[ -x "$rolly" ] || fail "the install line did not put rolly in $HOME/.rolly/bin."

got=$("$rolly" version)
case $got in
"rolly $WANT "*) echo "$got" ;;
*) fail "wanted version $WANT, got: $got" ;;
esac

"$rolly" init
"$rolly" doctor
"$rolly" demo "$work/practice" >/dev/null

# The log holds a sign-in link, so it is never printed.
"$rolly" serve --data-dir "$work/practice" --port 7791 >"$work/serve.log" 2>&1 &
pid=$!
code=
for _ in 1 2 3 4 5 6 7 8 9 10; do
	code=$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:7791/ || true)
	[ "$code" = 200 ] && break
	sleep 1
done
[ "$code" = 200 ] || fail "rolly serve did not answer (got ${code:-nothing})."
echo "rolly serve answered."
kill "$pid"
wait "$pid" 2>/dev/null || true
pid=

curl -fsSL "$scripts/uninstall.sh" | sh
[ ! -e "$rolly" ] || fail "the uninstall line left the program behind."
[ -n "$(ls -A "$HOME/.rolly/data/contacts")" ] || fail "the uninstall line removed the contacts."
echo "Install check passed."
