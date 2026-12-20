#!/bin/sh
# install-awg.sh — Install AmneziaWG 3.x (amneziawg-go + amneziawg-tools)
#
# Primary source: prebuilt static binaries from the xkeen-ui GitHub release
# "awg-bin-latest" (.github/workflows/awg-binaries.yml builds them from
# upstream amnezia-vpn tags for aarch64 and mipsle).
# Fallback: legacy 2.0 ipk from the keenetic-entware-awg-go GitLab repo,
# used only when the GitHub release is unreachable (2.0 has NO 3.x support).
#
# Two phases: all files are downloaded first, installed only after every
# download succeeded. The 2.0 fallback additionally refuses to run when a
# 3.x install is already present, so a GitHub outage can never downgrade it.
#
# Called by xkeen-ui install handler. Output protocol:
#   DETECT:info      — detected architecture / phase note
#   DOWNLOAD:url     — downloading file
#   INSTALLING:file  — installing binary
#   OK:info          — installed (with version line where available)
#   ERROR:message    — fatal error (exit 1)
#   DONE             — success (exit 0)

GH_BASE="https://github.com/fan92rus/xkeen-ui/releases/download/awg-bin-latest"

# Legacy 2.0 fallback source
PROJECT="ShidlaSGC%2Fkeenetic-entware-awg-go"
REF="main"
PREFIX="blob/01__Entware_AWG-Go_Install"

# ── Architecture detection ──
ARCH=$(uname -m)
case "$ARCH" in
  aarch64)
    BINARCH="arm64"
    LEGACY_DIR="aarch64_awg-go"
    ;;
  mips|mipsel|mipsle)
    BINARCH="mipsle"
    LEGACY_DIR="mipsel_awg-go"
    ;;
  *)
    echo "ERROR:Unsupported architecture: $ARCH"
    echo "ERROR:Supported: aarch64, mips, mipsel"
    exit 1
    ;;
esac

echo "DETECT:arch=$ARCH binarch=$BINARCH"

TMP="/tmp/awg-install.$$"
mkdir -p "$TMP" || {
  echo "ERROR:cannot create $TMP"
  exit 1
}
trap 'rm -rf "$TMP"' EXIT

# Smallest expected binary is ~0.9 MB (awg); guard against HTML error pages.
MIN_SIZE=200000

# fetch <url> <out> — curl with retries: router DNS (dnsmasq uplink) flaps
# intermittently (observed ~40% NXDOMAIN on Keenetic), single attempts lose
# downloads. 3 attempts, 30s cap each, 2s between tries: the install SSE
# stream times out at 5 min, so the phase-1 worst case must stay under it.
fetch() {
  i=1
  while [ "$i" -le 3 ]; do
    if curl -sfL -m 30 -o "$2" "$1"; then
      return 0
    fi
    sleep 2
    i=$((i + 1))
  done
  return 1
}

# gh_download <name> <url> — fetch into $TMP with a size sanity check.
gh_download() {
  echo "DOWNLOAD:$2"
  if ! fetch "$2" "$TMP/$1"; then
    return 1
  fi
  SIZE=$(wc -c <"$TMP/$1" 2>/dev/null || echo 0)
  if [ "$SIZE" -lt "$MIN_SIZE" ]; then
    # INFO, not ERROR: install.go treats ERROR as terminal and would abort
    # the UI stream while the script continues via the fallback.
    echo "INFO:suspicious download size for $1: $SIZE bytes — treated as failed download"
    rm -f "$TMP/$1"
    return 1
  fi
  return 0
}

# install_bin <src> <bin-name> — cp-then-mv into /opt/bin so a running daemon
# keeps the old inode (rename is atomic, overwrite-in-place is not safe).
install_bin() {
  cp "$1" "/opt/bin/.$2.new" || {
    echo "ERROR:cannot stage .$2.new"
    return 1
  }
  mv "/opt/bin/.$2.new" "/opt/bin/$2" || {
    echo "ERROR:cannot install $2"
    return 1
  }
  chmod 755 "/opt/bin/$2"
  VER=$("/opt/bin/$2" --version 2>/dev/null | head -n 1)
  echo "OK:$2 ${VER:-installed}"
  return 0
}

# ── Phase 1: prebuilt v3.x binaries from the GitHub release ──
GH_OK=1
for comp in amneziawg-tools amneziawg-go; do
  if ! gh_download "$comp" "$GH_BASE/${comp}_linux-${BINARCH}"; then
    GH_OK=0
    break
  fi
done

if [ "$GH_OK" = 1 ]; then
  echo "INSTALLING:amneziawg-tools"
  install_bin "$TMP/amneziawg-tools" "awg" || exit 1
  echo "INSTALLING:amneziawg-go"
  install_bin "$TMP/amneziawg-go" "amneziawg-go" || exit 1
  echo "DONE"
  exit 0
fi

# ── Phase 2 fallback: legacy 2.0 ipk from GitLab (no 3.x support) ──
# Never downgrade a healthy 3.x install: the legacy ipks are 2.0-era and
# opkg --force-overwrite would replace the cp-installed 3.x binaries.
CUR_VER="$(/opt/bin/amneziawg-go --version 2>/dev/null | head -n 1) $(/opt/bin/awg --version 2>/dev/null | head -n 1)"
case "$CUR_VER" in
  *v3.*)
    echo "INFO:3.x already installed and GitHub release is unreachable — keeping current binaries (no 2.0 downgrade)"
    echo "DONE"
    exit 0
    ;;
esac
echo "DETECT:GitHub release unavailable — falling back to legacy 2.0 ipk (no 3.x support)"
LIST_URL="https://gitlab.com/api/v4/projects/${PROJECT}/repository/tree?path=${PREFIX}%2F${LEGACY_DIR}&ref=${REF}&per_page=100"
echo "DOWNLOAD:$LIST_URL"

if ! fetch "$LIST_URL" "$TMP/list.json"; then
  echo "ERROR:cannot fetch GitLab package list"
  exit 1
fi
FILES=$(grep -o '"name":"[^"]*\.ipk"' "$TMP/list.json" | sed 's/"name":"//;s/"//')
if [ -z "$FILES" ]; then
  echo "ERROR:No IPK files found for $ARCH in GitLab repo"
  exit 1
fi

echo "FOUND:$(echo "$FILES" | tr '\n' ' ')"

# Install amneziawg-tools first (amneziawg-go depends on it)
for pkg in amneziawg-tools amneziawg-go; do
  FILE=$(echo "$FILES" | grep "^${pkg}_")
  if [ -z "$FILE" ]; then
    echo "ERROR:Package $pkg not found in repo for $ARCH"
    exit 1
  fi

  FILE_PATH="${PREFIX}/${LEGACY_DIR}/${FILE}"
  ENCODED_PATH=$(echo "$FILE_PATH" | sed 's|/|%2F|g')
  URL="https://gitlab.com/api/v4/projects/${PROJECT}/repository/files/${ENCODED_PATH}/raw?ref=${REF}"

  echo "DOWNLOAD:${URL}"
  if ! fetch "$URL" "$TMP/$FILE"; then
    echo "ERROR:Failed to download ${FILE}"
    exit 1
  fi

  echo "INSTALLING:${FILE}"
  OPKG_LOG="$TMP/opkg.log"
  if ! opkg install --force-depends --force-overwrite "$TMP/$FILE" >"$OPKG_LOG" 2>&1; then
    ERROR_MSG=$(head -c 500 "$OPKG_LOG" | tr '\n' ' ' 2>/dev/null)
    rm -f "$OPKG_LOG"
    echo "ERROR:opkg install failed for ${FILE}: ${ERROR_MSG}"
    rm -f "$TMP/$FILE"
    exit 1
  fi
  rm -f "$OPKG_LOG" "$TMP/$FILE"
  echo "OK:${FILE}"
done

echo "DONE"
exit 0
