"""Leitura de lançamentos bancários OFX em BRL, sem processar XML externo."""
import csv
import io
import re
from datetime import datetime
from html import unescape


def ofx_text(data, layout):
    try:
        text = data.decode("utf-8-sig")
    except UnicodeError:
        text = data.decode("cp1252")
    if "<!DOCTYPE" in text.upper() or "<!ENTITY" in text.upper():
        raise ValueError("Declaração não suportada")
    currencies = re.findall(r"<CURDEF>\s*([^<\s]+)", text, re.I)
    if not currencies or any(c.upper() != "BRL" for c in currencies):
        raise ValueError("Moeda não suportada")
    result = io.StringIO()
    writer = csv.writer(result, delimiter=layout.delimiter)
    writer.writerow([layout.date_column, layout.description_column,
                     layout.amount_column, "FITID"])
    records = re.split(r"<STMTTRN\s*>", text, flags=re.I)
    if len(records) < 2 or len(records) > 100001:
        raise ValueError("Número de registros inválido")
    ids = set()
    for record in records[1:]:
        row = re.split(r"</STMTTRN\s*>", record, maxsplit=1, flags=re.I)[0]

        def field(tag):
            match = re.search("<" + tag + r">([^<\r\n]*)", row, re.I)
            return unescape(match.group(1).strip()) if match else ""

        day = datetime.strptime(field("DTPOSTED")[:8], "%Y%m%d")
        amount = field("TRNAMT")
        if not re.fullmatch(r"[+-]?\d+(\.\d{1,2})?", amount):
            raise ValueError("Valor inválido")
        identifier = field("FITID")
        if not identifier or identifier in ids:
            raise ValueError("Identificador ausente ou repetido")
        ids.add(identifier)
        memo_v = field("MEMO")
        name_v = field("NAME")
        desc_v = memo_v or name_v
        if memo_v and name_v and name_v.lower() not in memo_v.lower():
            desc_v = f"{name_v} - {memo_v}"
        writer.writerow([day.strftime(layout.date_format),
                         desc_v,
                         amount.replace(".", layout.decimal_separator), identifier])
    return result.getvalue()
