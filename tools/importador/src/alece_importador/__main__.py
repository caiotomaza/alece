"""Local subprocess entry point. No network or database access."""

from __future__ import annotations

import argparse
import json
import sys

from .delimited import Layout, ImportFormatError, preview_file
from .protocol import encode_preview


MAX_REQUEST_BYTES = 16 * 1024


def unique_object(pairs):
    result = {}

    for key, value in pairs:
        if key in result:
            raise ValueError("Duplicate JSON key")
        result[key] = value

    return result


def decode_layout(raw: bytes) -> Layout:
    if not raw or len(raw) > MAX_REQUEST_BYTES:
        raise ValueError("Invalid request size")

    payload = json.loads(
        raw.decode("utf-8"),
        object_pairs_hook=unique_object,
    )

    if not isinstance(payload, dict):
        raise ValueError("Invalid request")

    if set(payload) != {"protocol_version", "layout"}:
        raise ValueError("Invalid request fields")

    if (
        type(payload["protocol_version"]) is not int
        or payload["protocol_version"] != 1
    ):
        raise ValueError("Unsupported protocol")

    fields = payload["layout"]

    if not isinstance(fields, dict):
        raise ValueError("Invalid layout")

    for key, value in fields.items():
        if key == "invert_sign":
            if type(value) is not bool:
                raise ValueError("Invalid sign convention")
        elif key == "external_id_column" and value is None:
            continue
        elif not isinstance(value, str):
            raise ValueError("Invalid layout field")

    layout = Layout(**fields)
    layout.validate()

    return layout


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--analyze", action="store_true")
    parser.add_argument("file", nargs="?")
    args = parser.parse_args()

    if args.analyze:
        try:
            raw = sys.stdin.buffer.read()
            payload = json.loads(raw.decode("utf-8"))
            from .smart import analyze_batch

            result = analyze_batch(payload)
            out = json.dumps(result, ensure_ascii=False).encode("utf-8")
            sys.stdout.buffer.write(out)
            sys.stdout.buffer.flush()
            return 0
        except Exception:
            sys.stderr.write("ALECE_ANALYZE_ERROR\n")
            return 2

    if not args.file:
        sys.stderr.write("ALECE_IMPORT_INVALID\n")
        return 2

    try:
        request = sys.stdin.buffer.read(MAX_REQUEST_BYTES + 1)
        layout = decode_layout(request)
        preview = preview_file(args.file, layout)
        response = encode_preview(preview)

        sys.stdout.buffer.write(response)
        sys.stdout.buffer.flush()

        return 0

    except (
        ImportFormatError,
        ValueError,
        TypeError,
        UnicodeError,
        OSError,
        RecursionError,
    ):
        # Do not expose paths, raw financial data or credentials.
        sys.stderr.write("ALECE_IMPORT_INVALID\n")
        return 2


if __name__ == "__main__":
    raise SystemExit(main())