#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 1 ]; then
    echo "uso: $0 <versão> [arquitetura-deb]" >&2
    exit 2
fi

VERSION="$1"
DEB_ARCH="${2:-amd64}"
case "$DEB_ARCH" in
    amd64) GOARCH=amd64 ;;
    arm64) GOARCH=arm64 ;;
    *) echo "arquitetura não suportada: $DEB_ARCH" >&2; exit 2 ;;
esac

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/../../.." && pwd)"
OUTPUT_DIR="$ROOT_DIR/dist/linux/$VERSION"
WORK_DIR="$(mktemp -d)"
STAGING="$WORK_DIR/root"
PARTS_DIR="$WORK_DIR/parts"
trap 'rm -rf "$WORK_DIR"' EXIT

mkdir -p \
    "$STAGING/DEBIAN" \
    "$STAGING/opt/anducore/dmc-agent" \
    "$STAGING/lib/systemd/system" \
    "$STAGING/usr/share/doc/dmc-agent" \
    "$PARTS_DIR" \
    "$OUTPUT_DIR"

(
    cd "$ROOT_DIR"
    UPDATE_PUBLIC_KEY="${DMC_UPDATE_PUBLIC_KEY:-}"
    CGO_ENABLED=0 GOOS=linux GOARCH="$GOARCH" go build -trimpath -ldflags "-s -w -X main.version=$VERSION -X main.updatePublicKey=$UPDATE_PUBLIC_KEY" -o "$STAGING/opt/anducore/dmc-agent/dmc-agent" ./agents/linux/cmd/dmc-agent
)

chmod 755 "$STAGING/opt/anducore/dmc-agent/dmc-agent"
cp "$SCRIPT_DIR/systemd/dmc-agent.service" "$STAGING/lib/systemd/system/dmc-agent.service"
chmod 644 "$STAGING/lib/systemd/system/dmc-agent.service"
cp "$SCRIPT_DIR/dmc-agent.json.example" "$STAGING/usr/share/doc/dmc-agent/dmc-agent.json.example"
chmod 644 "$STAGING/usr/share/doc/dmc-agent/dmc-agent.json.example"

sed -e "s/^Version:.*/Version: $VERSION/" -e "s/^Architecture:.*/Architecture: $DEB_ARCH/" "$SCRIPT_DIR/debian/control" > "$STAGING/DEBIAN/control"
cp "$SCRIPT_DIR/debian/postinst" "$STAGING/DEBIAN/postinst"
cp "$SCRIPT_DIR/debian/prerm" "$STAGING/DEBIAN/prerm"
cp "$SCRIPT_DIR/debian/postrm" "$STAGING/DEBIAN/postrm"
# Checkouts Windows podem usar CRLF; scripts de mantenedor DEB precisam ser LF
# para que o systemd/dpkg consigam executá-los corretamente no alvo.
sed -i 's/\r$//' "$STAGING/DEBIAN/control" "$STAGING/DEBIAN/postinst" "$STAGING/DEBIAN/prerm" "$STAGING/DEBIAN/postrm" "$STAGING/lib/systemd/system/dmc-agent.service" "$STAGING/usr/share/doc/dmc-agent/dmc-agent.json.example"
chmod 755 "$STAGING/DEBIAN/postinst" "$STAGING/DEBIAN/prerm" "$STAGING/DEBIAN/postrm"
chmod 644 "$STAGING/DEBIAN/control"

PACKAGE="$OUTPUT_DIR/dmc-agent_${VERSION}_${DEB_ARCH}.deb"
STAGING_NATIVE="$STAGING"
PACKAGE_NATIVE="$PACKAGE"
if command -v cygpath >/dev/null 2>&1; then
    STAGING_NATIVE="$(cygpath -w "$STAGING")"
    PACKAGE_NATIVE="$(cygpath -w "$PACKAGE")"
fi

python - "$STAGING_NATIVE" "$PACKAGE_NATIVE" <<'PY'
import gzip
import io
import os
import sys
import tarfile

staging_dir, package_path = sys.argv[1], sys.argv[2]


def tar_info_for(path, arcname, mode):
    info = tarfile.TarInfo(arcname)
    stat_result = os.stat(path)
    if os.path.isdir(path):
        info.type = tarfile.DIRTYPE
        info.size = 0
    else:
        info.type = tarfile.REGTYPE
        info.size = stat_result.st_size
    info.mode = mode
    info.uid = 0
    info.gid = 0
    info.uname = "root"
    info.gname = "root"
    info.mtime = 0
    return info


def add_file(tf, path, arcname, mode):
    info = tar_info_for(path, arcname, mode)
    if os.path.isdir(path):
        tf.addfile(info)
        return
    with open(path, "rb") as source:
        tf.addfile(info, source)


def tar_gz(entries):
    output = io.BytesIO()
    with tarfile.open(fileobj=output, mode="w", format=tarfile.GNU_FORMAT) as tf:
        for path, arcname, mode in entries:
            add_file(tf, path, arcname, mode)
    return gzip.compress(output.getvalue(), compresslevel=9, mtime=0)


def control_entries(root):
    modes = {
        "control": 0o644,
        "postinst": 0o755,
        "prerm": 0o755,
        "postrm": 0o755,
    }
    for name in sorted(modes):
        yield os.path.join(root, "DEBIAN", name), "./" + name, modes[name]


def data_entries(root):
    executable = os.path.join("opt", "anducore", "dmc-agent", "dmc-agent")
    for top in ("lib", "opt", "usr"):
        top_path = os.path.join(root, top)
        for dirpath, dirnames, filenames in os.walk(top_path):
            dirnames.sort()
            filenames.sort()
            relative_dir = os.path.relpath(dirpath, root).replace(os.sep, "/")
            yield dirpath, "./" + relative_dir, 0o755
            for filename in filenames:
                path = os.path.join(dirpath, filename)
                relative = os.path.relpath(path, root)
                arcname = "./" + relative.replace(os.sep, "/")
                mode = 0o755 if relative == executable else 0o644
                yield path, arcname, mode


def ar_header(name, size):
    # Formato ar System V/GNU usado por pacotes .deb. Os campos fixos tornam o
    # artefato reproduzível e independem de dpkg-deb no ambiente de build.
    return (
        f"{name + '/':<16}"
        f"{0:<12}"
        f"{0:<6}"
        f"{0:<6}"
        f"{0o100644:<8o}"
        f"{size:<10}"
        "`\n"
    ).encode("ascii")


parts = [
    ("debian-binary", b"2.0\n"),
    ("control.tar.gz", tar_gz(control_entries(staging_dir))),
    ("data.tar.gz", tar_gz(data_entries(staging_dir))),
]
with open(package_path, "wb") as package:
    package.write(b"!<arch>\n")
    for name, data in parts:
        package.write(ar_header(name, len(data)))
        package.write(data)
        if len(data) % 2:
            package.write(b"\n")
PY

PACKAGE_NAME="$(basename "$PACKAGE")"
(
    cd "$OUTPUT_DIR"
    sha256sum "$PACKAGE_NAME" > "$PACKAGE_NAME.sha256"
)
printf 'pacote gerado: %s\n' "$PACKAGE"
