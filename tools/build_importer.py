"""Empacota o leitor local. Exemplo: python tools/build_importer.py build/reader."""
import argparse
import json
import os
import platform
import subprocess
import sys
import tempfile
from pathlib import Path


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path, help="Diretório de saída do PyInstaller")
    args = parser.parse_args()
    if platform.machine().lower() not in {"amd64", "x86_64"} or sys.maxsize <= 2**32:
        parser.error("Use Python AMD64")
    base = Path(__file__).resolve().parent / "importador"
    src_dir = base / "src"
    out = args.output.resolve()
    name = "alece-importador"
    if (out / name).exists():
        parser.error("O diretório do leitor já existe")

    env = os.environ.copy()
    existing_pp = env.get("PYTHONPATH", "")
    env["PYTHONPATH"] = str(src_dir) + (os.pathsep + existing_pp if existing_pp else "")

    with tempfile.TemporaryDirectory(prefix="alece-reader-") as tmp:
        subprocess.run([
            sys.executable, "-m", "PyInstaller", "--onedir", "--noupx",
            "--name", name,
            "--hidden-import", "alece_importador.smart",
            "--hidden-import", "pymupdf",
            "--hidden-import", "openpyxl",
            "--collect-all", "pymupdf",
            "--distpath", out, "--specpath", tmp, "--workpath", tmp,
            "--paths", src_dir, base / "launcher.py"
        ], cwd=tmp, env=env, check=True)
        exe = out / name / (name + (".exe" if sys.platform == "win32" else ""))
        csv = Path(tmp) / "teste.csv"
        csv.write_bytes(b"Data;Descricao;Valor\n01/01/2026;Teste;12,34\n")
        request = {"protocol_version": 1, "layout": {
            "date_column": "Data", "description_column": "Descricao", "amount_column": "Valor",
            "delimiter": ";", "encoding": "utf-8-sig", "date_format": "%d/%m/%Y",
            "decimal_separator": ",", "thousands_separator": ".", "invert_sign": False,
            "external_id_column": None}}
        result = subprocess.run([exe, csv], input=json.dumps(request).encode(),
                                cwd=tmp, stdout=subprocess.PIPE, timeout=30, check=True)
        if json.loads(result.stdout)["rows"][0]["amount_cents"] != "1234":
            raise SystemExit("O leitor empacotado não preservou os centavos")

        # Verify --analyze mode with CSV, PDF (PyMuPDF) and XLSX (openpyxl) inside the frozen binary
        import pymupdf
        import openpyxl

        pdf_path = Path(tmp) / "teste.pdf"
        doc = pymupdf.open()
        page = doc.new_page()
        page.insert_text((50, 50), "01/01/2026 Teste PDF -12,34")
        doc.save(str(pdf_path))
        doc.close()

        xlsx_path = Path(tmp) / "teste.xlsx"
        wb = openpyxl.Workbook()
        ws = wb.active
        ws.append(["Data", "Lançamento", "Valor"])
        ws.append(["01/01/2026", "Teste XLSX", "-12,34"])
        wb.save(str(xlsx_path))
        wb.close()

        analyze_req = {
            "protocol_version": 2,
            "files": [
                {"path": str(csv), "name": "teste.csv"},
                {"path": str(pdf_path), "name": "teste.pdf"},
                {"path": str(xlsx_path), "name": "teste.xlsx"},
            ],
            "password": "",
            "context": {},
        }
        analyze_res = subprocess.run([exe, "--analyze"], input=json.dumps(analyze_req).encode(),
                                     cwd=tmp, stdout=subprocess.PIPE, timeout=30, check=True)
        parsed_analyze = json.loads(analyze_res.stdout)
        if parsed_analyze.get("protocol_version") != 2:
            raise SystemExit("O modo --analyze do leitor empacotado falhou na verificação")
        for fr in parsed_analyze.get("files", []):
            if fr.get("status") != "ok" or fr.get("record_count", 0) < 1:
                raise SystemExit(f"O leitor empacotado falhou ao ler {fr.get('file_name')}: {fr}")


if __name__ == "__main__":
    main()
