import json
import unittest

from alece_importador.__main__ import decode_layout
from alece_importador.delimited import preview_bytes
from alece_importador.protocol import encode_preview


class ProtocolTests(unittest.TestCase):

    def request(self):
        return {
            "protocol_version": 1,
            "layout": {
                "date_column": "Data",
                "description_column": "Descricao",
                "amount_column": "Valor",
            },
        }

    def test_wire_contract(self):
        layout = decode_layout(json.dumps(self.request()).encode())

        preview = preview_bytes(
            b"Data;Descricao;Valor\n"
            b"01/12/2026;Compra;-120,00\n"
            b"02/12/2026;Receita;150,00\n",
            layout,
        )

        result = json.loads(encode_preview(preview))

        self.assertEqual(result["protocol_version"], 1)
        self.assertEqual(result["record_count"], 2)
        self.assertEqual(result["credits_cents"], "15000")
        self.assertEqual(result["debits_cents"], "-12000")
        self.assertEqual(result["net_cents"], "3000")
        self.assertEqual(result["rows"][0]["amount_cents"], "-12000")
        self.assertIsNone(result["rows"][0]["external_id"])

    def test_invalid_version(self):
        for version in (2, True, "1"):
            request = self.request()
            request["protocol_version"] = version

            with self.assertRaises(ValueError):
                decode_layout(json.dumps(request).encode())

    def test_invalid_types(self):
        request = self.request()
        request["layout"]["invert_sign"] = "false"

        with self.assertRaises(ValueError):
            decode_layout(json.dumps(request).encode())

    def test_duplicate_keys(self):
        with self.assertRaises(ValueError):
            decode_layout(
                b'{"protocol_version":1,"protocol_version":2}'
            )

    def test_request_limit(self):
        with self.assertRaises(ValueError):
            decode_layout(b"x" * 20000)


if __name__ == "__main__":
    unittest.main()