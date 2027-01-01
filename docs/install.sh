#!/bin/sh
# reLaTeX installer for Linux.
#
#   curl -fsSL https://sarielhp.github.io/relatex/install.sh | sh
#   curl -fsSL https://sarielhp.github.io/relatex/install.sh | sh -s -- --help
#
# It installs the system packages relatex needs (one sudo call, asked first),
# TeX Live (packaged when new enough, else optionally upstream into ~/.texlive),
# and the relatex release binaries. Read it before you run it; it is short.
#
# Interrupted upstream TeX Live install: install-tl has no resume (read from its
# source: it skips nothing already installed). After a failure it writes
# installation.profile in its working directory and says that rerunning the
# installer restarts the installation. Rerunning this script therefore RESTARTS
# the install from the beginning: it verifies a fresh installer download and runs
# install-tl again with the same profile over the partial ~/.texlive, which
# install-tl overwrites (TEXLIVE_INSTALL_NO_RESUME=1 stops its question about the old run).

set -eu

REPO=sarielhp/relatex
DOCS=https://sarielhp.github.io/relatex
RAW_URL=$DOCS/install.sh
TLNET=https://mirror.ctan.org/systems/texlive/tlnet
TEXDIR=$HOME/.texlive
MARKER=$TEXDIR/.relatex-installer
CACHE=${XDG_CACHE_HOME:-$HOME/.cache}/relatex-install
MIN_TEX_GB=10

PREFIX=$HOME/.local/bin
ASSUME_YES=0
NO_TEX=0
TEX_ONLY=0
DRY_RUN_TEX=0
WORK=

usage() {
    cat <<EOF
Usage: install.sh [options]

Installs reLaTeX on Linux: system packages, TeX Live and the relatex program.

Options:
  --yes            Accept the default answer to every question.
  --no-tex         Do not install or check TeX Live.
  --tex-only       Only install upstream TeX Live into ~/.texlive (no sudo).
  --prefix DIR     Install relatex into DIR (default: ~/.local/bin).
  --dry-run-tex    For testing: do the upstream TeX Live steps up to the
                   verified download and the profile, but do not run perl install-tl.
  --help           Show this help.
EOF
}

say() { printf '==> %s\n' "$*"; }
note() { printf '    %s\n' "$*"; }
warn() { printf 'warning: %s\n' "$*" >&2; }
die() {
    printf 'error: %s\n' "$*" >&2
    exit 1
}

cleanup() {
    if [ -n "$WORK" ] && [ -d "$WORK" ]; then
        rm -rf "$WORK"
    fi
}

have() { command -v "$1" >/dev/null 2>&1; }

# True when /dev/tty can be opened (stdin is the pipe, so questions use the tty).
have_tty() { ( : </dev/tty ) 2>/dev/null; }

# ask PROMPT DEFAULT(y|n): returns 0 for yes. --yes or no tty takes the default.
ask() {
    prompt=$1
    default=$2
    if [ "$default" = y ]; then
        hint='[Y/n]'
    else
        hint='[y/N]'
    fi
    if [ "$ASSUME_YES" = 1 ] || ! have_tty; then
        if [ "$ASSUME_YES" != 1 ]; then
            note "No terminal to ask on; taking the default for: $prompt"
        fi
        [ "$default" = y ]
        return
    fi
    printf '%s %s ' "$prompt" "$hint" >/dev/tty
    answer=
    read -r answer </dev/tty || answer=
    case $answer in
    [Yy]*) return 0 ;;
    [Nn]*) return 1 ;;
    *) [ "$default" = y ] ;;
    esac
}

# fetch URL FILE
fetch() {
    if have curl; then
        curl -fsSL --retry 3 -o "$2" "$1" </dev/null
    elif have wget; then
        wget -q -O "$2" "$1" </dev/null
    else
        die "need curl or wget to download files"
    fi
}

# fetch_stdout URL
fetch_stdout() {
    if have curl; then
        curl -fsSL --retry 3 "$1" </dev/null
    else
        wget -q -O - "$1" </dev/null
    fi
}

parse_args() {
    while [ $# -gt 0 ]; do
        case $1 in
        --yes | -y) ASSUME_YES=1 ;;
        --no-tex) NO_TEX=1 ;;
        --tex-only) TEX_ONLY=1 ;;
        --dry-run-tex) DRY_RUN_TEX=1 ;;
        --prefix)
            [ $# -ge 2 ] || die "--prefix needs a directory"
            PREFIX=$2
            shift
            ;;
        --prefix=*) PREFIX=${1#--prefix=} ;;
        --help | -h)
            usage
            exit 0
            ;;
        *)
            usage >&2
            die "unknown option: $1"
            ;;
        esac
        shift
    done
    if [ "$NO_TEX" = 1 ] && [ "$TEX_ONLY" = 1 ]; then
        die "--no-tex and --tex-only exclude each other"
    fi
}

# ---------------------------------------------------------------- platform

check_platform() {
    os=$(uname -s)
    if [ "$os" != Linux ]; then
        say "This installer is for Linux only (this is $os)."
        note "Windows: $DOCS/guide/windows.html"
        note "macOS:   native conversion is unsupported; see $DOCS/guide/install-manual.html"
        exit 1
    fi
    case $(uname -m) in
    x86_64 | amd64) ARCH=amd64 ;;
    aarch64 | arm64) ARCH=arm64 ;;
    *) die "unsupported processor $(uname -m); relatex binaries exist for x86_64 and aarch64" ;;
    esac
    say "Linux on $ARCH"
}

# Sets FAMILY (apt|dnf|pacman|other), DISTRO_NAME, TEX_OK (1 when the packaged TeX Live is usable).
detect_distro() {
    ID=
    ID_LIKE=
    VERSION_ID=
    UBUNTU_CODENAME=
    PRETTY_NAME=
    if [ -r /etc/os-release ]; then
        # shellcheck disable=SC1091
        . /etc/os-release
    fi
    DISTRO_NAME=${PRETTY_NAME:-${ID:-unknown}}
    FAMILY=other
    TEX_OK=0
    like=" ${ID:-} ${ID_LIKE:-} "
    case $like in
    *" ubuntu "*) FAMILY=apt; ubuntu_tex ;;
    *" debian "*) FAMILY=apt; debian_tex ;;
    *" fedora "*) FAMILY=dnf; fedora_tex ;;
    *" arch "*) FAMILY=pacman; TEX_OK=1 ;;
    esac
    say "Distribution: $DISTRO_NAME (package manager: $FAMILY)"
}

# Packaged TeX Live is usable on Ubuntu >= 25.10 (Mint: by its Ubuntu codename).
ubuntu_tex() {
    num=
    if [ "${ID:-}" = ubuntu ]; then
        num=$(printf '%s' "${VERSION_ID:-}" | tr -d .)
    else
        case ${UBUNTU_CODENAME:-} in
        questing) num=2510 ;;
        resolute) num=2604 ;;
        esac
    fi
    case $num in
    '' | *[!0-9]*) return 0 ;;
    esac
    if [ "$num" -ge 2510 ]; then
        TEX_OK=1
    fi
}

# Packaged TeX Live is usable on Debian >= 13 (testing and unstable have no VERSION_ID).
debian_tex() {
    if [ "${ID:-}" != debian ]; then
        return 0
    fi
    major=${VERSION_ID:-}
    major=${major%%.*}
    case $major in
    '') TEX_OK=1 ;;
    *[!0-9]*) ;;
    *) [ "$major" -ge 13 ] && TEX_OK=1 ;;
    esac
    return 0
}

# Fedora: usable when texlive-base is at least TeX Live 2025.
fedora_tex() {
    ver=$(dnf -q info texlive-base 2>/dev/null </dev/null | sed -n 's/^Version *: *\([0-9]\{4\}\).*/\1/p' | head -n1 || true)
    case $ver in
    '' | *[!0-9]*) return 0 ;;
    esac
    if [ "$ver" -ge 2025 ]; then
        TEX_OK=1
    fi
}

# ---------------------------------------------------------------- TeX Live

upstream_lualatex() {
    for candidate in "$TEXDIR"/bin/*/lualatex; do
        if [ -x "$candidate" ]; then
            printf '%s\n' "$candidate"
            return 0
        fi
    done
    return 1
}

# Decides TEX_MODE: have (done) | packaged | upstream | none.
decide_tex() {
    TEX_MODE=none
    if [ "$NO_TEX" = 1 ]; then
        say "TeX Live: skipped (--no-tex)"
        return 0
    fi
    if found=$(upstream_lualatex); then
        say "TeX Live: found $found (relatex prefers ~/.texlive automatically)"
        TEX_MODE=have
        return 0
    fi
    if [ "$TEX_ONLY" = 1 ]; then
        TEX_MODE=upstream
        return 0
    fi
    if [ "$TEX_OK" = 1 ]; then
        TEX_MODE=packaged
        say "TeX Live: this system's packaged TeX Live is recent enough"
        return 0
    fi
    say "TeX Live: this system's TeX Live is too old or unknown"
    note "Your system's TeX Live is too old for reLaTeX. I can install TeX Live in ~/.texlive"
    note "(no sudo): about 8 GB of disk and 30-60 minutes."
    if ask "Install now?" n; then
        TEX_MODE=upstream
    else
        LATER_TEX=1
    fi
}

# ---------------------------------------------------------------- packages

pkg_list() {
    case $FAMILY in
    apt)
        PKGS="bubblewrap mupdf-tools poppler-utils qpdf"
        TEXPKG=texlive-full
        ;;
    dnf)
        PKGS="bubblewrap mupdf poppler-utils qpdf"
        TEXPKG=texlive-scheme-full
        ;;
    pacman)
        PKGS="bubblewrap mupdf-tools poppler qpdf"
        TEXPKG=texlive-meta
        ;;
    *)
        PKGS=
        TEXPKG=
        ;;
    esac
    if [ "$TEX_MODE" = packaged ]; then
        PKGS="$PKGS $TEXPKG"
    fi
    if [ "$TEX_MODE" = upstream ] && [ "$FAMILY" = apt ]; then
        PKGS="$PKGS perl"
    fi
}

pkg_installed() {
    case $FAMILY in
    apt) dpkg-query -W -f='${Status}' "$1" 2>/dev/null </dev/null | grep -q '^install ok installed' ;;
    dnf) rpm -q "$1" >/dev/null 2>&1 ;;
    pacman) pacman -Qi "$1" >/dev/null 2>&1 ;;
    *) return 1 ;;
    esac
}

pkg_command() {
    case $FAMILY in
    apt) echo "apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y $MISSING" ;;
    dnf) echo "dnf install -y $MISSING" ;;
    pacman) echo "pacman -S --needed --noconfirm $MISSING" ;;
    esac
}

install_system_packages() {
    pkg_list
    if [ "$TEX_ONLY" = 1 ]; then
        PKGS=
        TEXPKG=
        if [ "$FAMILY" = apt ]; then
            PKGS=perl
        fi
        if [ -z "$PKGS" ]; then
            return 0
        fi
    fi
    if [ "$FAMILY" = other ]; then
        say "System packages: not installed automatically on this distribution"
        note "You need: bubblewrap, MuPDF tools (mutool 1.28.x), Poppler utilities (pdfinfo, pdftotext,"
        note "pdftoppm, pdftocairo), qpdf, and a TeX Live with LuaLaTeX (or perl, to use ~/.texlive)."
        note "Manual instructions: $DOCS/guide/install-manual.html"
        return 0
    fi
    MISSING=
    for pkg in $PKGS; do
        if ! pkg_installed "$pkg"; then
            MISSING="$MISSING $pkg"
        fi
    done
    MISSING=${MISSING# }
    if [ -z "$MISSING" ]; then
        say "System packages: already installed ($PKGS)"
        return 0
    fi
    say "System packages to install: $MISSING"
    case " $MISSING " in
    *" $TEXPKG "*) note "$TEXPKG is several GB." ;;
    esac
    cmd=$(pkg_command)
    if ! ask "Install them now (needs sudo)?" y; then
        say "Skipped the system packages. To install them later:"
        note "sudo sh -c '$cmd'"
        return 0
    fi
    if [ "$(id -u)" = 0 ]; then
        say "Running as root: $cmd"
        sh -c "$cmd" </dev/null || die "package installation failed"
    elif have sudo; then
        say "Running with sudo: $cmd"
        sudo sh -c "$cmd" </dev/null || die "package installation failed"
    else
        warn "sudo is not available and you are not root. Run this as root, then run this script again:"
        note "$cmd"
    fi
}

# ---------------------------------------------------------------- upstream TeX Live

write_profile() {
    cat >"$1" <<EOF
selected_scheme scheme-full
TEXDIR $TEXDIR
TEXMFLOCAL $TEXDIR/texmf-local
TEXMFSYSVAR $TEXDIR/texmf-var
TEXMFSYSCONFIG $TEXDIR/texmf-config
TEXMFHOME $HOME/texmf
instopt_adjustpath 0
tlpdbopt_install_docfiles 0
tlpdbopt_install_srcfiles 0
EOF
}

free_gb() {
    kb=$(df -Pk "$HOME" | awk 'NR == 2 { print $4 }')
    echo $((kb / 1024 / 1024))
}

install_upstream_tex() {
    say "Upstream TeX Live into $TEXDIR"
    perl -MPod::Usage -e 1 2>/dev/null </dev/null || die "perl with its standard modules (Pod::Usage) is required for the TeX Live installer; install it and run this script again"
    avail=$(free_gb)
    if [ "$avail" -lt "$MIN_TEX_GB" ]; then
        die "only $avail GB free under $HOME; TeX Live needs about 8 GB (at least $MIN_TEX_GB GB free). Free some space, then run: curl -fsSL $RAW_URL | sh -s -- --tex-only"
    fi
    note "Free space under $HOME: $avail GB"
    mkdir -p "$CACHE"
    say "Downloading the TeX Live installer and its checksum from $TLNET"
    rm -rf "$CACHE/dl"
    mkdir -p "$CACHE/dl"
    fetch "$TLNET/install-tl-unx.tar.gz" "$CACHE/dl/install-tl-unx.tar.gz"
    fetch "$TLNET/install-tl-unx.tar.gz.sha512" "$CACHE/dl/install-tl-unx.tar.gz.sha512"
    say "Verifying the installer (sha512sum)"
    (cd "$CACHE/dl" && sha512sum -c install-tl-unx.tar.gz.sha512) || die "installer checksum mismatch; not running it"
    tar -xzf "$CACHE/dl/install-tl-unx.tar.gz" -C "$CACHE/dl"
    TLDIR=
    for d in "$CACHE"/dl/install-tl-*/; do
        if [ -f "${d}install-tl" ]; then
            TLDIR=${d%/}
        fi
    done
    [ -n "$TLDIR" ] || die "install-tl not found in the downloaded archive"
    PROFILE=$CACHE/texlive.profile
    write_profile "$PROFILE"
    say "Wrote the install profile $PROFILE"
    if [ "$DRY_RUN_TEX" = 1 ]; then
        say "Dry run: stopping before the installer. It would run:"
        note "perl $TLDIR/install-tl --profile=$PROFILE"
        return 0
    fi
    if [ -d "$TEXDIR" ]; then
        note "$TEXDIR exists but has no lualatex: an earlier install was interrupted; install-tl restarts from the beginning over it."
    fi
    say "Running install-tl (30-60 minutes; the output follows)"
    mkdir -p "$CACHE/run"
    (cd "$CACHE/run" && TEXLIVE_INSTALL_NO_RESUME=1 perl "$TLDIR/install-tl" --profile="$PROFILE" </dev/null) || die "install-tl failed; run this script again to restart it"
    upstream_lualatex >/dev/null || die "install-tl finished but $TEXDIR has no lualatex"
    touch "$MARKER"
    say "TeX Live installed in $TEXDIR"
    TEX_NEW=1
    rm -rf "$CACHE/dl"
}

# Optionally add ~/.texlive/bin/* to PATH for the user's own LaTeX work.
offer_path() {
    if [ "${TEX_NEW:-0}" != 1 ] || [ ! -f "$MARKER" ]; then
        return 0
    fi
    bindir=$(dirname "$(upstream_lualatex)")
    line="export PATH=\"$bindir:\$PATH\" # relatex installer: TeX Live"
    profile=$HOME/.profile
    if [ -f "$profile" ] && grep -qF "# relatex installer: TeX Live" "$profile"; then
        say "PATH: $profile already has the TeX Live line"
        return 0
    fi
    if ask "Also use this TeX Live for your own LaTeX work? This adds one line to ~/.profile" n; then
        printf '%s\n' "$line" >>"$profile"
        say "Added to $profile: $line"
    fi
}

install_tex() {
    case $TEX_MODE in
    upstream) install_upstream_tex ;;
    esac
    offer_path
    if [ "${LATER_TEX:-0}" = 1 ]; then
        say "TeX Live was not installed. To install it later (about 8 GB, no sudo), run:"
        note "curl -fsSL $RAW_URL | sh -s -- --tex-only"
    fi
}

# ---------------------------------------------------------------- relatex

# True when the relatex in the prefix already has this version.
have_installed() {
    [ -x "$PREFIX/relatex" ] && [ -x "$PREFIX/try_arxiv" ] && [ -L "$PREFIX/rlx" ] &&
        [ "$("$PREFIX/relatex" --version 2>/dev/null </dev/null)" = "relatex $1" ]
}

warn_path() {
    case ":$PATH:" in
    *":$PREFIX:"*) ;;
    *)
        warn "$PREFIX is not on your PATH. Add this line to your shell profile:"
        note "export PATH=\"$PREFIX:\$PATH\""
        ;;
    esac
}

install_relatex() {
    if ! have tar; then
        die "tar is required"
    fi
    have sha256sum || die "sha256sum is required"
    say "Finding the latest relatex release"
    json=$(fetch_stdout "https://api.github.com/repos/$REPO/releases/latest") || die "cannot reach the GitHub API"
    tag=$(printf '%s\n' "$json" | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -n1)
    [ -n "$tag" ] || die "cannot read the latest release tag"
    version=${tag#v}
    note "Latest release: $tag"
    if have_installed "$version"; then
        say "relatex $version is already installed in $PREFIX"
        warn_path
        return 0
    fi
    archive=relatex-$version-linux-$ARCH.tar.gz
    base=https://github.com/$REPO/releases/download/$tag
    WORK=$(mktemp -d "${TMPDIR:-/tmp}/relatex-install.XXXXXX")
    say "Downloading $archive and SHA256SUMS"
    fetch "$base/$archive" "$WORK/$archive"
    fetch "$base/SHA256SUMS" "$WORK/SHA256SUMS"
    say "Verifying the checksum (sha256sum)"
    (cd "$WORK" && grep -F "  $archive" SHA256SUMS | sha256sum -c -) || die "checksum mismatch; nothing was installed"
    mkdir "$WORK/unpacked"
    tar -xzf "$WORK/$archive" -C "$WORK/unpacked"
    say "Installing relatex, relatex-ui, try_arxiv and the rlx alias into $PREFIX"
    mkdir -p "$PREFIX"
    install -m 755 "$WORK/unpacked/relatex" "$WORK/unpacked/try_arxiv" "$PREFIX/"
    # relatex-ui, the guide in a browser window, is in the archives since 0.3.129.
    [ ! -f "$WORK/unpacked/relatex-ui" ] || install -m 755 "$WORK/unpacked/relatex-ui" "$PREFIX/"
    ln -sfn relatex "$PREFIX/rlx"
    warn_path
}

finish() {
    say "Checking the installation: relatex doctor"
    status=0
    "$PREFIX/relatex" doctor </dev/null || status=$?
    note "relatex doctor exit status: $status"
    say "Next steps"
    note "relatex FILE.tex --accessible"
    note "Documentation: $DOCS/guide/index.html"
}

main() {
    parse_args "$@"
    trap cleanup EXIT
    say "reLaTeX installer"
    check_platform
    detect_distro
    decide_tex
    install_system_packages
    install_tex
    if [ "$TEX_ONLY" = 1 ]; then
        say "Done (TeX Live only)."
        return 0
    fi
    install_relatex
    finish
}

main "$@"
