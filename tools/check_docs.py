"""Valida links locais, caixa de nomes e rastreabilidade sem acesso à rede."""
import re
from collections import Counter
from pathlib import Path
from urllib.parse import unquote, urlsplit

ROOT = Path(__file__).resolve().parents[1]
DOCS = ROOT / "docs"
LINK = re.compile(r'!?\[[^\]\n]*\]\(([^)]+)\)|<img\b[^>]*\bsrc="([^"]+)"')
ID = re.compile(r"^\| ((?:F-[A-Z]|A-|RNF-)\d{2}) \|", re.M)


def check_link(source, target):
    url = urlsplit(target)
    if url.scheme in {"http", "https", "mailto"}:
        return
    if url.scheme or url.netloc or url.path.startswith("/") or "\\" in target:
        raise ValueError("caminho não portável")
    path = (source.parent / unquote(url.path)).resolve() if url.path else source
    relative = path.relative_to(ROOT)
    here = ROOT
    for name in relative.parts:
        if not here.is_dir() or name not in {entry.name for entry in here.iterdir()}:
            raise ValueError("arquivo ausente ou grafia divergente")
        here /= name
    if url.fragment and path.suffix == ".md":
        headings = re.findall(r"^#+ (.+)$", path.read_text(encoding="utf-8"), re.M)
        anchors = {re.sub(r"[^\w -]", "", h.lower()).replace(" ", "-") for h in headings}
        if unquote(url.fragment) not in anchors:
            raise ValueError("seção ausente")


def main():
    errors = []
    files = sorted([*ROOT.glob("*.md"), *DOCS.rglob("*.md"),
                    *(ROOT / ".github").rglob("*.md")])
    links = 0
    for path in files:
        code = False
        rel = path.relative_to(ROOT)
        for number, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
            if line.lstrip().startswith("```"):
                code = not code
                continue
            if code:
                continue
            line = re.sub(r"`[^`]*`", "", line)
            if "[[" in line:
                errors.append(f"{rel}:{number} use um link Markdown")
            for match in LINK.finditer(line):
                target = match[1] or match[2]
                links += 1
                try:
                    check_link(path, target)
                except ValueError as exc:
                    errors.append(f"{rel}:{number} {target} ({exc})")
        if code:
            errors.append(f"{rel} bloco sem fechamento")
    spec, acceptance = [
        Counter(ID.findall(p.read_text(encoding="utf-8")))
        for p in (DOCS / "requisitos.md", ROOT / "ACEITE.md")
    ]
    if not spec or spec != acceptance or any(n != 1 for n in spec.values()):
        errors.append(f"IDs divergentes ou repetidos: {spec - acceptance}, {acceptance - spec}")
    def criteria(path, columns):
        result = {}
        for line in path.read_text(encoding="utf-8").splitlines():
            if not ID.match(line):
                continue
            parts = line.split(" | ", 3)
            index = 1 if columns == 2 and parts[0].startswith("| RNF-") else columns
            result[parts[0]] = parts[index].replace("](docs/", "](")
        return result

    expected = criteria(DOCS / "requisitos.md", 2)
    actual = criteria(ROOT / "ACEITE.md", 3)
    for key, value in expected.items():
        if actual.get(key) != value:
            errors.append(f"Critério divergente na matriz {key}")
    if errors:
        raise SystemExit("\n".join(errors))
    print(f"{len(files)} documentos, {links} referências, {len(spec)} requisitos. "
          "Destinos externos não consultados.")


if __name__ == "__main__":
    main()
