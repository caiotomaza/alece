import unittest
from alece_importador import smart
from alece_importador.smart import (
    _parse_inter_pdf,
    _parse_itau_pdf,
    classify_row,
    extract_merchant_key,
)


class SmartImporterTests(unittest.TestCase):
    def test_inter_pdf_parsing_and_classification(self):
        sample = [
            "\n".join(
                [
                    "MARIA SILVA SANTOS",
                    "Instituição: Banco Inter",
                    "6 de Outubro de 2026 Saldo do dia: R$ 2.040,26",
                    'Pix enviado: "Cp :16501555-Posto Exemplo Ltda" -R$ 20,00 R$ 3.044,80',
                    'Pagamento de Titulo: "HORIZONTE ADM DE CONSORCIO LTDA" -R$ 888,56 R$ 2.110,26',
                    "29 de Setembro de 2026 Saldo do dia: R$ 2.800,67",
                    'Pix enviado: "Cp :18236120-Joao Pereira" -R$ 25,00 R$ 2.800,67',
                    "9 de Outubro de 2026 Saldo do dia: R$ 1.884,86",
                    'Resgate: "CDB POS DI LIQ. BANCO INTER S A" R$ 59,39 R$ 602,28',
                    'Pix enviado: "Cp :60701190-Maria Silva Santos" -R$ 1.341,97 R$ 542,89',
                ]
            )
        ]
        rows = _parse_inter_pdf(sample)
        self.assertEqual(len(rows), 5)
        self.assertEqual(rows[0]["effective_date"], "2026-10-06")
        self.assertEqual(rows[0]["amount_cents"], -2000)
        self.assertEqual(rows[1]["amount_cents"], -88856)

        ctx = {
            "holder_name": "Maria Silva Santos",
            "accounts": [{"id": "acc-inter", "name": "Inter"}],
            "expenses": [
                {"id": "e1", "name": "Combustível", "category": "Essential", "kind": "predictable", "amount_cents": 15000},
                {"id": "e2", "name": "Consórcio Moto", "category": "Strategic", "kind": "predictable", "amount_cents": 89000},
                {"id": "e3", "name": "Barbeiro", "category": "Optional", "kind": "predictable", "amount_cents": 2500},
            ],
            "incomes": [{"id": "i1", "name": "Salário", "amount_cents": 250000}],
            "investments": [{"name": "CDB Inter", "institution": "Banco Inter", "category": "Reserve"}],
            "learned_rules": [],
        }

        c_fuel = classify_row(rows[0], "Banco Inter", ctx)
        self.assertEqual(c_fuel["target_type"], "expense")
        self.assertEqual(c_fuel["target_name"], "Combustível")
        self.assertEqual(c_fuel["account_id"], "acc-inter")

        c_cons = classify_row(rows[1], "Banco Inter", ctx)
        self.assertEqual(c_cons["target_type"], "expense")
        self.assertEqual(c_cons["target_name"], "Consórcio Moto")

        # Unrecognized merchant must NOT be guessed as Barbeiro solely by value proximity
        c_barber = classify_row(rows[2], "Banco Inter", ctx)
        self.assertEqual(c_barber["target_type"], "expense")
        self.assertEqual(c_barber["target_name"], "Joao Pereira")
        self.assertEqual(c_barber["category"], "Unexpected")
        self.assertEqual(c_barber["confidence"], "low")

        c_resgate = classify_row(rows[3], "Banco Inter", ctx)
        self.assertEqual(c_resgate["target_type"], "investment_withdraw")

        c_self = classify_row(rows[4], "Banco Inter", ctx)
        self.assertEqual(c_self["target_type"], "transfer")

        # Learned rule overrides default classification
        ctx["learned_rules"] = [
            {
                "pattern": extract_merchant_key(rows[2]["description"]),
                "target_type": "expense",
                "target_name": "Barbeiro",
                "category": "Optional",
                "account_id": "acc-inter",
            }
        ]
        c_learned = classify_row(rows[2], "Banco Inter", ctx)
        self.assertEqual(c_learned["confidence"], "high")
        self.assertIn("Aprendido", c_learned["reason"])

    def test_itau_pdf_skips_future_and_parses_multiline(self):
        sample = [
            "\n".join(
                [
                    "Extrato conta corrente",
                    "Lançamentos futuros",
                    "Saídas futuras",
                    "10/01/2027 SAÍDA APLIC AUTOMAT -245,21",
                    "COFRINHOS",
                    "Lançamentos",
                    "Data Lançamentos Descrição Valor (R$) Saldo (R$)",
                    "18/12/2026 2.315,06",
                    "18/12/2026 SALÁRIO EMPRESA EXEMPLO CONSULTORIA E 1.000,00",
                    "ASSESS",
                    "10/12/2026 SAÍDA APLICACAO COFRINHOS -245,21",
                    "Posição consolidada",
                ]
            )
        ]
        rows = _parse_itau_pdf(sample)
        self.assertEqual(len(rows), 2)
        self.assertEqual(rows[0]["effective_date"], "2026-12-18")
        self.assertEqual(rows[0]["amount_cents"], 100000)
        self.assertIn("EMPRESA EXEMPLO", rows[0]["description"])
        self.assertEqual(rows[1]["amount_cents"], -24521)

    def test_inter_invoice_pdf_and_csv_and_dedup(self):
        from alece_importador.smart import _parse_inter_invoice_pdf, _parse_tabular_rows

        inv_pages = [
            "\n".join(
                [
                    "Despesas da fatura",
                    "CARTÃO 4000****1234",
                    "Data",
                    "Movimentação",
                    "Beneficiário",
                    "Valor",
                    "29 de out. 2026",
                    "ALVORADA DISTRIBUIDORA",
                    "-",
                    "R$ 10,79",
                    "07 de nov. 2026",
                    "PAGAMENTO ON LINE",
                    "-",
                    "+ R$ 517,58",
                    "Total CARTÃO 4000****1234",
                    "R$ 916,97",
                    "Próxima fatura",
                    "MP *LOJA ONLINE (Parcela 02 de 02)",
                    "R$ 158,83",
                ]
            )
        ]
        inv_rows = _parse_inter_invoice_pdf(inv_pages)
        self.assertEqual(len(inv_rows), 2)
        self.assertEqual(inv_rows[0]["effective_date"], "2026-10-29")
        self.assertEqual(inv_rows[0]["amount_cents"], -1079)
        self.assertEqual(inv_rows[1]["amount_cents"], 51758)

        csv_grid = [
            [" Extrato Conta Corrente "],
            ["Conta ", "123456789"],
            ["Data Lançamento", "Histórico", "Descrição", "Valor", "Saldo"],
            ["10/11/2026", "Pix enviado", "Mr Mix", "-16,00", "604,91"],
        ]
        csv_rows = _parse_tabular_rows(csv_grid)
        self.assertEqual(len(csv_rows), 1)
        self.assertEqual(csv_rows[0]["effective_date"], "2026-11-10")
        self.assertEqual(csv_rows[0]["amount_cents"], -1600)
        self.assertIn("Mr Mix", csv_rows[0]["description"])

    def test_investment_yield_classified_as_investment_deposit(self) -> None:
        cls = smart.classify_row(
            {
                "effective_date": "2026-12-07",
                "description": "RENDIMENTOS REND PAGO APLIC AUT MAIS",
                "amount_cents": 1,
            },
            "Itaú",
            {
                "accounts": [{"id": "acc-itau", "name": "Itaú", "balance_cents": 237563, "movement_count": 5}],
                "investments": [{"name": "Reserva Itaú", "institution": "Itaú", "category": "Reserve"}],
            },
        )
        self.assertEqual(cls["target_type"], "investment_deposit")
        self.assertEqual(cls["target_name"], "Reserva Itaú")
        self.assertEqual(cls["account_id"], "acc-itau")

    def test_pick_account_prefers_bank_then_activity_then_balance(self) -> None:
        accounts = [
            {"id": "a1", "name": "Conta A", "institution": "Inter", "balance_cents": 50000, "movement_count": 0},
            {"id": "a2", "name": "Conta B", "institution": "Itaú", "balance_cents": 200000, "movement_count": 0},
        ]
        # No bank match -> highest balance when movement counts tie
        self.assertEqual(smart._pick_account_id("", accounts), "a2")
        # Bank match wins even if lower balance
        self.assertEqual(smart._pick_account_id("Banco Inter", accounts), "a1")
        # Higher movement count wins over higher balance when bank is unknown
        accounts[0]["movement_count"] = 12
        self.assertEqual(smart._pick_account_id("", accounts), "a1")

    def test_bank_insurance_and_third_party_pix_are_not_auto_ignored(self) -> None:
        ctx = {
            "holder_name": "Maria Silva Santos",
            "accounts": [{"id": "acc-itau", "name": "Itaú", "institution": "Itaú", "movement_count": 5, "balance_cents": 200000}],
            "expenses": [],
            "incomes": [],
            "investments": [],
            "learned_rules": [],
        }
        seguro = classify_row(
            {"effective_date": "2026-11-10", "description": "SAIDA SEGURO TRANSACOES ITAU", "amount_cents": -1490},
            "Itaú",
            ctx,
        )
        self.assertEqual(seguro["target_type"], "expense")
        self.assertEqual(seguro["category"], "Unexpected")

        pix_third_party = classify_row(
            {
                "effective_date": "2026-11-08",
                "description": "Ana Souza Lima - Pix recebido: Cp :00360305-ANA SOUZA LIMA",
                "amount_cents": 50000,
            },
            "Inter",
            ctx,
        )
        self.assertEqual(pix_third_party["target_type"], "income")

    def test_partial_token_match_requires_value_proximity_or_all_tokens(self):
        ctx = {
            "accounts": [{"id": "acc-itau", "name": "Itaú", "institution": "Itaú", "movement_count": 5, "balance_cents": 200000}],
            "expenses": [
                {"id": "e1", "name": "Google IA Pro", "category": "Essential", "kind": "predictable", "amount_cents": 2400},
                {"id": "e2", "name": "Barbeiro", "category": "Essential", "kind": "predictable", "amount_cents": 2500},
            ],
            "incomes": [],
            "investments": [],
            "learned_rules": [],
        }
        # Same provider ("google") + close price (R$ 23,99 vs R$ 24,00) -> matches Google IA Pro
        c_match = classify_row(
            {"effective_date": "2026-12-20", "description": "DL*GOOGLE GoogleSAO PAULOBR", "amount_cents": -2399},
            "Itaú",
            ctx,
        )
        self.assertEqual(c_match["target_name"], "Google IA Pro")
        self.assertEqual(c_match["category"], "Essential")

        # Same provider ("google") even with different price -> still links to Google IA Pro so UI groups them together (user can Desvincular any outlier)
        c_other = classify_row(
            {"effective_date": "2026-12-20", "description": "GOOGLE PLAY APPS", "amount_cents": -3599},
            "Itaú",
            ctx,
        )
        self.assertEqual(c_other["target_name"], "Google IA Pro")
        self.assertEqual(c_other["category"], "Essential")

        # Unrelated merchant with same value as Barbeiro -> must NOT hijack Barbeiro
        c_unrelated = classify_row(
            {"effective_date": "2026-12-20", "description": "PAY2ALL INSTITUICAO DE PAGAMENTO LTDA.", "amount_cents": -2500},
            "Itaú",
            ctx,
        )
        self.assertEqual(c_unrelated["target_name"], "PAY2ALL INSTITUICAO DE PAGAMENTO LTDA.")
        self.assertEqual(c_unrelated["category"], "Unexpected")

    def test_investment_matching_accents_cedilla_abbreviations_and_cross_institution(self):
        ctx = {
            "accounts": [
                {"id": "acc-inter", "name": "Inter", "institution": "Inter", "movement_count": 5, "balance_cents": 200000},
            ],
            "expenses": [],
            "incomes": [],
            "investments": [
                {"name": "Poupança", "institution": "Caixa", "category": "Reserve"},
                {"name": "CDB MAIS LIMITE DE CREDITO", "institution": "Inter", "category": "Reserve"},
                {"name": "CDB DE LIQUIDEZ DIARIA", "institution": "Inter", "category": "Reserve"},
            ],
            "learned_rules": [],
        }

        # "Poupanca" (no cedilla) at Inter must still match registered "Poupança" (Caixa)
        c_poup = classify_row(
            {"effective_date": "2026-12-10", "description": "Aplicacao Poupanca", "amount_cents": -10000},
            "Banco Inter",
            ctx,
        )
        self.assertEqual(c_poup["target_type"], "investment_deposit")
        self.assertEqual(c_poup["target_name"], "Poupança")

        # "CDB POS DI LIQ. BANCO INTER S A" must match "CDB DE LIQUIDEZ DIARIA" (not CDB MAIS LIMITE DE CREDITO and not a new duplicate)
        c_cdb_resgate = classify_row(
            {"effective_date": "2026-12-12", "description": 'Resgate: "CDB POS DI LIQ. BANCO INTER S A"', "amount_cents": 5939},
            "Banco Inter",
            ctx,
        )
        self.assertEqual(c_cdb_resgate["target_type"], "investment_withdraw")
        self.assertEqual(c_cdb_resgate["target_name"], "CDB DE LIQUIDEZ DIARIA")

        c_cdb_aplic = classify_row(
            {"effective_date": "2026-12-15", "description": "Aplicacao CDB POS LIQUIDEZ LIQ. BANCO INTER SA", "amount_cents": -25000},
            "Banco Inter",
            ctx,
        )
        self.assertEqual(c_cdb_aplic["target_type"], "investment_deposit")
        self.assertEqual(c_cdb_aplic["target_name"], "CDB DE LIQUIDEZ DIARIA")

    def test_inter_invoice_extracts_card_last4_and_signs(self) -> None:
        pages = [
            "Banco Inter\nFatura Cartão Mastercard\nCARTÃO 5491****4821\nDespesas da fatura\n"
            "10 de dez. 2026\nUBER *TRIP\nR$ 32,50\n"
            "12 de dez. 2026\nESTORNO LOJA\n+ R$ 15,00\n"
            "Total cartão **** 4821\n"
        ]
        rows = smart._parse_inter_invoice_pdf(pages)
        self.assertEqual(len(rows), 2)
        self.assertEqual(rows[0]["payment_method"], "Cartão - 4821")
        self.assertEqual(rows[0]["amount_cents"], -3250)
        self.assertEqual(rows[1]["payment_method"], "Cartão - 4821")
        self.assertEqual(rows[1]["amount_cents"], 1500)

    def test_tabular_invoice_extracts_card_last4_and_explicit_plus(self) -> None:
        grid = [
            ["Fatura Cartão Final 9012"],
            ["Data", "Estabelecimento", "Valor"],
            ["15/12/2026", "POSTO SHELL", "120,00"],
            ["16/12/2026", "BONUS CASHBACK", "+25,00"],
        ]
        rows = smart._parse_tabular_rows(grid, is_invoice=True)
        self.assertEqual(len(rows), 2)
        self.assertEqual(rows[0]["payment_method"], "Cartão - 9012")
        self.assertEqual(rows[0]["amount_cents"], -12000)
        self.assertEqual(rows[1]["payment_method"], "Cartão - 9012")
        self.assertEqual(rows[1]["amount_cents"], 2500)

    def test_self_transfer_pairs_both_sides_as_transfer(self) -> None:
        items = [
            {
                "id": "out-1",
                "file_name": "itau.ofx",
                "bank": "Itaú",
                "effective_date": "2026-11-28",
                "month": "2026-11",
                "description": "PIX ENVIADO MARIA SILVA SANTOS",
                "payment_method": "Itaú",
                "amount_cents": "-45105",
                "merchant_key": "maria silva santos",
                "target_type": "expense",
                "target_name": "Maria Silva Santos",
                "category": "Unexpected",
                "account_id": "acc-itau",
                "confidence": "low",
                "reason": "Despesa não reconhecida",
            },
            {
                "id": "in-1",
                "file_name": "inter.pdf",
                "bank": "Inter",
                "effective_date": "2026-11-28",
                "month": "2026-11",
                "description": 'Maria Silva Santos - Pix recebido: "Cp :60701190-MARIA SILVA SANTOS"',
                "payment_method": "Inter",
                "amount_cents": "45105",
                "merchant_key": "maria silva santos",
                "target_type": "income",
                "target_name": "Maria Silva Santos",
                "category": "",
                "account_id": "acc-inter",
                "confidence": "medium",
                "reason": "Entrada / Pix recebido",
            },
        ]
        smart._pair_self_transfers(items)
        self.assertEqual(items[0]["target_type"], "transfer")
        self.assertEqual(items[1]["target_type"], "transfer")

    def test_invoice_purchases_follow_same_expense_rules_as_statement(self) -> None:
        ctx = {
            "accounts": [{"id": "acc-inter", "name": "Inter"}],
            "expenses": [
                {"id": "e1", "name": "Google IA Pro", "category": "Essential", "kind": "predictable", "amount_cents": 2400},
            ],
            "incomes": [],
            "investments": [],
            "learned_rules": [],
        }
        # Registered recurring expense paid on credit card matches the recurring expense directly
        cls_rec = smart.classify_row(
            {"effective_date": "2026-12-10", "description": "DL*GOOGLE GoogleSAO PAULOBR", "amount_cents": -2399, "payment_method": "Cartão - 4821"},
            "Inter",
            ctx,
        )
        self.assertEqual(cls_rec["target_type"], "expense")
        self.assertEqual(cls_rec["target_name"], "Google IA Pro")
        self.assertEqual(cls_rec["category"], "Essential")

        # Unrecognized credit card purchase falls into Unexpected (Imprevisíveis) with its real merchant name
        cls_unexp = smart.classify_row(
            {"effective_date": "2026-12-10", "description": "UBER *TRIP", "amount_cents": -3250, "payment_method": "Cartão - 4821"},
            "Inter",
            ctx,
        )
        self.assertEqual(cls_unexp["target_type"], "expense")
        self.assertEqual(cls_unexp["category"], "Unexpected")
        self.assertNotIn("Fatura do cartão", cls_unexp["target_name"])

        # When NO itemized invoice is imported for Itaú 12/2026, checking-account card payment becomes expense
        items = [
            {
                "id": "cp-itau",
                "bank": "Itaú",
                "effective_date": "2026-12-15",
                "month": "2026-12",
                "description": "PAGAMENTO FATURA CARTAO ITAU FINAL 9012",
                "payment_method": "Itaú",
                "amount_cents": "-38503",
                "target_type": "card_payment",
                "target_name": "Pagamento Fatura",
                "category": "",
                "reason": "Pagamento de fatura de cartão",
            },
            {
                "id": "cp-inter-credit",
                "bank": "Inter",
                "effective_date": "2026-12-10",
                "month": "2026-12",
                "description": "Pagamento Fatura - MARIA SILVA",
                "payment_method": "Cartão - 4821",
                "amount_cents": "166295",
                "target_type": "card_payment",
                "target_name": "Pagamento Fatura",
                "category": "",
                "reason": "Pagamento de fatura de cartão",
            },
        ]
        smart._reconcile_card_payments(items)
        self.assertEqual(items[0]["target_type"], "expense")
        self.assertEqual(items[0]["category"], "Unexpected")
        self.assertEqual(items[1]["target_type"], "card_payment")

    def test_bcb_canonical_bank_names_compe_and_ispb(self) -> None:
        cases = [
            ("Itaú Unibanco S.A. - Período das contas", "Itaú"),
            ("ITAU UNIBANCO HOLDING S.A.", "Itaú"),
            ("Banco Inter S.A. - Extrato", "Inter"),
            ("Caixa Econômica Federal S.A.", "Caixa"),
            ("Nu Pagamentos S.A. - Instituição de Pagamento", "Nubank"),
            ("Banco Santander (Brasil) S.A.", "Santander"),
            ("Banco Bradesco S.A.", "Bradesco"),
            ("Banco do Brasil S.A.", "Banco do Brasil"),
            ("Banco C6 S.A.", "C6 Bank"),
            ("Banco BTG Pactual S.A.", "BTG Pactual"),
            ("PagSeguro Internet Instituição de Pagamento S.A.", "PagBank"),
            ("Gerencianet S.A.", "Efí"),
            ("Banco Cooperativo Sicredi S.A.", "Sicredi"),
            ("Banco Cooperativo Sicoob S.A.", "Sicoob"),
            # COMPE 3-digit and OFX 4-digit zero-padded
            ("341", "Itaú"),
            ("0341", "Itaú"),
            ("077", "Inter"),
            ("0077", "Inter"),
            ("104", "Caixa"),
            ("260", "Nubank"),
            ("001", "Banco do Brasil"),
            ("237", "Bradesco"),
            ("033", "Santander"),
            ("336", "C6 Bank"),
            # ISPB 8-digit
            ("60701190", "Itaú"),
            ("00416968", "Inter"),
            ("00360305", "Caixa"),
            ("18236120", "Nubank"),
        ]
        for raw, expected in cases:
            self.assertEqual(smart.canonical_bank_name(raw), expected, f"Failed for {raw!r}")

    def test_detect_bank_ofx_headers_and_no_false_positives(self) -> None:
        ofx_itau = "<OFX><SIGNONMSGSRSV1><SONRS><FI><ORG>BANCO ITAU S.A.</ORG><FID>341</FID></FI></SONRS></SIGNONMSGSRSV1><BANKID>0341</BANKID></OFX>"
        self.assertEqual(smart.detect_bank(ofx_itau, "extrato.ofx"), "Itaú")

        ofx_nubank = "<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><BANKACCTFROM><BANKID>0260</BANKID></BANKACCTFROM></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>"
        self.assertEqual(smart.detect_bank(ofx_nubank, "movimentacoes.ofx"), "Nubank")

        pdf_ispb = "Extrato Mensal\nISPB: 00360305\nMovimentação da conta"
        self.assertEqual(smart.detect_bank(pdf_ispb, "extrato.pdf"), "Caixa")

        # Must not false-match "inter" inside "internacional" or "xp" inside "export"
        self.assertEqual(smart.detect_bank("Compra internacional em exportacao", "fatura.csv"), "")

    def test_ofx_cp1252_and_credit_card_statement(self) -> None:
        ofx_cp1252 = (
            "<OFX><CREDITCARDMSGSRSV1><CCSTMTTRNRS><CCSTMTRS>"
            "<CCACCTFROM><ACCTID>4532000012349876</ACCTID></CCACCTFROM>"
            "<STMTTRN><DTPOSTED>20261215</DTPOSTED><TRNAMT>-89.90</TRNAMT>"
            "<MEMO>FARMÁCIA SÃO JOÃO</MEMO></STMTTRN>"
            "</CCSTMTRS></CCSTMTTRNRS></CREDITCARDMSGSRSV1></OFX>"
        ).encode("cp1252")
        rows = smart._parse_ofx_bytes(ofx_cp1252)
        self.assertEqual(len(rows), 1)
        self.assertEqual(rows[0]["description"], "FARMÁCIA SÃO JOÃO")
        self.assertEqual(rows[0]["amount_cents"], -8990)
        self.assertEqual(rows[0]["payment_method"], "Cartão - 9876")

    def test_nubank_csv_credit_card_and_split_credit_debit_columns(self) -> None:
        # Nubank credit card CSV (auto-detected as invoice even without "fatura" in filename)
        nu_grid = [
            ["date", "category", "title", "amount"],
            ["2026-12-10", "transporte", "Uber *Trip", "24.50"],
            ["2026-12-12", "pagamento", "Pagamento recebido", "-500.00"],
        ]
        nu_rows = smart._parse_tabular_rows(nu_grid)
        self.assertEqual(len(nu_rows), 2)
        self.assertEqual(nu_rows[0]["amount_cents"], -2450)
        self.assertEqual(nu_rows[0]["payment_method"], "Cartão")
        self.assertEqual(nu_rows[1]["amount_cents"], 50000)

        # Bradesco / Caixa split Crédito / Débito columns
        split_grid = [
            ["Data", "Histórico", "Crédito", "Débito"],
            ["05/12/2026", "PIX RECEBIDO EMPRESA", "1.500,00", ""],
            ["06/12/2026", "TARIFA PACOTE DE SERVICOS", "", "29,90"],
        ]
        split_rows = smart._parse_tabular_rows(split_grid)
        self.assertEqual(len(split_rows), 2)
        self.assertEqual(split_rows[0]["amount_cents"], 150000)
        self.assertEqual(split_rows[1]["amount_cents"], -2990)

        # Nubank Pix CSV merchant cleanup
        self.assertEqual(
            smart.extract_merchant_display(
                "Transferência enviada pelo Pix - PADARIA CENTRAL - •••.123.456-•• - BANCO ITAU (0341) Agência: 1"
            ),
            "PADARIA CENTRAL",
        )

    def test_semantic_expense_rules_lazer_and_priority(self) -> None:
        ctx = {
            "holder_name": "Maria Silva Santos",
            "accounts": [{"id": "acc-itau", "name": "Itaú"}],
            "expenses": [
                {"id": "e1", "name": "Lazer", "category": "Optional", "kind": "predictable", "amount_cents": 25000},
                {"id": "e2", "name": "Spotify", "category": "Optional", "kind": "predictable", "amount_cents": 2190},
            ],
            "incomes": [],
            "investments": [],
            "learned_rules": [],
        }
        # Dining/delivery falls back to Lazer when no separate Alimentação/Restaurante expense exists
        c_ifood = classify_row(
            {"effective_date": "2026-12-10", "description": "IFOOD *PIZZARIA BELLA", "amount_cents": -6500},
            "Itaú",
            ctx,
        )
        self.assertEqual(c_ifood["target_name"], "Lazer")
        self.assertEqual(c_ifood["category"], "Optional")

        # Cinema / games / açaí map directly to Lazer
        for desc in ("CINEMARK SHOPPING", "STEAM GAMES", "ACAI NO COPO", "BAR DO ZE"):
            res = classify_row(
                {"effective_date": "2026-12-12", "description": desc, "amount_cents": -4200},
                "Itaú",
                ctx,
            )
            self.assertEqual(res["target_name"], "Lazer", desc)

        # Direct registered expense name (Spotify) takes precedence over generic Lazer bucket
        c_spot = classify_row(
            {"effective_date": "2026-12-15", "description": "SPOTIFY BRASIL", "amount_cents": -2190},
            "Itaú",
            ctx,
        )
        self.assertEqual(c_spot["target_name"], "Spotify")
        self.assertEqual(c_spot["confidence"], "high")

        # Short token "bar" must NOT false-match city/person names like "Barbacena"
        c_city = classify_row(
            {"effective_date": "2026-12-16", "description": "COMERCIO BARBACENA LTDA", "amount_cents": -5000},
            "Itaú",
            ctx,
        )
        self.assertEqual(c_city["category"], "Unexpected")

        # If user has NO Lazer expense registered, do not invent one — fall back to Imprevisíveis
        ctx_no_lazer = {**ctx, "expenses": []}
        c_no_lazer = classify_row(
            {"effective_date": "2026-12-12", "description": "CINEMARK SHOPPING", "amount_cents": -4200},
            "Itaú",
            ctx_no_lazer,
        )
        self.assertEqual(c_no_lazer["category"], "Unexpected")

        # Lanches/fast-food map to Lazer when no dedicated Alimentação/Restaurante expense exists
        c_lanche = classify_row(
            {"effective_date": "2026-12-14", "description": "LANCHE NIGHTS", "amount_cents": -3800},
            "Itaú",
            ctx,
        )
        self.assertEqual(c_lanche["target_name"], "Lazer")
        self.assertEqual(c_lanche["category"], "Optional")

        # Gym/fitness (e.g., MP *Academia Movimento) must NEVER fall back to Lazer;
        # it goes to Imprevisíveis unless the user has an Academia/fitness expense registered.
        c_gym_unreg = classify_row(
            {"effective_date": "2026-12-15", "description": "MP *Academia Movimento", "amount_cents": -8990},
            "Itaú",
            ctx,
        )
        self.assertEqual(c_gym_unreg["category"], "Unexpected")
        self.assertNotEqual(c_gym_unreg["target_name"], "Lazer")

        ctx_with_gym = {
            **ctx,
            "expenses": [
                *ctx["expenses"],
                {"id": "e3", "name": "Academia", "category": "Optional", "kind": "predictable", "amount_cents": 8990},
            ],
        }
        c_gym_reg = classify_row(
            {"effective_date": "2026-12-15", "description": "MP *Academia Movimento", "amount_cents": -8990},
            "Itaú",
            ctx_with_gym,
        )
        self.assertEqual(c_gym_reg["target_name"], "Academia")
        self.assertEqual(c_gym_reg["category"], "Optional")

    def test_generic_pdf_full_text_statement_vs_invoice_detection(self) -> None:
        # Extrato bancário que cita "pagamento de fatura" no meio não deve ser confundido com fatura
        statement_pages = [
            "EXTRATO DE CONTA CORRENTE\nPeríodo 01/12/2026 a 28/12/2026\n"
            + ("Linha informativa " * 100)
            + "\n11/12/2026 PAGAMENTO DE PIX QR CODE PAY2ALL -24,90\n"
            + "15/12/2026 PAGAMENTO DE FATURA CARTAO -500,00\n"
        ]
        stmt_rows = smart._parse_generic_pdf(statement_pages)
        self.assertEqual(len(stmt_rows), 2)
        self.assertEqual(stmt_rows[0]["amount_cents"], -2490)
        self.assertEqual(stmt_rows[1]["amount_cents"], -50000)

        # Fatura de cartão cuja menção a "Total da fatura" aparece após 1500 caracteres deve ser detectada como fatura
        invoice_pages = [
            "BANCO EXEMPLO 2026\n"
            + ("Resumo geral " * 140)
            + "\nTotal da fatura R$ 121,00\n"
            + "20/12/2026 PIZZARIA CENTRAL CENTROBR 121,00\n"
        ]
        inv_rows = smart._parse_generic_pdf(invoice_pages)
        self.assertEqual(len(inv_rows), 1)
        self.assertEqual(inv_rows[0]["amount_cents"], -12100)

    def test_learned_rules_respect_sign_exact_priority_and_installments(self) -> None:
        ctx = {
            "accounts": [
                {"id": "acc-itau", "name": "Itaú", "institution": "Itaú"},
                {"id": "acc-nu", "name": "Nubank", "institution": "Nubank"},
            ],
            "expenses": [],
            "incomes": [],
            "investments": [],
            "learned_rules": [
                {
                    "pattern": "mercado",
                    "target_type": "expense",
                    "target_name": "Supermercado",
                    "category": "Essential",
                    "account_id": "acc-itau",
                },
                {
                    "pattern": "mercado livre",
                    "target_type": "expense",
                    "target_name": "Compras Online",
                    "category": "Optional",
                    "account_id": "acc-itau",
                },
                {
                    "pattern": "joana costa",
                    "target_type": "expense",
                    "target_name": "Aula Particular",
                    "category": "Strategic",
                    "account_id": "acc-itau",
                },
            ],
        }
        # Exact rule "mercado livre" must win over shorter "mercado" and use Nubank account from statement
        c_ml = classify_row(
            {"effective_date": "2026-12-05", "description": "MERCADO LIVRE (Parcela 02 de 06)", "amount_cents": -14990},
            "Nubank",
            ctx,
        )
        self.assertEqual(c_ml["target_name"], "Compras Online")
        self.assertEqual(c_ml["account_id"], "acc-nu")
        self.assertEqual(c_ml["merchant_key"], "mercado livre")

        # Sign mismatch: positive inflow from "Joana Costa" must NOT be classified as expense by negative rule
        c_in = classify_row(
            {"effective_date": "2026-12-08", "description": "Pix recebido - Joana Costa", "amount_cents": 35000},
            "Nubank",
            ctx,
        )
        self.assertEqual(c_in["target_type"], "income")

    def test_no_false_positives_card_payments_fuel_supermarket_and_short_names(self) -> None:
        ctx = {
            "accounts": [{"id": "acc-itau", "name": "Itaú", "institution": "Itaú"}],
            "expenses": [
                {"id": "e1", "name": "Luz", "category": "Essential", "amount_cents": 18000},
                {"id": "e2", "name": "Supermercado", "category": "Essential", "amount_cents": 90000},
            ],
            "incomes": [],
            "investments": [],
            "learned_rules": [],
        }
        # "Pagamento recebido" on checking account must be Income, never swallowed as card_payment
        c_inc = classify_row(
            {"effective_date": "2026-12-04", "description": "Pagamento recebido - Consultoria Alfa", "amount_cents": 120000},
            "Itaú",
            ctx,
        )
        self.assertEqual(c_inc["target_type"], "income")

        # "Imposto" must NOT match "posto" (Combustível)
        c_tax = classify_row(
            {"effective_date": "2026-12-06", "description": "PAGAMENTO IMPOSTO MUNICIPAL", "amount_cents": -42000},
            "Itaú",
            ctx,
        )
        self.assertEqual(c_tax["category"], "Unexpected")
        self.assertNotEqual(c_tax["target_name"], "Combustível")

        # Posto without registered Combustível expense must NOT invent Essential category
        c_fuel_unreg = classify_row(
            {"effective_date": "2026-12-07", "description": "AUTO POSTO ESTRELA", "amount_cents": -15000},
            "Itaú",
            ctx,
        )
        self.assertEqual(c_fuel_unreg["category"], "Unexpected")
        self.assertEqual(c_fuel_unreg["confidence"], "medium")

        # "Mercado Livre" must NOT be classified as Supermercado
        c_ml = classify_row(
            {"effective_date": "2026-12-08", "description": "COMPRA MERCADO LIVRE", "amount_cents": -8990},
            "Itaú",
            ctx,
        )
        self.assertEqual(c_ml["category"], "Unexpected")

        # Short registered expense "Luz" must NOT match "Andaluza"
        c_short = classify_row(
            {"effective_date": "2026-12-09", "description": "CASA ANDALUZA LTDA", "amount_cents": -6400},
            "Itaú",
            ctx,
        )
        self.assertEqual(c_short["category"], "Unexpected")

        # Withdrawal "RESG APLIC AUT MAIS" must be investment_withdraw, never investment_deposit
        c_resg = classify_row(
            {"effective_date": "2026-12-10", "description": "RESG APLIC AUT MAIS", "amount_cents": 50000},
            "Itaú",
            ctx,
        )
        self.assertEqual(c_resg["target_type"], "investment_withdraw")

    def test_invoice_signs_cross_bank_card_reconcile_and_third_party_pix_not_paired(self) -> None:
        # Invoice rows containing "credito" or "pagamento" in merchant name stay negative (expenses)
        inv_grid = [
            ["Data", "Estabelecimento", "Valor (US$)", "Valor (R$)"],
            ["10/12/2026", "COMPRA CREDITO LOJA ALFA", "0,00", "125,00"],
            ["11/12/2026", "PAGAMENTO UBER VIAGEM", "0,00", "32,50"],
            ["12/12/2026", "PAGAMENTO RECEBIDO", "0,00", "500,00"],
        ]
        rows = smart._parse_tabular_rows(inv_grid, is_invoice=True)
        self.assertEqual(len(rows), 3)
        self.assertEqual(rows[0]["amount_cents"], -12500)
        self.assertEqual(rows[1]["amount_cents"], -3250)
        self.assertEqual(rows[2]["amount_cents"], 50000)

        # Paying a Nubank invoice from an Itaú checking account must NOT double-count when
        # itemized Nubank invoice purchases are present in the same batch.
        items = [
            {
                "id": "nu-1",
                "bank": "Nubank",
                "effective_date": "2026-12-05",
                "month": "2026-12",
                "description": "SUPERMERCADO AURORA",
                "payment_method": "Cartão - 1122",
                "amount_cents": "-25000",
                "target_type": "expense",
                "target_name": "Supermercado",
                "category": "Essential",
                "confidence": "high",
                "reason": "Cadastrada",
            },
            {
                "id": "itau-pay-nu",
                "bank": "Itaú",
                "effective_date": "2026-12-15",
                "month": "2026-12",
                "description": "PAGAMENTO FATURA NUBANK",
                "payment_method": "Itaú",
                "amount_cents": "-25000",
                "target_type": "card_payment",
                "target_name": "Fatura Nubank",
                "category": "",
                "confidence": "high",
                "reason": "Pagamento de fatura de cartão",
            },
        ]
        smart._reconcile_card_payments(items)
        self.assertEqual(items[1]["target_type"], "card_payment")
        self.assertIn("detalhados", items[1]["reason"])

        # Unrelated third-party Pix outflow and inflow of same value across banks must NOT pair as self-transfer
        pix_items = [
            {
                "id": "p-out",
                "bank": "Itaú",
                "effective_date": "2026-12-10",
                "month": "2026-12",
                "description": "PIX ENVIADO PADARIA AURORA",
                "merchant_key": "padaria aurora",
                "amount_cents": "-10000",
                "target_type": "expense",
                "target_name": "Padaria Aurora",
                "confidence": "low",
                "reason": "Despesa não reconhecida",
            },
            {
                "id": "p-in",
                "bank": "Nubank",
                "effective_date": "2026-12-11",
                "month": "2026-12",
                "description": "PIX RECEBIDO CLINICA HORIZONTE",
                "merchant_key": "clinica horizonte",
                "amount_cents": "10000",
                "target_type": "income",
                "target_name": "Clinica Horizonte",
                "confidence": "medium",
                "reason": "Entrada",
            },
        ]
        smart._pair_self_transfers(pix_items)
        self.assertEqual(pix_items[0]["target_type"], "expense")
        self.assertEqual(pix_items[1]["target_type"], "income")

    def test_refund_pairing_and_cross_channel_dedup(self) -> None:
        import tempfile
        from pathlib import Path

        with tempfile.TemporaryDirectory() as tmp:
            # Same bank (Inter), same date, same amount (-50,00): one in checking CSV, one in card CSV -> both kept!
            acc_csv = Path(tmp) / "extrato_inter.csv"
            acc_csv.write_text(
                "Extrato Conta Corrente\nData;Descrição;Valor\n2026-12-10;Pix enviado Loja Sol;-50,00\n"
                "2026-12-12;Estorno Loja Sol;50,00\n",
                encoding="utf-8-sig",
            )
            card_csv = Path(tmp) / "fatura_inter.csv"
            card_csv.write_text(
                "Fatura Cartão Final 4321\nData;Estabelecimento;Valor\n2026-12-10;Livraria Norte;50,00\n",
                encoding="utf-8",
            )
            res = smart.analyze_batch(
                {
                    "files": [
                        {"path": str(acc_csv), "name": "extrato_inter.csv"},
                        {"path": str(card_csv), "name": "fatura_inter.csv"},
                    ],
                    "context": {"accounts": [{"id": "acc-inter", "name": "Inter"}]},
                }
            )
            descs = [it["description"] for it in res["items"]]
            self.assertIn("Pix enviado Loja Sol", descs)
            self.assertIn("Livraria Norte", descs)
            refund_item = next(it for it in res["items"] if "Estorno" in it["description"])
            self.assertEqual(refund_item["confidence"], "medium")
            self.assertIn("compatível com débito", refund_item["reason"])

    def test_encodings_malformed_files_ofx_sgml_and_pdf_passwords(self) -> None:
        import tempfile
        from pathlib import Path

        # Pure Brazilian thousands without decimals
        self.assertEqual(smart.parse_brl_cents("1.500"), 150000)
        self.assertEqual(smart.parse_brl_cents("1.250.000"), 125000000)

        # Bank detection: 6-digit zero-padded COMPE + Will Bank ISPB + ignores Pix counterparty bank
        self.assertEqual(smart._resolve_compe_code("000341"), "Itaú")
        self.assertEqual(smart._resolve_compe_code("36272465"), "Will Bank")

        # OFX 1.x SGML without closing </STMTTRN> and HTML entities
        sgml_ofx = (
            b"<OFX><BANKMSGSRSV1><STMTRS><CURDEF>BRL"
            b"<BANKACCTFROM><BANKID>000341</BANKACCTFROM>"
            b"<STMTTRN><DTPOSTED>20261215<TRNAMT>-45.90<NAME>CAFE &amp; CIA<MEMO>CAFE &amp; CIA"
            b"</BANKTRANLIST></STMTRS></BANKMSGSRSV1></OFX>"
        )
        sgml_rows = smart._parse_ofx_bytes(sgml_ofx)
        self.assertEqual(len(sgml_rows), 1)
        self.assertEqual(sgml_rows[0]["description"], "CAFE & CIA")
        self.assertEqual(sgml_rows[0]["amount_cents"], -4590)

        # Foreign currency OFX must raise clear error
        usd_ofx = b"<OFX><CURDEF>USD<STMTTRN><DTPOSTED>20261215<TRNAMT>-10.00<MEMO>SHOP</STMTTRN></OFX>"
        with self.assertRaises(ValueError):
            smart._parse_ofx_bytes(usd_ofx)

        with tempfile.TemporaryDirectory() as tmp:
            # CP1252 CSV with semicolon delimiter and decimal commas
            cp_file = Path(tmp) / "extrato_cp1252.csv"
            cp_file.write_bytes(
                "Data;Descrição;Valor\n15/12/2026;Padaria Pão Quente;-18,50\n".encode("cp1252")
            )
            parsed_cp = smart.parse_document(str(cp_file), cp_file.name)
            self.assertEqual(parsed_cp["status"], "ok")
            self.assertEqual(parsed_cp["rows"][0]["description"], "Padaria Pão Quente")
            self.assertEqual(parsed_cp["rows"][0]["amount_cents"], -1850)

            # UTF-16 with BOM CSV
            u16_file = Path(tmp) / "extrato_utf16.csv"
            u16_file.write_bytes(
                "Data;Descrição;Valor\n16/12/2026;Mercado Central;-95,00\n".encode("utf-16")
            )
            parsed_u16 = smart.parse_document(str(u16_file), u16_file.name)
            self.assertEqual(parsed_u16["status"], "ok")
            self.assertEqual(parsed_u16["rows"][0]["amount_cents"], -9500)

            # Legacy binary .xls returns friendly PT-BR error
            xls_file = Path(tmp) / "planilha.xls"
            xls_file.write_bytes(b"\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1" + b"\x00" * 32)
            parsed_xls = smart.parse_document(str(xls_file), xls_file.name)
            self.assertEqual(parsed_xls["status"], "error")
            self.assertIn(".xlsx", parsed_xls["error"])

            # Unexpected columns return clear error (not silent ok with 0 rows)
            bad_csv = Path(tmp) / "colunas_estranhas.csv"
            bad_csv.write_text("Foo;Bar;Baz\n1;2;3\n", encoding="utf-8")
            parsed_bad = smart.parse_document(str(bad_csv), bad_csv.name)
            self.assertEqual(parsed_bad["status"], "error")
            self.assertIn("colunas", parsed_bad["error"].lower())

            # Password-protected PDF: missing password vs wrong password vs right password
            try:
                import pymupdf
            except ImportError:
                return
            enc_pdf = Path(tmp) / "fatura_protegida.pdf"
            doc = pymupdf.open()
            page = doc.new_page()
            page.insert_text((72, 72), "EXTRATO DE CONTA CORRENTE\n15/12/2026 MERCADO ALFA -42,00\n")
            doc.save(
                str(enc_pdf),
                encryption=pymupdf.PDF_ENCRYPT_AES_256,
                user_pw="segredo123",
                owner_pw="dono123",
            )
            doc.close()

            r_no_pw = smart.parse_document(str(enc_pdf), enc_pdf.name, password="")
            self.assertEqual(r_no_pw["status"], "password_required")
            self.assertIn("protegido", r_no_pw["error"].lower())

            r_wrong_pw = smart.parse_document(str(enc_pdf), enc_pdf.name, password="errada")
            self.assertEqual(r_wrong_pw["status"], "password_required")
            self.assertIn("incorreta", r_wrong_pw["error"].lower())

            r_ok_pw = smart.parse_document(str(enc_pdf), enc_pdf.name, password="segredo123")
            self.assertEqual(r_ok_pw["status"], "ok")
            self.assertEqual(len(r_ok_pw["rows"]), 1)
            self.assertEqual(r_ok_pw["rows"][0]["amount_cents"], -4200)

    def test_statement_with_invoice_payment_not_misclassified_as_card_and_dedups_across_formats(self) -> None:
        import tempfile
        from pathlib import Path

        with tempfile.TemporaryDirectory() as tmp:
            # Checking account CSV (Inter format) whose early rows mention "Pagamento de fatura"
            # MUST remain a bank statement (NOT a card invoice, NOT stamped "Cartão", inflows stay positive).
            stmt_csv = Path(tmp) / "extrato_inter_nov.csv"
            stmt_csv.write_text(
                "Extrato Conta Corrente\n"
                "Conta;123456-7\n"
                "Data Lançamento;Histórico;Descrição;Valor;Saldo\n"
                "10/11/2026;Pagamento de fatura;Fatura Cartão Inter;-450,00;1.550,00\n"
                "12/11/2026;Compra no débito;Mercado Horizonte;-13,99;1.536,01\n"
                "14/11/2026;Pix enviado;Ana Paula Exemplo;-500,00;1.036,01\n"
                "15/11/2026;Pix recebido;Cliente Beta;1.200,00;2.236,01\n",
                encoding="utf-8-sig",
            )
            parsed = smart.parse_document(str(stmt_csv), stmt_csv.name)
            self.assertEqual(parsed["status"], "ok")
            self.assertEqual(len(parsed["rows"]), 4)
            debit_row = next(r for r in parsed["rows"] if "Mercado Horizonte" in r["description"])
            self.assertEqual(debit_row["amount_cents"], -1399)
            self.assertNotIn("Cartão", debit_row.get("payment_method", ""))
            inflow_row = next(r for r in parsed["rows"] if "Cliente Beta" in r["description"])
            self.assertEqual(inflow_row["amount_cents"], 120000)

            # Second statement file for the same account/period (e.g. OFX or second CSV export)
            # with overlapping debit purchase and Pix: analyze_batch must deduplicate them into 1 item each.
            stmt_ofx = Path(tmp) / "extrato_inter_nov.ofx"
            stmt_ofx.write_text(
                "<OFX><BANKMSGSRSV1><STMTRS><CURDEF>BRL"
                "<BANKACCTFROM><BANKID>077</BANKID></BANKACCTFROM>"
                "<BANKTRANLIST>"
                "<STMTTRN><DTPOSTED>20261112<TRNAMT>-13.99"
                "<NAME>Compra no debito<MEMO>Mercado Horizonte</STMTTRN>"
                "<STMTTRN><DTPOSTED>20261114<TRNAMT>-500.00"
                "<NAME>Pix enviado<MEMO>Ana Paula Exemplo</STMTTRN>"
                "</BANKTRANLIST></STMTRS></BANKMSGSRSV1></OFX>",
                encoding="utf-8",
            )
            batch = smart.analyze_batch(
                {
                    "files": [
                        {"path": str(stmt_csv), "name": stmt_csv.name, "source_kind": "auto"},
                        {"path": str(stmt_ofx), "name": stmt_ofx.name, "source_kind": "auto"},
                    ],
                    "context": {"accounts": [{"id": "acc-inter", "name": "Inter"}]},
                }
            )
            debit_items = [it for it in batch["items"] if it["amount_cents"] == "-1399"]
            self.assertEqual(len(debit_items), 1)
            self.assertNotIn("Cartão", debit_items[0].get("payment_method", ""))
            pix_items = [it for it in batch["items"] if it["amount_cents"] == "-50000"]
            self.assertEqual(len(pix_items), 1)
            self.assertNotIn("Cartão", pix_items[0].get("payment_method", ""))

    def test_explicit_source_kind_override_statement_vs_invoice(self) -> None:
        import tempfile
        from pathlib import Path

        with tempfile.TemporaryDirectory() as tmp:
            # Ambiguous CSV with generic filename and positive numbers:
            # as "invoice" -> positive purchase becomes negative and gets payment_method="Cartão"
            # as "statement" -> positive value stays positive and does NOT get "Cartão"
            ambig_csv = Path(tmp) / "movimentos_novembro.csv"
            ambig_csv.write_text(
                "Data;Descrição;Valor\n"
                "12/11/2026;Padaria Central;45,50\n",
                encoding="utf-8",
            )
            as_invoice = smart.parse_document(str(ambig_csv), ambig_csv.name, source_kind="invoice")
            self.assertEqual(as_invoice["status"], "ok")
            self.assertEqual(as_invoice["rows"][0]["amount_cents"], -4550)
            self.assertEqual(as_invoice["rows"][0].get("payment_method"), "Cartão")

            as_stmt = smart.parse_document(str(ambig_csv), ambig_csv.name, source_kind="statement")
            self.assertEqual(as_stmt["status"], "ok")
            self.assertEqual(as_stmt["rows"][0]["amount_cents"], 4550)
            self.assertNotIn("Cartão", as_stmt["rows"][0].get("payment_method", ""))


if __name__ == "__main__":
    unittest.main()
