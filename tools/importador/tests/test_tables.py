import os
import json
import subprocess
from dataclasses import asdict
from pathlib import Path
from tempfile import TemporaryDirectory
from datetime import date
from io import BytesIO
from unittest import TestCase, skipUnless
from alece_importador.delimited import Layout, preview_bytes
try:
    import openpyxl
except ImportError:
    openpyxl = None
try:
    import pymupdf
except ImportError:
    pymupdf = None


@skipUnless(openpyxl is not None and pymupdf is not None, "openpyxl e pymupdf opcionais não instalados")
class Tables(TestCase):
    def check(self, raw):
        result = preview_bytes(raw, Layout(
            date_column="Data", description_column="Descricao",
            amount_column="Valor"))
        if binary := os.getenv("ALECE_TEST_IMPORTER"):
            with TemporaryDirectory() as directory:
                path = Path(directory) / "source.csv"
                path.write_bytes(raw)
                request = dict(protocol_version=1, layout=asdict(
                    Layout("Data", "Descricao", "Valor")))
                response = subprocess.run([binary, str(path)], check=True,
                    input=json.dumps(request), text=True, stdout=subprocess.PIPE)
                self.assertEqual(json.loads(response.stdout)["rows"][0]["amount_cents"], "-1205")
        self.assertEqual(len(result.rows), 1)
        self.assertEqual(result.rows[0].amount_cents, -1205)
        self.assertEqual(result.rows[0].description, "Loja")

    def test_sheet(self):
        book = openpyxl.Workbook()
        book.active.append(["Data", "Descricao", "Valor"])
        book.active.append([date(2026, 1, 5), "Loja", -12.05])
        data = BytesIO()
        book.save(data)
        self.check(data.getvalue())

    def test_pdf(self):
        with pymupdf.open() as doc:
            page = doc.new_page()
            for x in (50, 150, 250, 350):
                page.draw_line((x, 50), (x, 110))
            for y in (50, 80, 110):
                page.draw_line((50, y), (350, y))
            for y, row in [(70, ["Data", "Descricao", "Valor"]),
                           (100, ["05/01/2026", "Loja", "-12,05"])]:
                for i, value in enumerate(row):
                    page.insert_text((60+i*100, y), value)
            self.check(doc.tobytes())
