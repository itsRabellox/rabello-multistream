"""Monta o ZIP de distribuição a partir de binários já compilados. Use Python 3.10+."""
import hashlib
import os
import re
import subprocess
import tempfile
import time
import zipfile
from pathlib import Path

src = Path(__file__).resolve().parent
root = src.parent
version = (src / "version.txt").read_text(encoding="utf-8").strip()
part = r"(?:0|[1-9][0-9]{0,7})"
if not re.fullmatch(fr"{part}\.{part}\.{part}", version):
    raise SystemExit("Use uma versão estável como 0.3.1 em src/version.txt.")
name = f"Rabello-Multistream-{version}-Windows-x64.zip"
target = root / name

# Only allow the distributable tree. No private profile, git or build cache.
paths = [
    "Instalar.cmd", "Atualizar.cmd", "Desinstalar.cmd", "INICIO.html",
    "LICENSE.txt", "GO-LICENSE.txt",
    "plugin/rabello-multistream/bin/64bit/RabelloHost.exe",
    "plugin/rabello-multistream/bin/64bit/rabello-multistream.dll",
    "plugin/rabello-multistream/data/locale/pt-BR.ini",
    "plugin/rabello-multistream/data/locale/en-US.ini",
]
for pattern in ("*.go", "go.mod", "README.md", "build.sh", "pacote.py", "version.txt",
                "native/*.hpp", "native/*.cpp", "web/*.html", "web/*.css", "web/*.js",
                "testes/*.cpp", "testes/*.py"):
    paths += [item.relative_to(root).as_posix() for item in src.glob(pattern)]

def sha(data):
    return hashlib.sha256(data).hexdigest()

def content(path):
    item = root / path
    if not item.is_file() or item.is_symlink() or not item.resolve().is_relative_to(root):
        raise SystemExit(f"Confira o arquivo {path}")
    data = item.read_bytes()
    if path.endswith(".cmd"):
        data = data.replace(b"\r\n", b"\n").replace(b"\n", b"\r\n")
    if path in {"Instalar.cmd", "Atualizar.cmd", "INICIO.html"}:
        data = data.replace(b"0.3.0", version.encode("ascii"))
    return data

with tempfile.TemporaryDirectory(dir=root) as folder:
    archive = Path(folder) / name
    entries = {p: content(p) for p in sorted(paths)}
    entries["SHA256.txt"] = "".join(f"{sha(b)}  {p}\n" for p, b in entries.items()).encode()
    timestamp = time.gmtime(int(os.environ.get("SOURCE_DATE_EPOCH", (src / "version.txt").stat().st_mtime)))[:6]
    with zipfile.ZipFile(archive, "w") as out:
        for path, data in entries.items():
            info = zipfile.ZipInfo("RabelloMultistream/" + path, timestamp)
            info.create_system = 3
            info.external_attr = (0o100755 if path == "src/build.sh" else 0o100644) << 16
            out.writestr(info, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=9)
    subprocess.run(["go", "test", "-buildvcs=false", "-count=1", "-run", "^TestBuiltPackage$", "."],
                   cwd=src, env={**os.environ, "RABELLO_TEST_PACKAGE": str(archive)}, check=True)
    archive.replace(target)

sums = root / "SHA256SUMS.txt"
previous = sums.read_text(encoding="utf-8").splitlines() if sums.is_file() else []
rows = [f"{sha(target.read_bytes())}  {name}"] + [r for r in previous if not r.endswith("  "+name)]
sums.write_text("\n".join(rows)+"\n", encoding="utf-8", newline="\n")
print(f"Pacote verificado. Envie {name} para a raiz de main no GitHub.")
