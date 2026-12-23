#!/bin/sh
# Takes rolly off a Mac or Linux: removes the program that install.sh put in ~/.rolly/bin. It never
# removes your contacts, photos, backups or settings, and it does not edit your shell's settings.
#
#   curl -fsSL https://raw.githubusercontent.com/agentic-incubator/rolly/main/uninstall.sh | sh
#
# Everything is inside main, called on the last line, so a download cut short runs nothing.
set -eu

main() {
	if [ -z "${HOME:-}" ]; then
		printf 'rolly uninstall: HOME is not set, so there is nowhere to look.\n' >&2
		exit 1
	fi
	bin=$HOME/.rolly/bin
	if [ -e "$bin/rolly" ]; then
		rm -f "$bin/rolly" "$bin/.rolly.new"
		rmdir "$bin" 2>/dev/null || true # only if nothing else is in it
		printf 'Removed %s\n' "$bin/rolly"
	else
		printf 'There is no rolly program in %s, so nothing was removed.\n' "$bin"
	fi

	if [ -d "$HOME/.rolly" ]; then
		printf '\nYour contacts, backups and settings were left where they are, in %s\n' "$HOME/.rolly"
		printf 'Delete that folder yourself only if you want them gone for good.\n'
	fi
	printf '\nIf you added them, also remove:\n'
	printf '  - the line with .rolly/bin in your shell settings file (~/.zshrc or ~/.bashrc)\n'
	printf '  - rolly from the settings of any AI agent you connected\n'
	printf 'If rolly is still running, stop it with Ctrl+C in its window.\n'
}

main "$@"
