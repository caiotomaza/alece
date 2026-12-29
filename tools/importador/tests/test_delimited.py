import hashlib
import tempfile
import unittest

from dataclasses import replace
from pathlib import Path

from alece_importador.delimited import (
    ImportFormatError,
    Layout,
    parse_amount,
    preview_bytes,
    preview_file,
)


class DelimitedReaderTests(unittest.TestCase):

    def setUp(self):
        self.layout = Layout(
            date_column="Data",
            description_column="Descricao",
            amount_column="Valor",
        )

    def test_exact_money(self):
        cases = {
            "1.234,56": 123456,
            "-1.234,56": -123456,
            "+12,00": 1200,
            "0,01": 1,
            "-0,01": -1,
            "0": 0,
            "92233720368547758,07": 2**63 - 1,
            "-92233720368547758,08": -(2**63),
        }

        for value, expected in cases.items():
            with self.subTest(value=value):
                self.assertEqual(
                    parse_amount(value, self.layout), expected
                )

    def test_invalid_money(self):
        for value in (
            "", "1,001", "NaN", "Infinity", "1e3",
            "12.34,56", "R$ 10,00", "1 000,00",
            "92233720368547758,08",
            "-92233720368547758,09",
        ):
            with self.subTest(value=value):
                with self.assertRaises(ImportFormatError):
                    parse_amount(value, self.layout)

    def test_sign_convention(self):
        layout = replace(self.layout, invert_sign=True)

        self.assertEqual(parse_amount("10,00", layout), -1000)
        self.assertEqual(parse_amount("-10,00", layout), 1000)

    def test_duplicate_legitimate_transactions(self):
        data = (
            "Data;Descricao;Valor\n"
            "01/12/2026;Compra;-120,00\n"
            "01/12/2026;Compra;-120,00\n"
            "01/12/2026;Compra;120,00\n"
        ).encode()

        result = preview_bytes(data, self.layout)

        self.assertEqual(len(result.rows), 3)
        self.assertEqual(result.credits_cents, 12000)
        self.assertEqual(result.debits_cents, -24000)
        self.assertEqual(result.net_cents, -12000)

        self.assertEqual(
            len({row.evidence_id for row in result.rows}), 3
        )

        self.assertEqual(
            result.file_sha256, hashlib.sha256(data).hexdigest()
        )

        self.assertEqual(
            result, preview_bytes(data, self.layout)
        )

    def test_equal_credit_and_debit(self):
        data = (
            "Data;Descricao;Valor\n"
            "01/12/2026;Operacao;-120,00\n"
            "01/12/2026;Operacao;120,00\n"
        ).encode()

        result = preview_bytes(data, self.layout)

        self.assertEqual(len(result.rows), 2)
        self.assertEqual(result.net_cents, 0)

    def test_utf8_bom(self):
        data = (
            "Data;Descricao;Valor\n"
            "01/12/2026;Pagamento;-39,90\n"
        ).encode("utf-8-sig")

        result = preview_bytes(data, self.layout)

        self.assertEqual(result.rows[0].amount_cents, -3990)

    def test_cp1252(self):
        description = "Caf\u00e9"

        data = (
            "Data;Descricao;Valor\n"
            f"01/12/2026;{description};-10,00\n"
        ).encode("cp1252")

        result = preview_bytes(
            data, replace(self.layout, encoding="cp1252")
        )

        self.assertEqual(result.rows[0].description, description)

    def test_tsv(self):
        layout = replace(
            self.layout,
            delimiter="\t",
            decimal_separator=".",
            thousands_separator=",",
            date_format="%Y-%m-%d",
        )

        result = preview_bytes(
            b"Data\tDescricao\tValor\n"
            b"2026-12-01\tCompra\t-1234.56\n",
            layout,
        )

        self.assertEqual(result.rows[0].amount_cents, -123456)

    def test_quoted_fields_and_origin(self):
        result = preview_bytes(
            b"Data;Descricao;Valor\n"
            b'01/12/2026;"Compra; adicional\nDetalhe";-15,00\n',
            self.layout,
        )

        row = result.rows[0]

        self.assertEqual(row.source_line_start, 2)
        self.assertEqual(row.source_line_end, 3)
        self.assertEqual(row.raw_fields[2], "-15,00")
        self.assertEqual(row.description, "Compra; adicional\nDetalhe")

    def test_external_identifier(self):
        layout = replace(
            self.layout, external_id_column="ID"
        )

        result = preview_bytes(
            b"Data;Descricao;Valor;ID\n"
            b"01/12/2026;Compra;-10,00;bank-001\n",
            layout,
        )

        self.assertEqual(result.rows[0].external_id, "bank-001")

    def test_invalid_files(self):
        invalid = [
            b"",
            b"Data;Descricao;Valor\n",
            b"Data;Descricao;Valor;Valor\n",
            b"Data;Descricao;Outra\n",
            b"Data;Descricao;Valor\n31/02/2026;Compra;-10,00\n",
            b"Data;Descricao;Valor\n1/12/2026;Compra;-10,00\n",
            b"Data;Descricao;Valor\n01/12/2026;;-10,00\n",
            b"Data;Descricao;Valor\n01/12/2026;Compra\n",
            b"Data;Descricao;Valor\n01/12/2026;Compra;-10,00;Extra\n",
            b'Data;Descricao;Valor\n01/12/2026;"broken\n',
            b"Data;Descricao;Valor\n\x00",
            b"Data;Descricao;Valor\n\xff",
        ]

        for data in invalid:
            with self.subTest(data=data):
                with self.assertRaises(ImportFormatError):
                    preview_bytes(data, self.layout)

    def test_invalid_layout(self):
        for layout in (
            replace(self.layout, delimiter="::"),
            replace(self.layout, encoding="unknown"),
            replace(self.layout, decimal_separator="."),
            replace(self.layout, amount_column="Data"),
        ):
            with self.assertRaises(ImportFormatError):
                layout.validate()

    def test_total_overflow(self):
        data = (
            "Data;Descricao;Valor\n"
            "01/12/2026;A;92233720368547758,07\n"
            "01/12/2026;B;0,01\n"
        ).encode()

        with self.assertRaises(ImportFormatError):
            preview_bytes(data, self.layout)

    def test_file_is_not_modified(self):
        data = (
            b"Data;Descricao;Valor\n"
            b"01/12/2026;Compra;-10,00\n"
        )

        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "statement.csv"
            path.write_bytes(data)

            result = preview_file(path, self.layout)

            self.assertEqual(path.read_bytes(), data)
            self.assertEqual(result.net_cents, -1000)


if __name__ == "__main__":
    unittest.main()