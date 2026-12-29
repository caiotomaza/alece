import os
import tempfile
import time
import unittest

from alece_importador.delimited import ImportFormatError, Layout, preview_bytes
from alece_importador import smart


class ImporterStabilityTests(unittest.TestCase):

    def setUp(self):
        self.layout = Layout(
            date_column="Data",
            description_column="Descricao",
            amount_column="Valor",
            delimiter=";",
            date_format="%d/%m/%Y",
        )

    def test_large_statement_performance_and_exact_totals(self):
        lines = ["Data;Descricao;Valor"]
        expected_credits = 0
        expected_debits = 0
        for i in range(1, 1001):
            day = (i % 28) + 1
            if i % 3 == 0:
                cents = 15025
                expected_credits += cents
                lines.append(f"{day:02d}/12/2026;Recebimento #{i};150,25")
            else:
                cents = 4250
                expected_debits += cents
                lines.append(f"{day:02d}/12/2026;Compra cartao #{i};-42,50")

        payload = "\n".join(lines).encode("utf-8")
        start = time.perf_counter()
        result = preview_bytes(payload, self.layout)
        elapsed = time.perf_counter() - start

        self.assertEqual(len(result.rows), 1000)
        self.assertEqual(result.credits_cents, expected_credits)
        self.assertEqual(result.debits_cents, -expected_debits)
        self.assertEqual(result.net_cents, expected_credits - expected_debits)
        self.assertLess(elapsed, 2.0, f"Parsing 1000 rows took too long: {elapsed:.3f}s")

    def test_rejects_corrupted_amount_safely(self):
        payload = (
            "Data;Descricao;Valor\n"
            "10/12/2026;Mercado;120,50\n"
            "11/12/2026;Linha quebrada;abc\n"
        ).encode("utf-8")
        with self.assertRaises(ImportFormatError):
            preview_bytes(payload, self.layout)

    def test_ofx_stability_with_multiple_transactions(self):
        ofx = (
            b"OFXHEADER:100\n"
            b"<OFX><CURDEF>BRL"
            b"<STMTTRN><DTPOSTED>20261205120000<TRNAMT>2500.00<FITID>1<MEMO>Salario</STMTTRN>"
            b"<STMTTRN><DTPOSTED>20261207120000<TRNAMT>-444.28<FITID>2<MEMO>Consorcio</STMTTRN>"
            b"<STMTTRN><DTPOSTED>20261215120000<TRNAMT>-25.00<FITID>3<MEMO>Barbeiro</STMTTRN>"
            b"</OFX>"
        )
        result = preview_bytes(ofx, self.layout)
        self.assertEqual(len(result.rows), 3)
        self.assertEqual(result.credits_cents, 250000)
        self.assertEqual(result.debits_cents, -46928)
        self.assertEqual(result.net_cents, 250000 - 46928)

    def test_cp1252_and_large_integer_values_preserve_exact_cents(self):
        cp_layout = Layout(
            date_column="Data",
            description_column="Descricao",
            amount_column="Valor",
            delimiter=";",
            date_format="%d/%m/%Y",
            encoding="cp1252",
        )
        payload = (
            "Data;Descricao;Valor\n"
            "05/12/2026;Transferência recebida;1.234.567,89\n"
            "06/12/2026;Pagamento prédio;-987.654,32\n"
        ).encode("cp1252")
        result = preview_bytes(payload, cp_layout)
        self.assertEqual(len(result.rows), 2)
        self.assertEqual(result.credits_cents, 123456789)
        self.assertEqual(result.debits_cents, -98765432)
        self.assertEqual(result.net_cents, 123456789 - 98765432)

    def test_smart_batch_isolates_corrupted_file_and_keeps_valid_statement(self):
        with tempfile.TemporaryDirectory() as tmp:
            good_csv = os.path.join(tmp, "extrato_banco_aurora.csv")
            bad_pdf = os.path.join(tmp, "fatura_corrompida.pdf")
            with open(good_csv, "w", encoding="utf-8-sig") as f:
                f.write("Data;Descrição;Valor\n")
                f.write("10/11/2026;SUPERMERCADO HORIZONTE;-185,40\n")
                f.write("12/11/2026;ESTORNO SUPERMERCADO HORIZONTE;185,40\n")
            with open(bad_pdf, "wb") as f:
                f.write(b"%PDF-1.4\x00corrupted-bytes-truncated")

            res = smart.analyze_batch(
                {
                    "files": [
                        {"path": good_csv, "name": "extrato_banco_aurora.csv"},
                        {"path": bad_pdf, "name": "fatura_corrompida.pdf"},
                    ],
                    "context": {
                        "expenses": [{"name": "Mercado", "category": "Essential"}],
                        "accounts": [{"id": "acc-1", "name": "Banco Aurora", "institution": "Banco Aurora"}],
                        "investments": [],
                        "incomes": [],
                        "learned_rules": [],
                    },
                }
            )
            statuses = {f["file_name"]: f["status"] for f in res["files"]}
            self.assertEqual(statuses["extrato_banco_aurora.csv"], "ok")
            self.assertEqual(statuses["fatura_corrompida.pdf"], "error")
            self.assertEqual(len(res["items"]), 2)
            # Estorno positivo deve ser identificado claramente
            credit = [it for it in res["items"] if int(it["amount_cents"]) > 0][0]
            self.assertEqual(int(credit["amount_cents"]), 18540)


if __name__ == "__main__":
    unittest.main()
