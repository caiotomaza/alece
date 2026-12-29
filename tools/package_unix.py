"""Ferramenta histórica para DEB e macOS, fora da distribuição AMD64 atual."""
import io
import plistlib
import tarfile
import zipfile
from pathlib import Path

root = Path(__file__).resolve().parents[1]
build = root / "build"
license_text = (root / "web/node_modules/@fontsource-variable/inter/LICENSE").read_bytes()


def mac(arch):
    info = dict(CFBundleName="ALECE", CFBundleIdentifier="local.alece.finance",
                CFBundleExecutable="alece", CFBundleVersion="1",
                CFBundleShortVersionString="0.1.0", CFBundlePackageType="APPL")
    with zipfile.ZipFile(build / f"ALECE-macOS-{arch}.zip", "w",
                         compression=zipfile.ZIP_DEFLATED) as archive:
        archive.writestr("ALECE.app/Contents/Info.plist", plistlib.dumps(info))
        archive.writestr("ALECE.app/Contents/Resources/Inter-LICENSE", license_text)
        exe = zipfile.ZipInfo("ALECE.app/Contents/MacOS/alece")
        exe.create_system = 3
        exe.external_attr = 0o100755 << 16
        archive.writestr(exe, (build / f"alece-darwin-{arch}").read_bytes(),
                         compress_type=zipfile.ZIP_DEFLATED)


def tar(files):
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w:gz", format=tarfile.GNU_FORMAT) as archive:
        for path, content, mode in files:
            item = tarfile.TarInfo("./" + path)
            item.size = len(content)
            item.mode = mode
            archive.addfile(item, io.BytesIO(content))
    return buf.getvalue()


def deb():
    control = b"""Package: alece
Version: 0.1.0
Architecture: amd64
Maintainer: ALECE <local@alece.invalid>
Depends: xdg-utils
Description: ALECE - Financas locais
"""
    desktop = b"""[Desktop Entry]
Type=Application
Name=ALECE
Exec=/usr/bin/alece
Terminal=false
Categories=Office;Finance;
"""
    data = tar([("usr/bin/alece", (build/"alece-linux-amd64").read_bytes(), 0o755),
                ("usr/share/applications/alece.desktop", desktop, 0o644),
                ("usr/share/doc/alece/Inter-LICENSE", license_text, 0o644)])
    with (build / "ALECE-linux-amd64.deb").open("wb") as f:
        f.write(b"!<arch>\n")
        for name, content in [("debian-binary", b"2.0\n"),
                              ("control.tar.gz", tar([("control", control, 0o644)])),
                              ("data.tar.gz", data)]:
            header = f"{name:<16}{0:<12}{0:<6}{0:<6}{100644:<8}{len(content):<10}`\n"
            assert len(header) == 60
            f.write(header.encode() + content)
            if len(content) % 2:
                f.write(b"\n")


if __name__ == "__main__":
    mac("amd64")
    mac("arm64")
    deb()
