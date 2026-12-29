"""Strict, local and side-effect-free financial file reader."""

from __future__ import annotations

import csv
import hashlib
import io
import re

from dataclasses import dataclass
from datetime import datetime
from decimal import Decimal
from pathlib import Path


MAX_FILE_BYTES = 32 * 1024 * 1024
MAX_ROWS = 100_000
MAX_COLUMNS = 128
MAX_FIELD_LENGTH = 16_384
MAX_CENTS = 2**63 - 1
MIN_CENTS = -(2**63)


class ImportFormatError(ValueError):
    """The file or its explicit layout is invalid."""


@dataclass(frozen=True, slots=True)
class Layout:
    date_column: str
    description_column: str
    amount_column: str
    delimiter: str = ";"
    encoding: str = "utf-8-sig"
    date_format: str = "%d/%m/%Y"
    decimal_separator: str = ","
    thousands_separator: str = "."
    invert_sign: bool = False
    external_id_column: str | None = None

    def validate(self) -> None:
        if self.delimiter not in (";", ",", "\t", "|"):
            raise ImportFormatError("Unsupported delimiter")

        if self.encoding not in (
            "utf-8", "utf-8-sig", "cp1252", "iso-8859-1"
        ):
            raise ImportFormatError("Unsupported encoding")

        if self.date_format not in (
            "%d/%m/%Y", "%Y-%m-%d", "%d-%m-%Y"
        ):
            raise ImportFormatError("Unsupported date format")

        if self.decimal_separator not in (".", ","):
            raise ImportFormatError("Invalid decimal separator")

        if self.thousands_separator not in ("", ".", ","):
            raise ImportFormatError("Invalid thousands separator")

        if self.decimal_separator == self.thousands_separator:
            raise ImportFormatError("Ambiguous numeric convention")

        columns = [
            self.date_column,
            self.description_column,
            self.amount_column,
        ]

        if self.external_id_column is not None:
            columns.append(self.external_id_column)

        if any(not value.strip() for value in columns):
            raise ImportFormatError("Empty column mapping")

        if len(set(columns)) != len(columns):
            raise ImportFormatError("Repeated column mapping")


@dataclass(frozen=True, slots=True)
class ImportedRow:
    record_number: int
    source_line_start: int
    source_line_end: int
    effective_date: str
    description: str
    amount_cents: int
    external_id: str | None
    evidence_id: str
    raw_fields: tuple[str, ...]


@dataclass(frozen=True, slots=True)
class ImportPreview:
    file_sha256: str
    headers: tuple[str, ...]
    rows: tuple[ImportedRow, ...]
    credits_cents: int
    debits_cents: int
    net_cents: int


def parse_amount(value: str, layout: Layout) -> int:
    layout.validate()

    value = value.strip()

    if not value or len(value) > 64:
        raise ImportFormatError("Invalid monetary value")

    decimal = re.escape(layout.decimal_separator)

    if layout.thousands_separator:
        group = re.escape(layout.thousands_separator)
        integer = (
            rf"(?:[0-9]+|[0-9]{{1,3}}"
            rf"(?:{group}[0-9]{{3}})+)"
        )
    else:
        integer = r"[0-9]+"

    pattern = rf"[+-]?{integer}(?:{decimal}[0-9]{{1,2}})?"

    if re.fullmatch(pattern, value) is None:
        raise ImportFormatError("Invalid monetary format")

    if layout.thousands_separator:
        value = value.replace(layout.thousands_separator, "")

    value = value.replace(layout.decimal_separator, ".")

    amount = Decimal(value)
    parts = amount.as_tuple()

    coefficient = 0

    for digit in parts.digits:
        coefficient = coefficient * 10 + digit

    cents = coefficient * 10 ** (parts.exponent + 2)

    if parts.sign:
        cents = -cents

    if layout.invert_sign:
        cents = -cents

    if not MIN_CENTS <= cents <= MAX_CENTS:
        raise ImportFormatError("Monetary overflow")

    return cents


def parse_date(value: str, layout: Layout) -> str:
    value = value.strip()

    try:
        parsed = datetime.strptime(value, layout.date_format)
    except ValueError as exc:
        raise ImportFormatError("Invalid date") from exc

    if parsed.strftime(layout.date_format) != value:
        raise ImportFormatError("Noncanonical date")

    return parsed.date().isoformat()


def checked_sum(left: int, right: int) -> int:
    result = left + right

    if not MIN_CENTS <= result <= MAX_CENTS:
        raise ImportFormatError("Financial total overflow")

    return result


def preview_bytes(data: bytes, layout: Layout) -> ImportPreview:
    layout.validate()

    if not data:
        raise ImportFormatError("Empty file")

    if len(data) > MAX_FILE_BYTES:
        raise ImportFormatError("File exceeds size limit")

    digest = hashlib.sha256(data).hexdigest()

    try:
        if b"<OFX>" in data[:4096].upper():
            from dataclasses import replace
            from .ofx import ofx_text
            layout = replace(layout, external_id_column="FITID")
            layout.validate()
            text = ofx_text(data, layout)
        elif data.startswith((b"PK", b"%PDF-")):
            from .tables import table_text
            text = table_text(data, layout)
        else:
            text = data.decode(layout.encoding, errors="strict")
            if layout.encoding == "utf-8" and text.startswith("\ufeff"):
                text = text[1:]
    except UnicodeError as exc:
        raise ImportFormatError("Invalid file encoding") from exc

    if "\x00" in text:
        raise ImportFormatError("Binary content in text file")

    reader = csv.reader(
        io.StringIO(text, newline=""),
        delimiter=layout.delimiter,
        strict=True,
    )

    rows: list[ImportedRow] = []
    credits = 0
    debits = 0

    try:
        headers = tuple(next(reader, ()))

        if not headers or len(headers) > MAX_COLUMNS:
            raise ImportFormatError("Invalid header")

        if any(
            not name.strip() or len(name) > MAX_FIELD_LENGTH
            for name in headers
        ):
            raise ImportFormatError("Invalid header field")

        if len(set(headers)) != len(headers):
            raise ImportFormatError("Duplicate header")

        required = [
            layout.date_column,
            layout.description_column,
            layout.amount_column,
        ]

        if layout.external_id_column is not None:
            required.append(layout.external_id_column)

        if any(name not in headers for name in required):
            raise ImportFormatError("Mapped column not found")

        indexes = {name: headers.index(name) for name in required}

        record_number = 0

        while True:
            line_start = reader.line_num + 1

            try:
                fields = next(reader)
            except StopIteration:
                break

            record_number += 1

            if record_number > MAX_ROWS:
                raise ImportFormatError("Row limit exceeded")

            if not fields or all(not value.strip() for value in fields):
                continue

            try:
                if len(fields) != len(headers):
                    raise ImportFormatError("Invalid column count")

                if any(len(value) > MAX_FIELD_LENGTH for value in fields):
                    raise ImportFormatError("Field exceeds size limit")

                date = parse_date(
                    fields[indexes[layout.date_column]], layout
                )

                description = fields[
                    indexes[layout.description_column]
                ].strip()

                if not description:
                    raise ImportFormatError("Empty description")

                amount = parse_amount(
                    fields[indexes[layout.amount_column]], layout
                )

                external_id = None

                if layout.external_id_column is not None:
                    external_id = fields[
                        indexes[layout.external_id_column]
                    ].strip() or None

                evidence_id = hashlib.sha256(
                    f"{digest}:{record_number}".encode("ascii")
                ).hexdigest()

                if amount > 0:
                    credits = checked_sum(credits, amount)
                elif amount < 0:
                    debits = checked_sum(debits, amount)

                rows.append(ImportedRow(
                    record_number=record_number,
                    source_line_start=line_start,
                    source_line_end=reader.line_num,
                    effective_date=date,
                    description=description,
                    amount_cents=amount,
                    external_id=external_id,
                    evidence_id=evidence_id,
                    raw_fields=tuple(fields),
                ))

            except ImportFormatError as exc:
                raise ImportFormatError(
                    f"Record {record_number}, line {line_start}: {exc}"
                ) from exc

    except csv.Error as exc:
        raise ImportFormatError(
            f"Malformed CSV near line {reader.line_num}"
        ) from exc

    if not rows:
        raise ImportFormatError("No financial records")

    return ImportPreview(
        file_sha256=digest,
        headers=headers,
        rows=tuple(rows),
        credits_cents=credits,
        debits_cents=debits,
        net_cents=checked_sum(credits, debits),
    )


def preview_file(path: str | Path, layout: Layout) -> ImportPreview:
    with Path(path).open("rb") as source:
        data = source.read(MAX_FILE_BYTES + 1)

    return preview_bytes(data, layout)