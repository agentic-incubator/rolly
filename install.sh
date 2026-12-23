#!/bin/sh
# Installs rolly on a Mac or Linux: downloads a release, checks that it arrived intact and puts the
# program in ~/.rolly/bin. It does not touch your contacts or your shell's settings files.
#
#   curl -fsSL https://raw.githubusercontent.com/agentic-incubator/rolly/main/install.sh | sh
#
# ROLLY_VERSION=1.2.3 picks a release other than the newest. ROLLY_DOWNLOAD_URL reads the releases
# from somewhere else, which the tests use.
#
# Everything is inside main, called on the last line, so a download cut short runs nothing.
set -eu

fail() {
	printf 'rolly install: %s\n' "$1" >&2
	exit 1
}

fetch() { # fetch <url> <file>
	case $1 in
	https://*) curl -fsSL --proto '=https' --proto-redir '=https' -o "$2" "$1" ;;
	http://127.0.0.1:*) curl -fsS -o "$2" "$1" ;; # the tests' own pretend server
	*) return 1 ;;
	esac
}

sha256() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d ' ' -f 1
	else
		shasum -a 256 "$1" | cut -d ' ' -f 1
	fi
}

main() {
	for tool in curl tar; do
		command -v "$tool" >/dev/null 2>&1 || fail "this needs $tool, which is not installed."
	done
	command -v sha256sum >/dev/null 2>&1 || command -v shasum >/dev/null 2>&1 ||
		fail "this needs sha256sum or shasum to check the download, and neither is installed."
	[ -n "${HOME:-}" ] || fail "HOME is not set, so there is nowhere to install to."

	case $(uname -s) in
	Darwin) os=darwin ;;
	Linux) os=linux ;;
	*) fail "this script is for a Mac or Linux. On Windows use install.ps1." ;;
	esac
	case $(uname -m) in
	x86_64 | amd64) arch=amd64 ;;
	arm64 | aarch64) arch=arm64 ;;
	*) fail "there is no download for this kind of processor ($(uname -m))." ;;
	esac

	base=${ROLLY_DOWNLOAD_URL:-https://github.com/agentic-incubator/rolly/releases}
	version=${ROLLY_VERSION:-}
	version=${version#v}

	work=$(mktemp -d)
	trap 'rm -rf "$work"' EXIT
	trap 'exit 1' HUP INT TERM

	if [ -n "$version" ]; then
		list=$base/download/v$version/checksums.txt
	else
		list=$base/latest/download/checksums.txt
	fi
	fetch "$list" "$work/checksums.txt" ||
		fail "could not get the list of downloads from $list. Is there a release yet, and are you online?"

	# The list names each file with its version, which says what the newest release is.
	line=$(grep -E "  rolly_[0-9A-Za-z.+-]+_${os}_${arch}\.tar\.gz\$" "$work/checksums.txt" | head -n 1) ||
		fail "this release has no download for $os on $arch."
	want=${line%% *}
	file=${line##* }
	version=${file#rolly_}
	version=${version%_"${os}"_"${arch}".tar.gz}

	printf 'Downloading rolly %s for %s on %s.\n' "$version" "$os" "$arch"
	fetch "$base/download/v$version/$file" "$work/$file" || fail "could not download $file."
	[ "$(sha256 "$work/$file")" = "$want" ] ||
		fail "the download does not match its checksum, so it was not installed. Try again."

	tar -xzf "$work/$file" -C "$work" rolly || fail "$file does not hold the rolly program."
	chmod 755 "$work/rolly"
	"$work/rolly" version >/dev/null || fail "the downloaded program does not run on this computer."

	bin=$HOME/.rolly/bin
	umask 077 # ~/.rolly also holds your contacts, so only you may open it
	mkdir -p "$bin"
	# Copy beside the old program, then swap them in one step.
	cp "$work/rolly" "$bin/.rolly.new"
	chmod 755 "$bin/.rolly.new"
	mv "$bin/.rolly.new" "$bin/rolly"

	printf 'Installed %s\n\n' "$bin/rolly"
	case :${PATH:-}: in
	*:"$bin":*) printf 'Next: rolly init\n' ;;
	*)
		printf 'To run rolly from any folder, add this line to your shell settings file\n'
		printf '(~/.zshrc on a Mac, ~/.bashrc on most Linux), then open a new terminal:\n\n'
		# shellcheck disable=SC2016 # printed as it should be typed
		printf '  export PATH="$HOME/.rolly/bin:$PATH"\n\n'
		printf 'Or run it by its full name now:\n\n  %s init\n' "$bin/rolly"
		;;
	esac
}

main "$@"
