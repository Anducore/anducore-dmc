#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 1 ]; then
    echo "uso: $0 <versão> [arquitetura-deb] [payload-do-servidor]" >&2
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
ROOT_DIR="$(cd "$SCRIPT_DIR/../../../.." && pwd)"
PAYLOAD_INPUT="${3:-dist/packaging/server}"
case "$PAYLOAD_INPUT" in
    /*) PAYLOAD_DIR="$PAYLOAD_INPUT" ;;
    *) PAYLOAD_DIR="$ROOT_DIR/${PAYLOAD_INPUT#./}" ;;
esac
OUTPUT_DIR="$ROOT_DIR/dist/linux/$VERSION"
WORK_DIR="$(mktemp -d)"
STAGING="$WORK_DIR/root"
trap 'rm -rf "$WORK_DIR"' EXIT

if [ ! -f "$PAYLOAD_DIR/web/index.html" ]; then
    echo "interface administrativa não encontrada no payload: $PAYLOAD_DIR/web" >&2
    exit 1
fi
for update_dir in windows/x64 linux/amd64 linux/arm64; do
    if [ ! -f "$PAYLOAD_DIR/updates/$update_dir/agent-update.json" ]; then
        echo "manifesto de atualização de agente não encontrado no payload: $PAYLOAD_DIR/updates/$update_dir/agent-update.json" >&2
        exit 1
    fi
done

mkdir -p \
    "$STAGING/DEBIAN" \
    "$STAGING/opt/anducore/dmc-server/web" \
    "$STAGING/opt/anducore/dmc-server/updates" \
    "$STAGING/lib/systemd/system" \
    "$STAGING/usr/share/doc/dmc-server" \
    "$OUTPUT_DIR"

(
    cd "$ROOT_DIR"
    UPDATE_PUBLIC_KEY="${DMC_UPDATE_PUBLIC_KEY:-}"
    LICENSE_PUBLIC_KEY="${DMC_BUILD_LICENSE_PUBLIC_KEY:-}"
    CONTRACT_VERSION="${DMC_BUILD_CONTRACT_VERSION:-}"
    CGO_ENABLED=0 GOOS=linux GOARCH="$GOARCH" go build -trimpath -ldflags "-s -w -X main.version=$VERSION -X main.updatePublicKey=$UPDATE_PUBLIC_KEY -X main.licensePublicKey=$LICENSE_PUBLIC_KEY -X main.contractVersion=$CONTRACT_VERSION" -o "$STAGING/opt/anducore/dmc-server/dmc-server" ./apps/dmc-server/cmd/dmc-server
)

cp -a "$PAYLOAD_DIR/web/." "$STAGING/opt/anducore/dmc-server/web/"
cp -a "$PAYLOAD_DIR/updates/." "$STAGING/opt/anducore/dmc-server/updates/"
rm -f "$STAGING/opt/anducore/dmc-server/web/.gitkeep"
cp "$SCRIPT_DIR/systemd/dmc-server.service" "$STAGING/lib/systemd/system/dmc-server.service"
cp "$SCRIPT_DIR/systemd/dmc-server-update-helper.service" "$STAGING/lib/systemd/system/dmc-server-update-helper.service"
cp "$SCRIPT_DIR/systemd/dmc-server-update-helper.path" "$STAGING/lib/systemd/system/dmc-server-update-helper.path"
cp "$SCRIPT_DIR/dmc-server.json.example" "$STAGING/usr/share/doc/dmc-server/dmc-server.json.example"

# Quando o build embute uma versão contratual do EULA (DMC_BUILD_CONTRACT_VERSION),
# o documento contratual integral viaja no pacote junto ao endereço imutável no
# portal — DEBs não têm tela de aceite, então o contrato vai documentado.
if [ -n "${DMC_BUILD_CONTRACT_VERSION:-}" ]; then
    CONTRACT_DOC="$ROOT_DIR/contracts/legal/eula-${DMC_BUILD_CONTRACT_VERSION}.pt-BR.json"
    if [ ! -f "$CONTRACT_DOC" ]; then
        echo "documento contratual não encontrado: $CONTRACT_DOC" >&2
        exit 1
    fi
    if grep -q '"status"[[:space:]]*:[[:space:]]*"draft"' "$CONTRACT_DOC"; then
        echo "contract_version ${DMC_BUILD_CONTRACT_VERSION} ainda é minuta (draft) e não pode entrar em pacotes" >&2
        exit 1
    fi
    cp "$CONTRACT_DOC" "$STAGING/usr/share/doc/dmc-server/eula-${DMC_BUILD_CONTRACT_VERSION}.pt-BR.json"
    printf 'Versão contratual do EULA vinculada a este pacote: %s\nTexto integral e imutável: https://portal.anducore.com/#/contrato/v/%s\n' \
        "$DMC_BUILD_CONTRACT_VERSION" "$DMC_BUILD_CONTRACT_VERSION" \
        > "$STAGING/usr/share/doc/dmc-server/eula.txt"
fi

chmod 755 "$STAGING/opt/anducore/dmc-server/dmc-server"
find "$STAGING/opt/anducore/dmc-server" -type d -exec chmod 755 {} +
find "$STAGING/opt/anducore/dmc-server" -type f ! -name dmc-server -exec chmod 644 {} +
chmod 644 "$STAGING/lib/systemd/system/dmc-server.service"
chmod 644 "$STAGING/lib/systemd/system/dmc-server-update-helper.service"
chmod 644 "$STAGING/lib/systemd/system/dmc-server-update-helper.path"
chmod 644 "$STAGING/usr/share/doc/dmc-server/dmc-server.json.example"
if [ -n "${DMC_BUILD_CONTRACT_VERSION:-}" ]; then
    chmod 644 "$STAGING/usr/share/doc/dmc-server/eula-${DMC_BUILD_CONTRACT_VERSION}.pt-BR.json" "$STAGING/usr/share/doc/dmc-server/eula.txt"
fi

sed -e "s/^Version:.*/Version: $VERSION/" -e "s/^Architecture:.*/Architecture: $DEB_ARCH/" "$SCRIPT_DIR/debian/control" > "$STAGING/DEBIAN/control"
cp "$SCRIPT_DIR/debian/postinst" "$STAGING/DEBIAN/postinst"
cp "$SCRIPT_DIR/debian/prerm" "$STAGING/DEBIAN/prerm"
cp "$SCRIPT_DIR/debian/postrm" "$STAGING/DEBIAN/postrm"
# Checkouts Windows podem usar CRLF; scripts de mantenedor DEB precisam ser LF
# para que o systemd/dpkg consigam executá-los corretamente no alvo.
sed -i 's/\r$//' \
    "$STAGING/DEBIAN/control" \
    "$STAGING/DEBIAN/postinst" \
    "$STAGING/DEBIAN/prerm" \
    "$STAGING/DEBIAN/postrm" \
    "$STAGING/lib/systemd/system/dmc-server.service" \
    "$STAGING/lib/systemd/system/dmc-server-update-helper.service" \
    "$STAGING/lib/systemd/system/dmc-server-update-helper.path" \
    "$STAGING/usr/share/doc/dmc-server/dmc-server.json.example"
chmod 755 "$STAGING/DEBIAN/postinst" "$STAGING/DEBIAN/prerm" "$STAGING/DEBIAN/postrm"
chmod 644 "$STAGING/DEBIAN/control"

PACKAGE="$OUTPUT_DIR/dmc-server_${VERSION}_${DEB_ARCH}.deb"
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
    executable_suffix = os.path.join("opt", "anducore", "dmc-server", "dmc-server")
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
                mode = 0o755 if relative == executable_suffix else 0o644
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
