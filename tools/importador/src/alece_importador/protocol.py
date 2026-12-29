"""Versioned transport contract for the ALECE importer."""

from __future__ import annotations

import json

from .delimited import ImportPreview


PROTOCOL_VERSION = 1
MAX_RESPONSE_BYTES = 128 * 1024 * 1024


def encode_preview(preview: ImportPreview) -> bytes:
    payload = {
        "protocol_version": PROTOCOL_VERSION,
        "file_sha256": preview.file_sha256,
        "headers": list(preview.headers),
        "record_count": len(preview.rows),
        "credits_cents": str(preview.credits_cents),
        "debits_cents": str(preview.debits_cents),
        "net_cents": str(preview.net_cents),
        "rows": [
            {
                "record_number": row.record_number,
                "source_line_start": row.source_line_start,
                "source_line_end": row.source_line_end,
                "effective_date": row.effective_date,
                "description": row.description,
                "amount_cents": str(row.amount_cents),
                "external_id": row.external_id,
                "evidence_id": row.evidence_id,
                "raw_fields": list(row.raw_fields),
            }
            for row in preview.rows
        ],
    }

    result = json.dumps(
        payload,
        ensure_ascii=False,
        allow_nan=False,
        separators=(",", ":"),
    ).encode("utf-8")

    if len(result) > MAX_RESPONSE_BYTES:
        raise ValueError("Response exceeds protocol limit")

    return result