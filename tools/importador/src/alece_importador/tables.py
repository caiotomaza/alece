"""Conversão local de tabelas com cabeçalhos explícitos."""
import csv
import io
import zipfile
from datetime import date
from decimal import Decimal


def table_text(data, layout):
    stream = io.BytesIO(data)
    output = io.StringIO()
    writer = csv.writer(output, delimiter=layout.delimiter)
    header = None
    count = 0

    def append(row):
        nonlocal header, count
        if not any(v is not None and str(v).strip() for v in row):
            return
        if len(row) > 128 or count > 100000:
            raise ValueError("Tabela grande demais")
        cells = ["" if v is None else str(v).strip() for v in row]
        if header is None:
            if not {layout.date_column, layout.description_column,
                    layout.amount_column}.issubset(cells):
                raise ValueError("Confira o cabeçalho")
            header = cells
        elif cells == header:
            return
        else:
            amount = header.index(layout.amount_column)
            day = header.index(layout.date_column)
            if len(row) != len(header):
                raise ValueError("Colunas inconsistentes")
            if isinstance(row[day], date):
                cells[day] = row[day].strftime(layout.date_format)
            if not isinstance(row[amount], bool) and isinstance(row[amount], (float, int, Decimal)):
                cells[amount] = format(Decimal(str(row[amount])), "f").replace(
                    ".", layout.decimal_separator)
        writer.writerow(cells)
        count += 1
        if output.tell() > 32000000:
            raise ValueError("Tabela grande demais")

    if data.startswith(b"PK"):
        import openpyxl
        with zipfile.ZipFile(stream) as archive:
            if sum(f.file_size for f in archive.infolist()) > 64000000:
                raise ValueError("Planilha grande demais")
        book = openpyxl.load_workbook(stream, read_only=True,
                                     data_only=True, keep_links=False)
        try:
            sheet = book.worksheets[0]
            if (sheet.max_row or 0) > 100001 or (sheet.max_column or 0) > 128:
                raise ValueError("Planilha grande demais")
            for row in sheet.values:
                append(row)
        finally:
            book.close()
    else:
        import pdfplumber
        with pdfplumber.open(stream) as document:
            if len(document.pages) > 200:
                raise ValueError("PDF grande demais")
            for page in document.pages:
                for table in page.extract_tables():
                    for row in table:
                        append(row)
    if count <= 1:
        raise ValueError("Sem tabela")
    return output.getvalue()
