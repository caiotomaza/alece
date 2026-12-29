import unittest
from alece_importador.delimited import preview_bytes, Layout


class OFX(unittest.TestCase):
    raw = b"OFXHEADER:100\n<OFX><CURDEF>BRL<STMTTRN><DTPOSTED>20261221120000<TRNAMT>-21.05<FITID>117<MEMO>Loja</STMTTRN></OFX>"
    layout = Layout("Data", "Descricao", "Valor")

    def test_statement(self):
        result = preview_bytes(self.raw, self.layout)
        self.assertEqual(result.rows[0].amount_cents, -2105)
        self.assertEqual(result.rows[0].external_id, "117")

    def test_unknown_currency(self):
        with self.assertRaises(ValueError):
            preview_bytes(self.raw.replace(b"BRL", b"USD"), self.layout)
