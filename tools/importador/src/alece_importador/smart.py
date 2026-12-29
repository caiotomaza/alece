"""Smart multi-format financial parser and classifier for ALECE."""

from __future__ import annotations

import csv
import hashlib
import html
import io
import re
import unicodedata
import zipfile
from collections import defaultdict
from datetime import date, datetime
from decimal import Decimal, InvalidOperation
from pathlib import Path
from typing import Any


MONTHS_PT = {
    "janeiro": 1,
    "jan": 1,
    "fevereiro": 2,
    "fev": 2,
    "marco": 3,
    "mar": 3,
    "abril": 4,
    "abr": 4,
    "maio": 5,
    "mai": 5,
    "junho": 6,
    "jun": 6,
    "julho": 7,
    "jul": 7,
    "agosto": 8,
    "ago": 8,
    "setembro": 9,
    "set": 9,
    "outubro": 10,
    "out": 10,
    "novembro": 11,
    "nov": 11,
    "dezembro": 12,
    "dez": 12,
}

FUEL_KEYWORDS = (
    "posto",
    "autoposto",
    "auto posto",
    "petroleo",
    "combustivel",
    "gasolina",
    "etanol",
    "diesel",
    "shell",
    "ipiranga",
    "petrobras",
    "br mania",
    "abastecimento",
    "lubrificante",
)

CONSORTIUM_KEYWORDS = (
    "consorcio",
    "yamaha",
    "honda",
    "concessionaria",
    "financiamento",
)

# Extensible semantic rule base linking common Brazilian merchants/segments to the
# user's registered recurring expenses (checked after learned_rules and direct name match).
SEMANTIC_EXPENSE_RULES = (
    {
        "id": "dining_delivery",
        "label": "Alimentação / lazer",
        "target_aliases": ("alimentacao", "restaurante", "delivery", "lanche", "refeicao", "comida"),
        "fallback_aliases": ("lazer", "entretenimento", "diversao", "saidas", "passeio"),
        "default_category": "Optional",
        "keywords": (
            "ifood",
            "rappi",
            "aiqfome",
            "ze delivery",
            "restaurante",
            "pizzaria",
            "pizza",
            "hamburgueria",
            "hamburger",
            "burger",
            "burguer",
            "burger king",
            "mcdonalds",
            "mc donalds",
            "bobs",
            "subway",
            "kfc",
            "popeyes",
            "outback",
            "madero",
            "coco bambu",
            "churrascaria",
            "espetinho",
            "espetaria",
            "lanchonete",
            "lanche",
            "pastelaria",
            "pastel",
            "sushi",
            "temakeria",
            "japa",
            "bistro",
            "cantina",
            "trattoria",
            "gastronomia",
            "petiscaria",
            "tapiocaria",
            "creperia",
            "esfiharia",
            "habibs",
            "giraffas",
            "spoleto",
            "china in box",
            "dominos",
        ),
    },
    {
        "id": "leisure",
        "label": "Lazer / entretenimento",
        "target_aliases": ("lazer", "entretenimento", "diversao", "saidas", "passeio", "hobbies", "hobby"),
        "fallback_aliases": (),
        "default_category": "Optional",
        "keywords": (
            "cinema",
            "cinemark",
            "kinoplex",
            "uci",
            "moviecom",
            "cinepolis",
            "cine",
            "ingresso",
            "ingressos",
            "sympla",
            "eventim",
            "ticketmaster",
            "bilheteria",
            "teatro",
            "show",
            "festival",
            "parque",
            "boliche",
            "kart",
            "bilhar",
            "sinuca",
            "clube",
            "resort",
            "pousada",
            "hotel",
            "airbnb",
            "booking",
            "motel",
            "passeio",
            "turismo",
            "excursao",
            "steam",
            "playstation",
            "psn",
            "xbox",
            "nintendo",
            "epic games",
            "riot games",
            "valorant",
            "nuuvem",
            "ubisoft",
            "ea sports",
            "blizzard",
            "twitch",
            "discord",
            "games",
            "game",
            "jogos",
            "netflix",
            "spotify",
            "prime video",
            "amazon prime",
            "disney",
            "hbo",
            "max",
            "globoplay",
            "paramount",
            "crunchyroll",
            "deezer",
            "apple tv",
            "youtube premium",
            "bar",
            "pub",
            "choperia",
            "cervejaria",
            "adega",
            "boteco",
            "lounge",
            "boate",
            "balada",
            "sorveteria",
            "sorvete",
            "gelateria",
            "gelato",
            "acai",
            "acaiteria",
            "cafeteria",
            "coffee",
            "starbucks",
            "doceria",
            "confeitaria",
            "bomboniere",
            "cacau show",
            "kopenhagen",
            "baccio di latte",
        ),
    },
    {
        "id": "supermarket",
        "label": "Supermercado / mercado",
        "target_aliases": ("mercado", "supermercado", "compras", "feira", "alimentacao"),
        "fallback_aliases": (),
        "default_category": "Essential",
        "keywords": (
            "supermercado",
            "mercado",
            "hipermercado",
            "atacadao",
            "atacarejo",
            "assai",
            "carrefour",
            "pao de acucar",
            "mix mateus",
            "supermercado mateus",
            "supermercado cometa",
            "mercadinhos sao luiz",
            "supermercado sao luiz",
            "frangolandia",
            "mercadinho",
            "hortifruti",
            "sacolao",
            "acougue",
            "frigorifico",
            "padaria",
            "panificadora",
            "minimercado",
        ),
    },
    {
        "id": "health_pharmacy",
        "label": "Saúde / farmácia",
        "target_aliases": ("saude", "farmacia", "remedio", "medicamento", "plano de saude", "medico", "dentista"),
        "fallback_aliases": (),
        "default_category": "Essential",
        "keywords": (
            "farmacia",
            "drogaria",
            "drogasil",
            "droga raia",
            "pague menos",
            "extrafarma",
            "ultrafarma",
            "panvel",
            "nissei",
            "unimed",
            "hapvida",
            "amil",
            "sulamerica",
            "bradesco saude",
            "clinica",
            "hospital",
            "laboratorio",
            "exame",
            "odontologia",
            "dentista",
            "psicolog",
            "fisioterap",
            "otica",
        ),
    },
    {
        "id": "transport",
        "label": "Transporte / mobilidade",
        "target_aliases": ("transporte", "uber", "mobilidade", "estacionamento", "pedagio"),
        "fallback_aliases": (),
        "default_category": "Essential",
        "keywords": (
            "uber",
            "99app",
            "99pop",
            "cabify",
            "indrive",
            "estacionamento",
            "estapar",
            "sem parar",
            "veloe",
            "conectcar",
            "pedagio",
            "rodoviaria",
            "clickbus",
            "latam",
            "azul linhas",
            "gol linhas",
        ),
    },
    {
        "id": "fitness",
        "label": "Academia / esporte",
        "target_aliases": ("academia", "esporte", "treino", "crossfit", "pilates", "natacao"),
        "fallback_aliases": (),
        "default_category": "Optional",
        "keywords": (
            "academia",
            "smartfit",
            "smart fit",
            "bluefit",
            "bodytech",
            "wellhub",
            "gympass",
            "totalpass",
            "crossfit",
            "pilates",
            "natacao",
            "personal trainer",
        ),
    },
    {
        "id": "personal_care",
        "label": "Barbearia / cuidados pessoais",
        "target_aliases": ("barbeiro", "barbearia", "cabelo", "salao", "estetica", "cuidados pessoais"),
        "fallback_aliases": (),
        "default_category": "Optional",
        "keywords": (
            "barbearia",
            "barber",
            "barbeiro",
            "salao de beleza",
            "cabeleireiro",
            "manicure",
            "estetica",
            "depilacao",
            "boticario",
            "natura",
            "sephora",
        ),
    },
    {
        "id": "utilities",
        "label": "Conta fixa / utilidade",
        "target_aliases": ("internet", "energia", "luz", "agua", "telefone", "celular", "condominio", "aluguel", "moradia", "contas"),
        "fallback_aliases": (),
        "default_category": "Essential",
        "keywords": (
            "enel",
            "equatorial",
            "neoenergia",
            "coelba",
            "celpe",
            "cemig",
            "copel",
            "cpfl",
            "cagece",
            "sabesp",
            "sanepar",
            "cedae",
            "compesa",
            "embasa",
            "vivo",
            "claro",
            "tim",
            "oi fibra",
            "brisanet",
            "mob telecom",
            "starlink",
            "condominio",
            "aluguel",
            "iptu",
            "ultragaz",
            "supergasbras",
        ),
    },
    {
        "id": "education",
        "label": "Educação / cursos",
        "target_aliases": ("educacao", "faculdade", "curso", "cursos", "estudos", "livros", "ingles"),
        "fallback_aliases": (),
        "default_category": "Strategic",
        "keywords": (
            "udemy",
            "alura",
            "coursera",
            "hotmart",
            "kiwify",
            "eduzz",
            "rocketseat",
            "duolingo",
            "cambly",
            "faculdade",
            "universidade",
            "unifor",
            "estacio",
            "anhanguera",
            "unopar",
            "livraria",
            "saraiva",
        ),
    },
)


def _matches_semantic_keyword(ndesc: str, desc_tokens: set[str], kw: str) -> bool:
    if " " in kw:
        return _match_word_phrase(ndesc, kw)
    if kw in desc_tokens:
        return True
    return _match_word_phrase(ndesc, kw)


def _matches_any_word_keyword(ndesc: str, keywords: tuple[str, ...]) -> bool:
    for kw in keywords:
        clean = kw.strip()
        if not clean:
            continue
        if _match_word_phrase(ndesc, clean):
            return True
    return False


def _find_expense_by_aliases(expenses: list[dict[str, Any]], aliases: tuple[str, ...]) -> dict[str, Any] | None:
    for alias in aliases:
        for exp in expenses:
            en = norm_text(exp.get("name", ""))
            if not en:
                continue
            if en == alias or alias in en.split() or (len(alias) >= 5 and alias in en):
                return exp
    return None

CARD_PAYMENT_KEYWORDS = (
    "fatura cartao",
    "fatura do cartao",
    "fatura itau",
    "fatura paga",
    "fatura nubank",
    "fatura inter",
    "fatura bradesco",
    "fatura santander",
    "fatura bb",
    "fatura caixa",
    "fatura c6",
    "fatura btg",
    "fatura xp",
    "fatura picpay",
    "fatura mercado pago",
    "fatura sicredi",
    "fatura sicoob",
    "pagamento fatura",
    "pagamento de fatura",
    "pagamento efetuado fatura",
    "pagamento minimo fatura",
    "pag fatura",
    "pgto fatura",
    "pagto cartao",
    "pgto cartao",
    "pagamento cartao",
    "pagamento de cartao",
    "itaucard",
    "debito automatico fatura",
)

# Phrases that only indicate a credit-card bill payment when seen inside a card invoice
# (never on a checking account statement where "Pagamento recebido" can be real income).
CARD_PAYMENT_INVOICE_ONLY_KEYWORDS = (
    "pagamento recebido",
    "pagamento debito automatico",
    "pagto debito automatico",
    "pagamento on line",
    "pagamento online",
    "pagamento com saldo",
)

INVEST_DEPOSIT_KEYWORDS = (
    "aplicacao cofrinhos",
    "aplicacao cofrinho",
    "aplicacao caixinha",
    "guardou dinheiro",
    "aplic automat",
    "aplicacao cdb",
    "aplicacao rdb",
    "aplicacao lci",
    "aplicacao lca",
    "aplicacao poupanca",
    "aplicacao fundo",
    "aplicacao:",
    "aplicacao ",
    "tesouro direto",
    "tesouro selic",
    "tesouro ipca",
    "tesouro prefixado",
    "cdb pos",
    "cdb liq",
    "cdb liquidez",
    "cdb de liquidez",
    "poupanca",
    "caixinha",
)

INVEST_WITHDRAW_KEYWORDS = (
    "resgate cofrinhos",
    "resgate cofrinho",
    "resgate caixinha",
    "resgatou dinheiro",
    "resgate cdb",
    "resgate poupanca",
    "resgate rdb",
    "resgate lci",
    "resgate lca",
    "resgate fundo",
    "resgate:",
    "resgate ",
    "cdb pos",
    "cdb liq",
    "cdb liquidez",
    "cdb de liquidez",
    "poupanca",
    "caixinha",
)

INVEST_YIELD_KEYWORDS = (
    "rend pago aplic",
    "rendimento",
    "rendimentos",
    "rendimento cdi",
    "rendimento poupanca",
    "juros sobre capital",
    "jcp",
    "dividendos",
    "proventos",
)

SALARY_KEYWORDS = (
    "salario",
    "credito salario",
    "pagto salario",
    "pgto salario",
    "folha pagamento",
    "remuneracao",
    "adiantamento salarial",
    "pro labore",
    "prolabore",
    "13 salario",
    "decimo terceiro",
)

IGNORE_NOISE_KEYWORDS = (
    "pix devolvido",
    "estorno",
    "saldo anterior",
    "valor da fatura anterior",
)

BANK_INSURANCE_FEE_KEYWORDS = (
    "seguro transacoes",
    "seguro cartao",
    "seguro conta",
    "seguro pix",
    "seguro prestamista",
    "seguro vida",
    "seguro residencial",
    "seguro bolsa",
    "tarifa bancaria",
    "tarifa pacote",
    "tarifa mensal",
    "tarifa manutencao",
    "tarifa manut",
    "cesta de servicos",
    "pacote de servicos",
    "anuidade",
    "iof",
    "encargos rotativo",
    "juros rotativo",
    "multa atraso",
    "juros de mora",
)

STOP_TOKENS = {
    "de",
    "da",
    "do",
    "das",
    "dos",
    "em",
    "no",
    "na",
    "ltda",
    "sa",
    "s",
    "a",
    "e",
    "me",
    "epp",
    "eireli",
    "pagamento",
    "pix",
    "enviado",
    "recebido",
    "boleto",
    "titulo",
    "qr",
    "code",
    "instituicao",
    "comercio",
    "servicos",
    "brasil",
    "intermediacao",
}

_BRL_LINE_RE = re.compile(r"^([+-]?\s*(?:R\$\s*)?[\d\.]+,\d{2})$")
_DATE_DMY_LINE_RE = re.compile(r"^(\d{2})/(\d{2})/(\d{4})(?:\s+(.*))?$")
_INTER_DAY_HEADER_RE = re.compile(
    r"^(\d{1,2})\s+de\s+([A-Za-zçÇ]+)\.?\s+de\s+(\d{4})\b", re.IGNORECASE
)
_INTER_INVOICE_DATE_RE = re.compile(
    r"^(\d{1,2})\s+de\s+([A-Za-zçÇ]+)\.?\s+(\d{4})$", re.IGNORECASE
)


def norm_text(value: str) -> str:
    text = unicodedata.normalize("NFKD", value or "")
    text = "".join(ch for ch in text if not unicodedata.combining(ch))
    text = text.lower()
    text = re.sub(r"[^a-z0-9\s]", " ", text)
    return re.sub(r"\s+", " ", text).strip()


def extract_merchant_display(description: str) -> str:
    s = (description or "").strip()
    s = s.replace('"', "").strip()
    prefixes = [
        r"^transfer[eê]ncia\s+enviada\s+pelo\s+pix\s*[-:]\s*",
        r"^transfer[eê]ncia\s+recebida\s+pelo\s+pix\s*[-:]\s*",
        r"^transfer[eê]ncia\s+recebida\s*[-:]\s*",
        r"^transfer[eê]ncia\s+enviada\s*[-:]\s*",
        r"^pix\s+enviado\s*[-:]\s*",
        r"^pix\s+recebido\s*[-:]\s*",
        r"^pix\s+devolvido\s*[-:]\s*",
        r"^pix\s+transf(?:er[eê]ncia)?\s*[-:]?\s*",
        r"^ted\s+(?:enviada|recebida)\s*[-:]\s*",
        r"^doc\s+(?:enviado|recebido)\s*[-:]\s*",
        r"^pagamento\s+de\s+t[ií]tulo\s*[-:]\s*",
        r"^pagamento\s+efetuado\s*[-:]\s*",
        r"^pagamento\s+de\s+boleto\s+efetuado\s*[-:]\s*",
        r"^compra\s+no\s+d[eé]bito\s*[-:]\s*",
        r"^compra\s+no\s+cr[eé]dito\s*[-:]\s*",
        r"^compra\s+com\s+cart[aã]o\s*[-:]\s*",
        r"^compra\s+cart[aã]o\s*[-:]?\s*",
        r"^d[eé]bito\s+cart[aã]o\s*[-:]?\s*",
        r"^resgate\s*:\s*",
        r"^aplica[cç][aã]o\s*:\s*",
        r"^pagamento\s+de\s+pix\s+qr\s+code\s+",
        r"^pagamento\s+de\s+boleto\s+",
        r"^pag(?:to|amento)?\s+boleto\s+",
        r"^pgto\s+boleto\s+",
        r"^pagamento\s+de\s+fatura\s+",
        r"^d[eé]bito\s+autom[aá]tico\s+",
        r"^pix\s+enviado\s+",
        r"^pix\s+recebido\s+",
        r"^pix\s+devolvido\s+",
        r"^sal[aá]rio\s+",
        r"^sa[ií]da\s+",
        r"^resgate\s+",
        r"^rendimentos\s+",
        r"^no\s+estabelecimento\s+",
    ]
    for pat in prefixes:
        s = re.sub(pat, "", s, flags=re.IGNORECASE).strip()
    # Nubank Pix CSV appends " - •••.123.456-•• - BANCO ... (0341) Agência: ..."
    s = re.sub(r"\s*-\s*(?:[•*]{3}\.\d{3}\.\d{3}-[•*]{2}|\d{2}\.\d{3}\.\d{3}/\d{4}-\d{2})(?=\s|$).*$", "", s).strip()
    s = re.sub(r"^cp\s*:\s*\d+\s*-\s*", "", s, flags=re.IGNORECASE).strip()
    s = re.sub(r"^\d{2}\.\d{3}\.\d{3}\s+", "", s).strip()
    s = re.sub(r"\s+", " ", s).strip(" -:")
    return s or description.strip()


_INSTALLMENT_SUFFIX_RE = re.compile(
    r"(?:\s*[\(\[]?\s*(?:parcela|parc\.?)\s*\d{1,2}\s*(?:de|/)\s*\d{1,2}\s*[\)\]]?|\s*[\(\[]?\s*\b\d{1,2}/\d{1,2}\b\s*[\)\]]?)\s*$",
    re.IGNORECASE,
)


def extract_merchant_key(description: str) -> str:
    display = extract_merchant_display(description)
    cleaned = _INSTALLMENT_SUFFIX_RE.sub("", display).strip(" -:")
    return norm_text(cleaned or display)


def tokens(value: str) -> set[str]:
    return {t for t in norm_text(value).split() if len(t) >= 3 and t not in STOP_TOKENS}


def parse_brl_cents(raw: str) -> int | None:
    s = (raw or "").strip()
    if not s:
        return None
    negative = False
    if s.startswith("(") and s.endswith(")"):
        negative = True
        s = s[1:-1].strip()
    s = s.replace("\u00a0", "").replace(" ", "")
    if s.startswith("-"):
        negative = True
        s = s[1:]
    elif s.startswith("+"):
        s = s[1:]
    s = s.replace("R$", "").replace("r$", "")
    if s.startswith("-"):
        negative = True
        s = s[1:]
    elif s.startswith("+"):
        s = s[1:]
    if not s:
        return None
    if "," in s and "." in s:
        if s.rfind(",") > s.rfind("."):
            s = s.replace(".", "").replace(",", ".")
        else:
            s = s.replace(",", "")
    elif "," in s:
        s = s.replace(",", ".")
    elif "." in s:
        # Pure Brazilian thousands separator without decimals (e.g. "1.500" or "1.250.000")
        if re.fullmatch(r"\d{1,3}(?:\.\d{3})+", s):
            s = s.replace(".", "")
    try:
        dec = Decimal(s)
    except InvalidOperation:
        return None
    cents = int((dec * 100).to_integral_value())
    return -cents if negative else cents


# Official BCB (Banco Central do Brasil) COMPE 3-digit codes -> short consumer bank names.
BCB_COMPE_TO_BANK: dict[str, str] = {
    "001": "Banco do Brasil",
    "003": "Banco da Amazônia",
    "004": "Banco do Nordeste",
    "021": "Banestes",
    "033": "Santander",
    "036": "Bradesco",
    "037": "Banpará",
    "041": "Banrisul",
    "047": "Banese",
    "063": "Bradesco",
    "069": "Crefisa",
    "070": "BRB",
    "077": "Inter",
    "079": "PicPay",
    "085": "Ailos",
    "104": "Caixa",
    "121": "Agibank",
    "133": "Cresol",
    "136": "Unicred",
    "197": "Stone",
    "208": "BTG Pactual",
    "212": "Original",
    "218": "BS2",
    "237": "Bradesco",
    "260": "Nubank",
    "280": "Will Bank",
    "290": "PagBank",
    "318": "BMG",
    "323": "Mercado Pago",
    "335": "Digio",
    "336": "C6 Bank",
    "341": "Itaú",
    "348": "XP",
    "353": "Santander",
    "364": "Efí",
    "380": "PicPay",
    "389": "Mercantil",
    "396": "MagaluPay",
    "403": "Cora",
    "413": "BV",
    "422": "Safra",
    "461": "Asaas",
    "536": "Neon",
    "542": "InfinitePay",
    "620": "Revolut",
    "623": "Banco Pan",
    "637": "Sofisa",
    "655": "BV",
    "665": "Stark Bank",
    "707": "Daycoval",
    "745": "Citibank",
    "748": "Sicredi",
    "756": "Sicoob",
    "769": "99Pay",
}

# Official BCB ISPB 8-digit codes -> short consumer bank names.
BCB_ISPB_TO_BANK: dict[str, str] = {
    "00000000": "Banco do Brasil",
    "04902979": "Banco da Amazônia",
    "07237373": "Banco do Nordeste",
    "28127603": "Banestes",
    "90400888": "Santander",
    "04913711": "Banpará",
    "92702067": "Banrisul",
    "13009717": "Banese",
    "61033106": "Crefisa",
    "00000208": "BRB",
    "00416968": "Inter",
    "09516419": "PicPay",
    "05463212": "Ailos",
    "00360305": "Caixa",
    "10664513": "Agibank",
    "10398952": "Cresol",
    "00315557": "Unicred",
    "16501555": "Stone",
    "30306294": "BTG Pactual",
    "92894922": "Original",
    "71027866": "BS2",
    "60746948": "Bradesco",
    "18236120": "Nubank",
    "36272465": "Will Bank",
    "08561701": "PagBank",
    "61186680": "BMG",
    "10573521": "Mercado Pago",
    "27098060": "Digio",
    "31872495": "C6 Bank",
    "60701190": "Itaú",
    "33264668": "XP",
    "09089356": "Efí",
    "22896431": "PicPay",
    "17184037": "Mercantil",
    "13884775": "MagaluPay",
    "37880206": "Cora",
    "01858774": "BV",
    "58160789": "Safra",
    "19540550": "Asaas",
    "20855875": "Neon",
    "18189547": "InfinitePay",
    "51342763": "Revolut",
    "59285411": "Banco Pan",
    "60889128": "Sofisa",
    "59588111": "BV",
    "20018183": "Stark Bank",
    "62232889": "Daycoval",
    "33479023": "Citibank",
    "01181521": "Sicredi",
    "02038232": "Sicoob",
    "24313102": "99Pay",
}

# Ordered (normalized phrase, canonical short name). Multi-word / distinctive corporate names first.
BANK_NAME_ALIASES: tuple[tuple[str, str], ...] = (
    ("itau unibanco", "Itaú"),
    ("banco itau", "Itaú"),
    ("itaucard", "Itaú"),
    ("unibanco", "Itaú"),
    ("itau", "Itaú"),
    ("banco inter", "Inter"),
    ("intermedium", "Inter"),
    ("fatura cartao inter", "Inter"),
    ("conta do inter", "Inter"),
    ("nu pagamentos", "Nubank"),
    ("nu financeira", "Nubank"),
    ("nubank", "Nubank"),
    ("caixa economica federal", "Caixa"),
    ("caixa economica", "Caixa"),
    ("banco bradesco", "Bradesco"),
    ("bradescard", "Bradesco"),
    ("bradesco", "Bradesco"),
    ("banco do brasil", "Banco do Brasil"),
    ("banco santander", "Santander"),
    ("santander", "Santander"),
    ("banco c6", "C6 Bank"),
    ("c6 bank", "C6 Bank"),
    ("btg pactual", "BTG Pactual"),
    ("mercado pago", "Mercado Pago"),
    ("picpay bank", "PicPay"),
    ("picpay", "PicPay"),
    ("pagseguro", "PagBank"),
    ("pagbank", "PagBank"),
    ("banco xp", "XP"),
    ("xp investimentos", "XP"),
    ("banco safra", "Safra"),
    ("safra", "Safra"),
    ("banco cooperativo sicredi", "Sicredi"),
    ("sicredi", "Sicredi"),
    ("banco cooperativo sicoob", "Sicoob"),
    ("sicoob", "Sicoob"),
    ("banrisul", "Banrisul"),
    ("banco do estado do rio grande do sul", "Banrisul"),
    ("banco original", "Original"),
    ("banco pan", "Banco Pan"),
    ("banco bmg", "BMG"),
    ("banco daycoval", "Daycoval"),
    ("daycoval", "Daycoval"),
    ("banco sofisa", "Sofisa"),
    ("sofisa", "Sofisa"),
    ("banco votorantim", "BV"),
    ("banco bv", "BV"),
    ("neon pagamentos", "Neon"),
    ("banco neon", "Neon"),
    ("stone instituicao", "Stone"),
    ("stone pagamentos", "Stone"),
    ("cora sociedade", "Cora"),
    ("banco cora", "Cora"),
    ("infinitepay", "InfinitePay"),
    ("cloudwalk", "InfinitePay"),
    ("asaas", "Asaas"),
    ("gerencianet", "Efí"),
    ("efi bank", "Efí"),
    ("banco efi", "Efí"),
    ("will bank", "Will Bank"),
    ("will financeira", "Will Bank"),
    ("99pay", "99Pay"),
    ("revolut", "Revolut"),
    ("cresol", "Cresol"),
    ("unicred", "Unicred"),
    ("ailos", "Ailos"),
    ("banco de brasilia", "BRB"),
    ("brb", "BRB"),
    ("banco do nordeste", "Banco do Nordeste"),
    ("banco da amazonia", "Banco da Amazônia"),
    ("banestes", "Banestes"),
    ("banpara", "Banpará"),
    ("banese", "Banese"),
    ("agibank", "Agibank"),
    ("crefisa", "Crefisa"),
    ("banco bs2", "BS2"),
    ("digio", "Digio"),
    ("banco mercantil", "Mercantil"),
    ("magalupay", "MagaluPay"),
    ("stark bank", "Stark Bank"),
    ("citibank", "Citibank"),
    ("rico investimentos", "Rico"),
    ("clear corretora", "Clear"),
    ("nomad", "Nomad"),
    ("wise", "Wise"),
)

_LEGAL_SUFFIX_RE = re.compile(
    r"\b(?:s\.?\s*/?\s*a\.?|ltda\.?|instituicao\s+de\s+pagamento|banco\s+multiplo|"
    r"banco\s+comercial|banco\s+de\s+investimento|financeira|holding|dtvm|ctvm|"
    r"corretora\s+de\s+valores|sociedade\s+de\s+credito(?:\s+direto)?|brasil)\b",
    re.IGNORECASE,
)


def _match_word_phrase(haystack: str, phrase: str) -> bool:
    return bool(re.search(rf"(?:^|\s){re.escape(phrase)}(?:\s|$)", haystack))


def _resolve_compe_code(raw_code: str) -> str:
    digits = re.sub(r"\D", "", raw_code or "")
    if not digits:
        return ""
    if len(digits) == 8 and digits in BCB_ISPB_TO_BANK:
        return BCB_ISPB_TO_BANK[digits]
    # OFX <BANKID> often zero-pads COMPE to 4-7 digits (e.g. "0341", "000341", "0077")
    if len(digits) > 3 and len(digits) != 8:
        stripped = digits.lstrip("0")
        if 1 <= len(stripped) <= 3:
            digits = stripped
    if 1 <= len(digits) <= 3:
        return BCB_COMPE_TO_BANK.get(digits.zfill(3), "")
    return ""


def canonical_bank_name(raw: str, *, strict: bool = False) -> str:
    """Converts verbose BCB/corporate bank names or COMPE/ISPB codes into short consumer names."""
    s = (raw or "").strip()
    if not s:
        return ""
    by_code = _resolve_compe_code(s)
    if by_code:
        return by_code
    n = norm_text(s)
    if not n:
        return ""
    for alias, canon in BANK_NAME_ALIASES:
        if len(alias) <= 4:
            if _match_word_phrase(n, alias):
                return canon
        elif alias in n:
            return canon
    if _match_word_phrase(n, "inter") or _match_word_phrase(n, "cef"):
        return "Inter" if _match_word_phrase(n, "inter") else "Caixa"
    if _match_word_phrase(n, "bb"):
        return "Banco do Brasil"
    if _match_word_phrase(n, "xp"):
        return "XP"
    if _match_word_phrase(n, "c6"):
        return "C6 Bank"
    if _match_word_phrase(n, "iti"):
        return "Itaú"
    if strict:
        return ""
    # Fallback: strip verbose legal suffixes ("Banco X S.A." -> "X") while preserving readability
    cleaned = _LEGAL_SUFFIX_RE.sub("", s)
    cleaned = re.sub(r"^banco\s+", "", cleaned, flags=re.IGNORECASE)
    cleaned = re.sub(r"\s*[-–—/|]+\s*$", "", cleaned)
    cleaned = re.sub(r"\s+", " ", cleaned).strip(" -.,;/()")
    return cleaned or s


_OFX_TAG_BANKID_RE = re.compile(r"<BANKID>\s*([^<\r\n]+)", re.IGNORECASE)
_OFX_TAG_ORG_RE = re.compile(r"<ORG>\s*([^<\r\n]+)", re.IGNORECASE)
_OFX_TAG_FID_RE = re.compile(r"<FID>\s*([^<\r\n]+)", re.IGNORECASE)
_BCB_ISPB_FIELD_RE = re.compile(r"\bispb\s*[:#-]?\s*(\d{8})\b", re.IGNORECASE)
_BCB_COMPE_FIELD_RE = re.compile(
    r"\b(?:c[oó]digo\s+(?:do\s+)?banco|compe|banco\s+n[º°]?)\s*[:#-]?\s*(\d{3,4})\b",
    re.IGNORECASE,
)


def _header_portion_before_rows(text: str) -> str:
    """Returns header lines before transaction lines start so bank mentions inside Pix/TED
    descriptions do not hijack statement bank detection."""
    lines = (text or "")[:3500].splitlines()
    header_lines: list[str] = []
    for line in lines:
        s = line.strip()
        if not s:
            continue
        if re.match(r"^(?:\d{2}/\d{2}/\d{4}|\d{4}-\d{2}-\d{2})\s+", s) and len(header_lines) >= 2:
            break
        header_lines.append(s)
        if len(header_lines) >= 18:
            break
    return "\n".join(header_lines)


def detect_bank(text: str, file_name: str) -> str:
    head = (text or "")[:3500]
    header_only = _header_portion_before_rows(head)
    # 1. Structured OFX headers (<BANKID>, <ORG>, <FID>) — most authoritative
    for rx in (_OFX_TAG_BANKID_RE, _OFX_TAG_FID_RE):
        m = rx.search(head)
        if m:
            found = _resolve_compe_code(m.group(1))
            if found:
                return found
    m_org = _OFX_TAG_ORG_RE.search(head)
    if m_org:
        found = canonical_bank_name(m_org.group(1), strict=True)
        if found:
            return found

    # 2. Explicit BCB ISPB / COMPE header fields in PDFs or CSVs
    m_ispb = _BCB_ISPB_FIELD_RE.search(header_only or head)
    if m_ispb:
        found = BCB_ISPB_TO_BANK.get(m_ispb.group(1), "")
        if found:
            return found
    m_compe = _BCB_COMPE_FIELD_RE.search(header_only or head)
    if m_compe:
        found = _resolve_compe_code(m_compe.group(1))
        if found:
            return found

    # 3. Known bank corporate/consumer aliases in header + filename first, then full head
    n_file = norm_text(file_name or "")
    for scope in (norm_text(header_only + " " + (file_name or "")), norm_text(head + " " + (file_name or ""))):
        for alias, canon in BANK_NAME_ALIASES:
            if len(alias) <= 4:
                if _match_word_phrase(scope, alias):
                    return canon
            elif alias in scope:
                return canon

    # 4. Product/layout signatures specific to Brazilian banks
    n_all = norm_text(head + " " + (file_name or ""))
    if _match_word_phrase(n_file, "inter") or "07790" in head[:2500]:
        return "Inter"
    if "cofrinhos" in n_all and "picpay" not in n_all and "mercado pago" not in n_all:
        return "Itaú"
    if _match_word_phrase(n_file, "caixa") or _match_word_phrase(n_file, "cef"):
        return "Caixa"
    if _match_word_phrase(n_file, "bb"):
        return "Banco do Brasil"
    if _match_word_phrase(n_file, "c6"):
        return "C6 Bank"
    if _match_word_phrase(n_file, "xp"):
        return "XP"
    if "nu_" in (file_name or "").lower() or (
        "date" in n_all and "title" in n_all and "amount" in n_all
    ):
        return "Nubank"
    return ""


_CARD_LAST4_RE = re.compile(
    r"(?:cart[aã]o|final|mastercard|visa|elo)[^\d\n]{0,24}(?:\*+\s*|x+\s*|\.+\s*|\d{4}[\*x]{4,8})?(\d{4})\b|\*{4}\s*(\d{4})\b",
    re.IGNORECASE,
)


def _extract_card_last4(text: str) -> str:
    if not text:
        return ""
    m = _CARD_LAST4_RE.search(text)
    if not m:
        return ""
    return (m.group(1) or m.group(2) or "").strip()


_INVOICE_CREDIT_PHRASES = (
    "pagamento recebido",
    "pagamento on line",
    "pagamento online",
    "pagamento de fatura",
    "pagamento fatura",
    "pagamento com saldo",
    "estorno",
    "credito em fatura",
    "credito fatura",
    "cashback",
    "bonus",
    "desconto fatura",
)


def _is_invoice_credit_line(raw_amount: str, norm_desc: str) -> bool:
    if raw_amount.strip().startswith("+"):
        return True
    return any(p in norm_desc for p in _INVOICE_CREDIT_PHRASES)


def _format_card_method(last4: str) -> str:
    return f"Cartão - {last4}" if last4 else "Cartão"


def _parse_inter_invoice_pdf(pages_text: list[str]) -> list[dict[str, Any]]:
    """Parses Banco Inter credit card invoice PDFs ('Despesas da fatura')."""
    rows: list[dict[str, Any]] = []
    lines: list[str] = []
    for text in pages_text:
        for raw_line in text.splitlines():
            line = re.sub(r"\s+", " ", raw_line).strip()
            if line:
                lines.append(line)

    default_last4 = _extract_card_last4("\n".join(pages_text))
    current_last4 = default_last4
    in_section = False
    i = 0
    n = len(lines)
    while i < n:
        line = lines[i]
        nl = norm_text(line)
        found_last4 = _extract_card_last4(line)
        if found_last4 and not nl.startswith("total cartao"):
            current_last4 = found_last4
        if "despesas da fatura" in nl:
            in_section = True
            i += 1
            continue
        if in_section and (
            nl.startswith("proxima fatura")
            or nl.startswith("limite de credito total")
            or nl.startswith("fale com a gente")
        ):
            in_section = False
            i += 1
            continue
        if not in_section:
            i += 1
            continue

        m_date = _INTER_INVOICE_DATE_RE.match(line)
        if not m_date:
            i += 1
            continue

        day = int(m_date.group(1))
        month = MONTHS_PT.get(norm_text(m_date.group(2)))
        year = int(m_date.group(3))
        if not month:
            i += 1
            continue
        iso_date = f"{year:04d}-{month:02d}-{day:02d}"

        # Collect following lines until we hit the R$ value line (within 5 lines)
        desc_parts: list[str] = []
        amount_cents: int | None = None
        raw_amount = ""
        j = i + 1
        while j < min(n, i + 7):
            cand = lines[j]
            if _INTER_INVOICE_DATE_RE.match(cand) or norm_text(cand).startswith("total cartao"):
                break
            if _BRL_LINE_RE.match(cand) and ("r$" in cand.lower()):
                raw_amount = cand
                amount_cents = parse_brl_cents(cand)
                j += 1
                break
            if cand != "-":
                desc_parts.append(cand)
            j += 1

        if desc_parts and amount_cents is not None and amount_cents != 0:
            desc = " ".join(desc_parts).strip()
            nd = norm_text(desc)
            # On Inter credit card invoices: "+ R$ 517,58" is a payment/credit; "R$ 50,00" is a debit/expense.
            is_credit = _is_invoice_credit_line(raw_amount, nd)
            if not is_credit and amount_cents > 0:
                amount_cents = -amount_cents
            rows.append(
                {
                    "effective_date": iso_date,
                    "description": desc,
                    "amount_cents": amount_cents,
                    "payment_method": _format_card_method(current_last4 or default_last4),
                }
            )
            i = j
            continue
        i += 1

    return rows


def _parse_inter_pdf(pages_text: list[str]) -> list[dict[str, Any]]:
    """Parses Banco Inter checking account PDFs (handles both single-line and multi-line layouts)."""
    rows: list[dict[str, Any]] = []
    tx_same_line_re = re.compile(
        r"^(.+?)\s+([+-]?\s*R\$\s*[\d\.]+,\d{2})\s+([+-]?\s*R\$\s*[\d\.]+,\d{2})\s*$"
    )

    lines: list[str] = []
    for text in pages_text:
        for raw_line in text.splitlines():
            line = re.sub(r"\s+", " ", raw_line).strip()
            if line:
                lines.append(line)

    current_date = ""
    i = 0
    n = len(lines)
    while i < n:
        line = lines[i]
        m_date = _INTER_DAY_HEADER_RE.match(line)
        if m_date:
            day = int(m_date.group(1))
            month = MONTHS_PT.get(norm_text(m_date.group(2)))
            year = int(m_date.group(3))
            if month:
                current_date = f"{year:04d}-{month:02d}-{day:02d}"
            i += 1
            continue

        if not current_date:
            i += 1
            continue

        # Layout A: single line "<desc> <amount> <balance>"
        m_tx = tx_same_line_re.match(line)
        if m_tx:
            desc = m_tx.group(1).strip()
            cents = parse_brl_cents(m_tx.group(2))
            if desc and cents is not None and cents != 0:
                rows.append(
                    {
                        "effective_date": current_date,
                        "description": desc,
                        "amount_cents": cents,
                    }
                )
            i += 1
            continue

        # Layout B (PyMuPDF): description line(s) followed by signed R$ amount line and R$ balance line
        nl = norm_text(line)
        if (
            nl.startswith("fale com a gente")
            or nl.startswith("sac:")
            or nl.startswith("ouvidoria")
            or nl.startswith("valor")
            or nl.startswith("saldo por transacao")
            or _BRL_LINE_RE.match(line)
        ):
            i += 1
            continue

        desc_parts = [line]
        j = i + 1
        found_amt = None
        while j < min(n, i + 5):
            cand = lines[j]
            if _INTER_DAY_HEADER_RE.match(cand):
                break
            if _BRL_LINE_RE.match(cand) and "r$" in cand.lower():
                found_amt = parse_brl_cents(cand)
                j += 1
                # Skip trailing balance line if present
                if j < n and _BRL_LINE_RE.match(lines[j]) and "r$" in lines[j].lower():
                    j += 1
                break
            desc_parts.append(cand)
            j += 1

        if found_amt is not None and found_amt != 0:
            desc = " ".join(desc_parts).strip()
            if desc:
                rows.append(
                    {
                        "effective_date": current_date,
                        "description": desc,
                        "amount_cents": found_amt,
                    }
                )
            i = j
            continue
        i += 1

    return rows


def _parse_itau_pdf(pages_text: list[str]) -> list[dict[str, Any]]:
    """Parses Itaú checking account PDFs (handles both single-line and PyMuPDF multi-line cells)."""
    rows: list[dict[str, Any]] = []
    lines: list[str] = []
    for text in pages_text:
        for raw_line in text.splitlines():
            line = re.sub(r"\s+", " ", raw_line).strip()
            if line:
                lines.append(line)

    stop_markers = (
        "posicao consolidada",
        "limites",
        "informacoes adicionais",
        "aviso",
        "consultas, informacoes",
        "consultas informacoes",
    )
    header_noise = {
        "data",
        "lancamentos",
        "descricao",
        "valor r",
        "saldo r",
        "saidas futuras",
        "data lancamentos descricao valor r saldo r",
    }

    in_main = False
    in_future = False
    i = 0
    n = len(lines)
    while i < n:
        line = lines[i]
        nl = norm_text(line)
        if nl.startswith("lancamentos futuros"):
            in_future = True
            in_main = False
            i += 1
            continue
        prev_nl = norm_text(lines[i - 1]) if i > 0 else ""
        if nl == "lancamentos" and not in_main and prev_nl != "data":
            in_future = False
            in_main = True
            i += 1
            continue
        if any(nl.startswith(m) for m in stop_markers):
            in_main = False
            in_future = False
            i += 1
            continue
        if in_future or not in_main:
            i += 1
            continue
        if nl in header_noise or nl.startswith("pagina "):
            i += 1
            continue

        m_date = _DATE_DMY_LINE_RE.match(line)
        if not m_date:
            i += 1
            continue

        dd, mm, yyyy, rest = (
            m_date.group(1),
            m_date.group(2),
            m_date.group(3),
            (m_date.group(4) or "").strip(),
        )
        iso_date = f"{yyyy}-{mm}-{dd}"

        # Case 1: Single-line daily balance "21/12/2026 2.375,56"
        if rest and _BRL_LINE_RE.match(rest):
            i += 1
            continue

        # Case 2: Single-line transaction "18/12/2026 PIX ENVIADO FULANO -20,00"
        m_inline_amt = re.match(r"^(.+?)\s+([+-]?[\d\.]+,\d{2})$", rest) if rest else None
        if m_inline_amt:
            desc = m_inline_amt.group(1).strip()
            cents = parse_brl_cents(m_inline_amt.group(2))
            if desc and cents is not None and cents != 0:
                rows.append(
                    {
                        "effective_date": iso_date,
                        "description": desc,
                        "amount_cents": cents,
                    }
                )
            i += 1
            continue

        # Case 3: Multi-line PyMuPDF layout
        # Next line immediately being a number (with no rest text) is a daily balance row!
        if not rest and i + 1 < n and _BRL_LINE_RE.match(lines[i + 1]):
            i += 2
            continue

        desc_parts: list[str] = [rest] if rest else []
        amount_cents: int | None = None
        j = i + 1
        while j < min(n, i + 10):
            cand = lines[j]
            nc = norm_text(cand)
            if _DATE_DMY_LINE_RE.match(cand):
                break
            if any(nc.startswith(m) for m in stop_markers) or nc.startswith("pagina "):
                break
            if nc in header_noise:
                j += 1
                continue
            if _BRL_LINE_RE.match(cand):
                amount_cents = parse_brl_cents(cand)
                j += 1
                break
            desc_parts.append(cand)
            j += 1

        if desc_parts and amount_cents is not None and amount_cents != 0:
            rows.append(
                {
                    "effective_date": iso_date,
                    "description": re.sub(r"\s+", " ", " ".join(desc_parts)).strip(),
                    "amount_cents": amount_cents,
                }
            )
            i = j
            continue
        i += 1

    return rows


def _normalize_source_kind(raw: Any) -> str:
    v = norm_text(str(raw or ""))
    if v in ("statement", "extrato", "extrato bancario"):
        return "statement"
    if v in ("invoice", "fatura", "cartao", "fatura de cartao"):
        return "invoice"
    return "auto"


def _is_checking_account_only_desc(ndesc: str) -> bool:
    return any(
        tok in ndesc
        for tok in (
            "compra no debito",
            "compra debito",
            "pix enviado",
            "pix recebido",
            "transferencia enviada",
            "transferencia recebida",
            "ted enviada",
            "ted recebida",
            "doc enviado",
            "doc recebido",
        )
    )


def _parse_generic_pdf(pages_text: list[str], source_kind: str = "auto") -> list[dict[str, Any]]:
    rows: list[dict[str, Any]] = []
    kind = _normalize_source_kind(source_kind)
    full_text = "\n".join(pages_text)
    year_match = re.search(r"\b(20\d{2})\b", full_text)
    default_year = int(year_match.group(1)) if year_match else datetime.now().year
    norm_full = norm_text(full_text)
    strong_invoice_markers = (
        "fatura do cartao",
        "fatura cartao",
        "total da fatura",
        "vencimento da fatura",
        "pagamento minimo",
        "limite disponivel",
        "limite total",
        "resumo da fatura",
    )
    strong_statement_markers = (
        "extrato de conta",
        "extrato bancario",
        "extrato mensal",
        "extrato por periodo",
        "saldo disponivel",
        "saldo em conta",
        "pix enviado",
        "pagamento de pix",
        "transferencia enviada",
    )
    if kind == "statement":
        is_invoice = False
    elif kind == "invoice":
        is_invoice = True
    else:
        has_strong_invoice = any(m in norm_full for m in strong_invoice_markers)
        has_strong_statement = any(m in norm_full for m in strong_statement_markers) or (
            "extrato" in norm_full and not has_strong_invoice
        )
        is_invoice = has_strong_invoice or ("fatura" in norm_full and not has_strong_statement)

    full_date_re = re.compile(
        r"^(\d{2})/(\d{2})/(\d{4})\s+(.+?)\s+([+-]?(?:R\$\s*)?[\d\.]+,\d{2})\s*$"
    )
    short_date_re = re.compile(
        r"^(\d{2})/(\d{2})\s+(.+?)\s+([+-]?(?:R\$\s*)?[\d\.]+,\d{2})\s*$"
    )
    skip_phrases = (
        "saldo anterior",
        "total da fatura",
        "pagamento minimo",
        "limite disponivel",
        "limite total",
        "valor total",
    )
    for text in pages_text:
        for raw_line in text.splitlines():
            line = re.sub(r"\s+", " ", raw_line).strip()
            if not line:
                continue
            nline = norm_text(line)
            if any(p in nline for p in skip_phrases):
                continue
            m = full_date_re.match(line)
            if m:
                dd, mm, yyyy, desc, amt_str = m.groups()
                cents = parse_brl_cents(amt_str)
                if cents is not None and cents != 0:
                    if is_invoice and cents > 0 and not _is_invoice_credit_line(amt_str, nline):
                        cents = -cents
                    rec: dict[str, Any] = {
                        "effective_date": f"{yyyy}-{mm}-{dd}",
                        "description": desc.strip(),
                        "amount_cents": cents,
                    }
                    if is_invoice:
                        rec["payment_method"] = _format_card_method(_extract_card_last4(full_text))
                    rows.append(rec)
                continue
            m2 = short_date_re.match(line)
            if m2:
                dd, mm, desc, amt_str = m2.groups()
                if int(mm) < 1 or int(mm) > 12 or int(dd) < 1 or int(dd) > 31:
                    continue
                cents = parse_brl_cents(amt_str)
                if cents is not None and cents != 0:
                    if is_invoice and cents > 0 and not _is_invoice_credit_line(amt_str, nline):
                        cents = -cents
                    rec2: dict[str, Any] = {
                        "effective_date": f"{default_year:04d}-{mm}-{dd}",
                        "description": desc.strip(),
                        "amount_cents": cents,
                    }
                    if is_invoice:
                        rec2["payment_method"] = _format_card_method(_extract_card_last4(full_text))
                    rows.append(rec2)
    return rows


def _parse_date_any(raw: str) -> str | None:
    s = (raw or "").strip()
    for fmt in ("%d/%m/%Y", "%Y-%m-%d", "%d-%m-%Y", "%d.%m.%Y", "%Y/%m/%d"):
        try:
            return datetime.strptime(s[:10], fmt).date().isoformat()
        except ValueError:
            continue
    return None


def _parse_tabular_rows(
    grid: list[list[str]],
    is_invoice: bool = False,
    card_last4: str = "",
    source_kind: str = "auto",
) -> list[dict[str, Any]]:
    if not grid:
        return []
    kind = _normalize_source_kind(source_kind)
    header_idx = -1
    date_col = desc_col = hist_col = inst_col = amt_col = cred_col = deb_col = card_col = -1
    inferred_invoice = True if kind == "invoice" else (False if kind == "statement" else is_invoice)
    for i, row in enumerate(grid[:40]):
        normed = [norm_text(c) for c in row]
        d = next(
            (
                j
                for j, c in enumerate(normed)
                if c
                in (
                    "data",
                    "date",
                    "dt",
                    "vencimento",
                    "data lancamento",
                    "data da compra",
                    "data de compra",
                    "data compra",
                    "data mov",
                    "data movimentacao",
                )
            ),
            -1,
        )
        if d < 0:
            continue
        amt = next(
            (
                j
                for j, c in enumerate(normed)
                if j != d
                and any(k in c for k in ("valor r", "valor em r", "valor brl", "brl"))
                and not any(fx in c for fx in ("us", "usd", "dolar", "eur"))
            ),
            -1,
        )
        if amt < 0:
            amt = next(
                (
                    j
                    for j, c in enumerate(normed)
                    if j != d
                    and any(k in c for k in ("valor", "amount", "quantia", "total"))
                    and not any(fx in c for fx in ("usd", "dolar", "us "))
                ),
                -1,
            )
        cred = deb = -1
        if amt < 0:
            cred = next(
                (j for j, c in enumerate(normed) if j != d and c in ("credito", "creditos", "entrada", "entradas")),
                -1,
            )
            deb = next(
                (j for j, c in enumerate(normed) if j != d and c in ("debito", "debitos", "saida", "saidas")),
                -1,
            )
            if cred < 0 and deb < 0:
                continue
        skip_cols = {c for c in (d, amt, cred, deb) if c >= 0}
        # Prefer explicit description/lancamento/title column distinct from date and amount columns
        desc = next(
            (
                j
                for j, c in enumerate(normed)
                if j not in skip_cols
                and any(
                    k in c
                    for k in ("descricao", "lancamento", "estabelecimento", "titulo", "title", "memo", "detalhe")
                )
            ),
            -1,
        )
        hist = next(
            (
                j
                for j, c in enumerate(normed)
                if j not in skip_cols and j != desc and "historico" in c
            ),
            -1,
        )
        if desc < 0 and hist >= 0:
            desc, hist = hist, -1
        if desc < 0:
            desc = next(
                (j for j, c in enumerate(normed) if j not in skip_cols and "nome" in c),
                -1,
            )
        inst = next(
            (j for j, c in enumerate(normed) if j not in skip_cols and j not in (desc, hist) and "parcela" in c),
            -1,
        )
        card = next(
            (
                j
                for j, c in enumerate(normed)
                if j not in skip_cols and j not in (desc, hist, inst) and ("cartao" in c or "final" in c)
            ),
            -1,
        )
        if d >= 0 and desc >= 0 and (amt >= 0 or cred >= 0 or deb >= 0):
            header_idx = i
            date_col, desc_col, hist_col, inst_col, amt_col, cred_col, deb_col, card_col = (
                d,
                desc,
                hist,
                inst,
                amt,
                cred,
                deb,
                card,
            )
            pre_header_norm = norm_text(" ".join(" ".join(r) for r in grid[:i]))
            has_statement_header = (
                "extrato" in pre_header_norm
                or "saldo" in normed
                or ("data lancamento" in normed and "historico" in normed)
                or (cred >= 0 or deb >= 0)
            )
            if kind == "auto":
                if has_statement_header and not is_invoice:
                    inferred_invoice = False
                else:
                    if not inferred_invoice and "fatura" in pre_header_norm and "extrato" not in pre_header_norm:
                        inferred_invoice = True
                    # Nubank credit card invoice CSV signature: date,title,amount or date,category,title,amount
                    if not inferred_invoice and "date" in normed and "title" in normed and "amount" in normed:
                        inferred_invoice = True
                    # C6 Bank / generic card invoice CSV signature: data de compra + final do cartao / parcela
                    if not inferred_invoice and (
                        "data de compra" in normed or "data da compra" in normed or card >= 0
                    ):
                        inferred_invoice = True
            break
    if header_idx < 0:
        return []
    fallback_last4 = (
        (card_last4 or _extract_card_last4("\n".join(" ".join(r) for r in grid[:header_idx])))
        if inferred_invoice
        else ""
    )
    out: list[dict[str, Any]] = []
    for row in grid[header_idx + 1 :]:
        req_cols = [c for c in (date_col, desc_col, amt_col) if c >= 0]
        if not req_cols or max(req_cols) >= len(row):
            continue
        dt = _parse_date_any(row[date_col])
        desc = row[desc_col].strip()
        if hist_col >= 0 and hist_col < len(row):
            hist_val = row[hist_col].strip()
            if hist_val and norm_text(hist_val) not in norm_text(desc):
                desc = f"{hist_val}: {desc}" if desc else hist_val
        if inst_col >= 0 and inst_col < len(row):
            inst_val = row[inst_col].strip()
            if inst_val and inst_val != "-":
                desc = f"{desc} ({inst_val})"
        raw_amt = ""
        cents: int | None = None
        if amt_col >= 0:
            raw_amt = row[amt_col].strip()
            cents = parse_brl_cents(raw_amt)
        else:
            c_val = parse_brl_cents(row[cred_col]) if 0 <= cred_col < len(row) else None
            d_val = parse_brl_cents(row[deb_col]) if 0 <= deb_col < len(row) else None
            if c_val and c_val != 0:
                cents = abs(c_val)
                raw_amt = row[cred_col].strip()
            elif d_val and d_val != 0:
                cents = -abs(d_val)
                raw_amt = row[deb_col].strip()
        if dt and desc and cents is not None and cents != 0:
            nd = norm_text(desc)
            row_last4 = fallback_last4
            if card_col >= 0 and card_col < len(row):
                m4 = re.search(r"(\d{4})\b", row[card_col])
                if m4:
                    row_last4 = m4.group(1)
            if inferred_invoice:
                if _is_invoice_credit_line(raw_amt, nd):
                    cents = abs(cents)
                elif cents > 0:
                    cents = -cents
            rec: dict[str, Any] = {"effective_date": dt, "description": desc, "amount_cents": cents}
            if inferred_invoice:
                rec["payment_method"] = _format_card_method(row_last4)
            out.append(rec)
    return out


def _decode_ofx_bytes(data: bytes) -> str:
    """Decodes Brazilian OFX files cleanly (UTF-8, CP1252, or ISO-8859-1)."""
    for enc in ("utf-8-sig", "utf-8", "cp1252", "iso-8859-1"):
        try:
            return data.decode(enc)
        except UnicodeDecodeError:
            continue
    return data.decode("latin-1", errors="replace")


def _parse_ofx_bytes(data: bytes, source_kind: str = "auto") -> list[dict[str, Any]]:
    kind = _normalize_source_kind(source_kind)
    text = _decode_ofx_bytes(data)
    upper = text.upper()
    if "<!DOCTYPE" in upper or "<!ENTITY" in upper:
        raise ValueError("Arquivo OFX contém declarações externas não permitidas.")
    currencies = re.findall(r"<CURDEF>\s*([^<\s]+)", text, flags=re.IGNORECASE)
    if currencies and any(c.upper() != "BRL" for c in currencies):
        raise ValueError("Arquivo OFX em moeda estrangeira (apenas BRL é suportado).")
    if kind == "statement":
        is_cc = False
    elif kind == "invoice":
        is_cc = True
    else:
        is_cc = "<CREDITCARDMSGSRSV1>" in upper or "<CCSTMTRS>" in upper
    acct_m = re.search(r"<ACCTID>\s*([^<\r\n]+)", text, flags=re.IGNORECASE)
    acct_digits = re.sub(r"\D", "", acct_m.group(1)) if acct_m else ""
    cc_last4 = acct_digits[-4:] if is_cc and len(acct_digits) >= 4 else ""

    rows: list[dict[str, Any]] = []
    # Split on <STMTTRN> so OFX 1.x SGML files without closing </STMTTRN> also parse cleanly.
    chunks = re.split(r"<STMTTRN\s*>", text, flags=re.IGNORECASE)
    for raw_chunk in chunks[1:]:
        block = re.split(r"</STMTTRN\s*>", raw_chunk, maxsplit=1, flags=re.IGNORECASE)[0]
        dt_m = re.search(r"<DTPOSTED>\s*(\d{8})", block, flags=re.IGNORECASE)
        amt_m = re.search(r"<TRNAMT>\s*([+-]?[\d\.,]+)", block, flags=re.IGNORECASE)
        memo_m = re.search(r"<MEMO>\s*([^<\r\n]+)", block, flags=re.IGNORECASE)
        name_m = re.search(r"<NAME>\s*([^<\r\n]+)", block, flags=re.IGNORECASE)
        if not dt_m or not amt_m:
            continue
        raw_dt = dt_m.group(1)
        try:
            dt = date(int(raw_dt[0:4]), int(raw_dt[4:6]), int(raw_dt[6:8])).isoformat()
        except ValueError:
            continue
        name_val = html.unescape(name_m.group(1).strip()) if name_m else ""
        memo_val = html.unescape(memo_m.group(1).strip()) if memo_m else ""
        if name_val and memo_val and norm_text(name_val) == norm_text(memo_val):
            desc = name_val
        else:
            desc = " - ".join(p for p in (name_val, memo_val) if p)
        cents = parse_brl_cents(amt_m.group(1))
        if desc and cents is not None and cents != 0:
            rec: dict[str, Any] = {"effective_date": dt, "description": desc, "amount_cents": cents}
            if is_cc:
                rec["payment_method"] = _format_card_method(cc_last4)
            rows.append(rec)
    return rows


def _extract_pdf_pages(raw: bytes, password: str) -> tuple[list[str], str]:
    """Extracts text per page using PyMuPDF. Returns (pages_text, error_status)."""
    import pymupdf

    doc = pymupdf.open(stream=raw, filetype="pdf")
    try:
        if doc.is_encrypted:
            if not password:
                return [], "password_required"
            if not doc.authenticate(password):
                return [], "wrong_password"
        pages_text = [page.get_text("text") or "" for page in doc]
        return pages_text, ""
    finally:
        doc.close()


def _detect_csv_delimiter(sample_lines: list[str]) -> str:
    """Picks the delimiter that produces the most consistent multi-column rows, avoiding
    decimal commas inside semicolon-delimited Brazilian CSVs."""
    non_empty = [ln for ln in sample_lines if ln.strip()]
    if not non_empty:
        return ";"
    best_delim = ";"
    best_score = -1
    for d in (";", ",", "\t", "|"):
        counts = [ln.count(d) for ln in non_empty if ln.count(d) > 0]
        if not counts:
            continue
        freq: dict[int, int] = defaultdict(int)
        for c in counts:
            freq[c] += 1
        top_cols, top_rows = max(freq.items(), key=lambda kv: (kv[1], kv[0]))
        # Strong bonus for ; and \t when consistent, because BR values contain commas
        score = top_rows * 10 + min(top_cols, 12) * 2 + (4 if d in (";", "\t") and top_cols >= 2 else 0)
        if score > best_score:
            best_score = score
            best_delim = d
    return best_delim


def _decode_text_bytes(raw: bytes) -> str | None:
    if raw.startswith((b"\xff\xfe", b"\xfe\xff")):
        try:
            return raw.decode("utf-16")
        except UnicodeDecodeError:
            return None
    if b"\x00" in raw[:8192]:
        return None
    for enc in ("utf-8-sig", "utf-8", "cp1252", "iso-8859-1"):
        try:
            return raw.decode(enc)
        except UnicodeDecodeError:
            continue
    return None


def parse_document(path: str, file_name: str, password: str = "", source_kind: str = "auto") -> dict[str, Any]:
    kind = _normalize_source_kind(source_kind)
    raw = Path(path).read_bytes()
    file_sha = hashlib.sha256(raw).hexdigest()

    if not raw.strip():
        return {
            "status": "error",
            "file_name": file_name,
            "file_sha256": file_sha,
            "bank": "",
            "source_kind": kind,
            "error": "Arquivo vazio.",
            "rows": [],
        }

    # Legacy binary Excel (.xls OLE2) cannot be read as CSV or XLSX
    if raw.startswith(b"\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1"):
        return {
            "status": "error",
            "file_name": file_name,
            "file_sha256": file_sha,
            "bank": detect_bank("", file_name),
            "source_kind": kind,
            "error": "Formato antigo do Excel (.xls) não suportado. Salve a planilha como .xlsx ou .csv e envie novamente.",
            "rows": [],
        }

    if b"<OFX>" in raw[:4096].upper():
        try:
            rows = _parse_ofx_bytes(raw, source_kind=kind)
        except ValueError as exc:
            return {
                "status": "error",
                "file_name": file_name,
                "file_sha256": file_sha,
                "bank": detect_bank("", file_name),
                "source_kind": kind,
                "error": str(exc),
                "rows": [],
            }
        ofx_head = _decode_ofx_bytes(raw[:4096])
        return {
            "status": "ok",
            "file_name": file_name,
            "file_sha256": file_sha,
            "bank": detect_bank(ofx_head, file_name),
            "source_kind": kind,
            "source_priority": 1,
            "rows": rows,
        }

    if raw.startswith(b"%PDF-"):
        try:
            pages_text, pdf_err = _extract_pdf_pages(raw, password)
            if pdf_err in ("password_required", "wrong_password"):
                return {
                    "status": "password_required",
                    "file_name": file_name,
                    "file_sha256": file_sha,
                    "bank": detect_bank("", file_name),
                    "error": (
                        "Senha incorreta para este PDF. Confira e tente novamente."
                        if pdf_err == "wrong_password"
                        else "PDF protegido por senha."
                    ),
                    "rows": [],
                }
            full_text = "\n".join(pages_text)
            if not full_text.strip():
                return {
                    "status": "error",
                    "file_name": file_name,
                    "file_sha256": file_sha,
                    "bank": detect_bank("", file_name),
                    "error": "PDF sem texto selecionável (parece ser imagem escaneada). Exporte o extrato em PDF digital, OFX ou CSV.",
                    "rows": [],
                }
            full_head = "\n".join(pages_text[:3])
            bank = detect_bank(full_text[:4000], file_name)
            nfull = norm_text(full_text[:6000])

            # Annual tax report (Informe de Rendimentos) — not a monthly transaction statement
            if "informe de rendimentos" in nfull or "comprovante de rendimentos" in nfull:
                return {
                    "status": "ok",
                    "file_name": file_name,
                    "file_sha256": file_sha,
                    "bank": bank,
                    "source_priority": 3,
                    "rows": [],
                }

            if kind != "statement" and "despesas da fatura" in norm_text(full_text):
                rows = _parse_inter_invoice_pdf(pages_text)
                if not bank:
                    bank = "Inter"
            elif kind != "invoice" and "banco inter" in nfull and "saldo do dia" in nfull:
                rows = _parse_inter_pdf(pages_text)
                if not bank:
                    bank = "Inter"
            elif kind != "invoice" and "extrato conta corrente" in norm_text(full_head) and "lancamentos" in norm_text(full_head):
                rows = _parse_itau_pdf(pages_text)
                if not bank:
                    bank = "Itaú"
            else:
                rows = _parse_generic_pdf(pages_text, source_kind=kind)

            return {
                "status": "ok",
                "file_name": file_name,
                "file_sha256": file_sha,
                "bank": bank,
                "source_kind": kind,
                "source_priority": 3,
                "rows": rows,
            }
        except Exception as exc:
            err_name = type(exc).__name__.lower()
            err_msg = str(exc).lower()
            if "password" in err_name or "encrypt" in err_name or "password" in err_msg:
                return {
                    "status": "password_required",
                    "file_name": file_name,
                    "file_sha256": file_sha,
                    "bank": detect_bank("", file_name),
                    "error": "PDF protegido por senha.",
                    "rows": [],
                }
            return {
                "status": "error",
                "file_name": file_name,
                "file_sha256": file_sha,
                "bank": detect_bank("", file_name),
                "error": "Não foi possível abrir o PDF. O arquivo pode estar corrompido ou em um formato inválido.",
                "rows": [],
            }

    if raw.startswith(b"PK"):
        import openpyxl

        def _cell_str(c: Any) -> str:
            if c is None:
                return ""
            if isinstance(c, bool):
                return ""
            if isinstance(c, (datetime, date)):
                return c.strftime("%Y-%m-%d")
            if isinstance(c, (float, Decimal)):
                return format(Decimal(str(c)), "f")
            return str(c).strip()

        try:
            with zipfile.ZipFile(io.BytesIO(raw)) as archive:
                if sum(info.file_size for info in archive.infolist()) > 64 * 1024 * 1024:
                    return {
                        "status": "error",
                        "file_name": file_name,
                        "file_sha256": file_sha,
                        "bank": detect_bank("", file_name),
                        "error": "A planilha excede o limite de tamanho interno suportado (64 MB descompactado).",
                        "rows": [],
                    }
            # read_only=False avoids empty iteration on Itaú XLSX files with missing <dimension>
            book = openpyxl.load_workbook(io.BytesIO(raw), read_only=False, data_only=True, keep_links=False)
            try:
                sheet = book.worksheets[0]
                if (sheet.max_row or 0) > 100_000 or (sheet.max_column or 0) > 128:
                    return {
                        "status": "error",
                        "file_name": file_name,
                        "file_sha256": file_sha,
                        "bank": detect_bank("", file_name),
                        "error": "A planilha possui linhas ou colunas acima do limite permitido.",
                        "rows": [],
                    }
                grid = [[_cell_str(c) for c in row] for row in sheet.iter_rows(values_only=True)]
            finally:
                book.close()
        except Exception:
            return {
                "status": "error",
                "file_name": file_name,
                "file_sha256": file_sha,
                "bank": detect_bank("", file_name),
                "error": "Não foi possível ler a planilha. Confirme se é um arquivo .xlsx íntegro e sem senha.",
                "rows": [],
            }
        head_text = " ".join(" ".join(r) for r in grid[:20])
        nfname = norm_text(file_name)
        is_inv = True if kind == "invoice" else (False if kind == "statement" else ("fatura" in nfname and "extrato" not in nfname))
        card_last4 = _extract_card_last4(head_text + " " + file_name) if kind != "statement" else ""
        rows = _parse_tabular_rows(grid, is_invoice=is_inv, card_last4=card_last4, source_kind=kind)
        if not rows and any(any(cell for cell in r) for r in grid):
            return {
                "status": "error",
                "file_name": file_name,
                "file_sha256": file_sha,
                "bank": detect_bank(head_text, file_name),
                "source_kind": kind,
                "error": "Colunas de data, descrição e valor não foram reconhecidas nesta planilha.",
                "rows": [],
            }
        return {
            "status": "ok",
            "file_name": file_name,
            "file_sha256": file_sha,
            "bank": detect_bank(head_text, file_name),
            "source_kind": kind,
            "source_priority": 2,
            "rows": rows,
        }

    # CSV / TXT fallback (supports UTF-8, UTF-8 BOM, UTF-16 BOM, CP1252 and ISO-8859-1)
    text = _decode_text_bytes(raw)
    if text is None or not text.strip():
        return {
            "status": "error",
            "file_name": file_name,
            "file_sha256": file_sha,
            "bank": detect_bank("", file_name),
            "error": "Arquivo binário ou codificação não suportada. Envie extratos em PDF, OFX, CSV ou XLSX.",
            "rows": [],
        }
    lines_preview = text.splitlines()[:25]
    first_lines = "\n".join(lines_preview[:12])
    delimiter = _detect_csv_delimiter(lines_preview)
    try:
        grid = list(csv.reader(io.StringIO(text), delimiter=delimiter))
    except csv.Error:
        return {
            "status": "error",
            "file_name": file_name,
            "file_sha256": file_sha,
            "bank": detect_bank(first_lines, file_name),
            "error": "O arquivo CSV está malformado (aspas ou colunas quebradas). Exporte novamente no banco.",
            "rows": [],
        }
    nfname = norm_text(file_name)
    is_inv = True if kind == "invoice" else (False if kind == "statement" else ("fatura" in nfname and "extrato" not in nfname))
    card_last4 = _extract_card_last4(first_lines + " " + file_name) if kind != "statement" else ""
    rows = _parse_tabular_rows(grid, is_invoice=is_inv, card_last4=card_last4, source_kind=kind)
    bank = detect_bank(first_lines, file_name)
    nfirst = norm_text(first_lines)
    if not bank and "extrato conta corrente" in nfirst and "data lancamento historico descricao valor saldo" in nfirst:
        bank = "Inter"
    if not rows:
        return {
            "status": "error",
            "file_name": file_name,
            "file_sha256": file_sha,
            "bank": bank,
            "source_kind": kind,
            "error": "Não encontramos colunas de data, descrição e valor neste arquivo.",
            "rows": [],
        }
    return {
        "status": "ok",
        "file_name": file_name,
        "file_sha256": file_sha,
        "bank": bank,
        "source_kind": kind,
        "source_priority": 2,
        "rows": rows,
    }


def _pick_account_id(bank: str, accounts: list[dict[str, Any]]) -> str:
    if not accounts:
        return ""
    # Order fallback accounts by most historical movements DESC, then highest current balance DESC.
    ranked = sorted(
        accounts,
        key=lambda a: (
            int(a.get("movement_count") or 0),
            int(a.get("balance_cents") or 0),
        ),
        reverse=True,
    )
    if bank:
        nb_canon = norm_text(canonical_bank_name(bank) or bank)
        nb_short = re.sub(r"\bbanco\b", "", nb_canon).strip() or nb_canon
        for acc in ranked:
            for field in (acc.get("name", ""), acc.get("institution", "")):
                if not field:
                    continue
                na_canon = norm_text(canonical_bank_name(field) or field)
                if not na_canon:
                    continue
                na_short = re.sub(r"\bbanco\b", "", na_canon).strip() or na_canon
                if na_short == nb_short or na_short in nb_short or nb_short in na_short:
                    return str(acc["id"])
    return str(ranked[0]["id"])


_INVEST_ABBREV = {
    "liq": "liquidez",
    "poup": "poupanca",
    "diar": "diaria",
    "diario": "diaria",
    "cred": "credito",
    "lim": "limite",
    "aplic": "aplicacao",
    "aut": "automatica",
    "rend": "rendimento",
}

_INVEST_STOP = {
    "de",
    "da",
    "do",
    "das",
    "dos",
    "em",
    "no",
    "na",
    "para",
    "com",
    "banco",
    "sa",
    "s",
    "a",
    "e",
    "o",
    "ltda",
    "aplicacao",
    "resgate",
    "rendimento",
    "rendimentos",
    "pagamento",
    "pago",
    "automatica",
    "mais",
    "pos",
    "pre",
    "di",
    "inter",
    "itau",
    "caixa",
    "nubank",
    "bradesco",
    "santander",
}


def _short_institution(name: str) -> str:
    canon = canonical_bank_name(name) if name else ""
    n = norm_text(canon or name)
    if not n:
        return ""
    return re.sub(r"\bbanco\b", "", n).strip() or n


def _same_institution(bank: str, institution: str) -> bool:
    nb = _short_institution(bank)
    ni = _short_institution(institution)
    return bool(nb and ni and (nb in ni or ni in nb))


def _expand_invest_tokens(text: str) -> tuple[str, set[str]]:
    words = [_INVEST_ABBREV.get(w, w) for w in norm_text(text).split()]
    expanded = " ".join(words)
    meaningful = {w for w in words if len(w) >= 2 and w not in _INVEST_STOP}
    return expanded, meaningful


def _match_investment(
    desc: str,
    merchant_display: str,
    bank: str,
    investments: list[dict[str, Any]],
) -> tuple[dict[str, Any] | None, bool]:
    """Returns (matched_investment, is_exact_product_match). When matched only by institution
    fallback, is_exact_product_match is False so callers can lower confidence to medium."""
    if not investments:
        return None, False
    ndesc = norm_text(desc)
    desc_exp, desc_toks = _expand_invest_tokens(desc)
    merch_exp, merch_toks = _expand_invest_tokens(merchant_display)
    all_toks = desc_toks | merch_toks

    best_inv: dict[str, Any] | None = None
    best_score = 0
    for inv in investments:
        inv_name = (inv.get("name") or "").strip()
        if not inv_name:
            continue
        inv_exp, inv_toks = _expand_invest_tokens(inv_name)
        inv_inst = inv.get("institution", "")
        inv_inst_short = _short_institution(inv_inst)
        inst_match = _same_institution(bank, inv_inst) or (
            len(inv_inst_short) >= 3 and inv_inst_short in ndesc
        )

        score = 0
        if inv_exp and (inv_exp == merch_exp or inv_exp == desc_exp):
            score += 120
        elif inv_exp and len(inv_exp) >= 4 and (inv_exp in desc_exp or inv_exp in merch_exp):
            score += 100

        shared = all_toks & inv_toks
        if shared:
            score += len(shared) * 30
            if inv_toks and inv_toks <= all_toks:
                score += 40

        if score > 0 and inst_match:
            score += 20

        if score > best_score:
            best_score = score
            best_inv = inv

    if best_inv is not None:
        return best_inv, True

    # Fallback for generic yields (e.g. "REND PAGO APLIC AUT MAIS") with no product name
    for inv in investments:
        if _same_institution(bank, inv.get("institution", "")):
            return inv, False
    return None, False


def _rule_matches_sign(target_type: str, amount: int) -> bool:
    if target_type in ("ignore", "transfer", "card_payment", "cost_offset"):
        return True
    if target_type in ("expense", "investment_deposit"):
        return amount < 0
    if target_type in ("income", "investment_withdraw"):
        return amount > 0
    return True


def _pick_learned_rule(
    learned_rules: list[dict[str, Any]],
    merchant_key: str,
    amount: int,
) -> dict[str, Any] | None:
    if not learned_rules or not merchant_key:
        return None
    # Pass 1: exact normalized merchant_key match (sign-compatible)
    for rule in learned_rules:
        pat = norm_text(rule.get("pattern", ""))
        tt = str(rule.get("target_type") or "")
        if pat and pat == merchant_key and _rule_matches_sign(tt, amount):
            return rule
    # Pass 2: word-boundary phrase match preferring longest pattern (sign-compatible)
    best_rule: dict[str, Any] | None = None
    best_len = 0
    for rule in learned_rules:
        pat = norm_text(rule.get("pattern", ""))
        tt = str(rule.get("target_type") or "")
        if len(pat) >= 5 and _match_word_phrase(merchant_key, pat) and _rule_matches_sign(tt, amount):
            if len(pat) > best_len:
                best_len = len(pat)
                best_rule = rule
    return best_rule


def _pick_rule_account(
    rule_account_id: str,
    bank: str,
    accounts: list[dict[str, Any]],
    default_account_id: str,
) -> str:
    valid_ids = {str(a.get("id") or "") for a in accounts}
    # If the statement itself identified a bank matching an active account, prefer that account
    # so a Nubank statement is never charged to Itaú just because of an older rule.
    if bank:
        bank_acc = _pick_account_id(bank, accounts)
        if bank_acc:
            nb = _short_institution(bank)
            for acc in accounts:
                if str(acc.get("id") or "") == bank_acc:
                    if _same_institution(nb, acc.get("name", "")) or _same_institution(nb, acc.get("institution", "")):
                        return bank_acc
    if rule_account_id and rule_account_id in valid_ids:
        return rule_account_id
    return default_account_id


def classify_row(
    row: dict[str, Any],
    bank: str,
    context: dict[str, Any],
) -> dict[str, Any]:
    desc = row["description"]
    ndesc = norm_text(desc)
    merchant_display = extract_merchant_display(desc)
    merchant_key = extract_merchant_key(desc)
    amount = int(row["amount_cents"])
    abs_amount = abs(amount)
    is_card_item = norm_text(row.get("payment_method") or "").startswith("cartao")

    accounts = context.get("accounts") or []
    expenses = context.get("expenses") or []
    incomes = context.get("incomes") or []
    investments = context.get("investments") or []
    learned_rules = context.get("learned_rules") or []
    holder_name = norm_text(context.get("holder_name") or "")
    default_account_id = _pick_account_id(bank, accounts)

    # 1. Learned rules from previous user confirmations (exact match before phrase match,
    # always respecting debit/credit sign compatibility).
    matched_rule = _pick_learned_rule(learned_rules, merchant_key, amount)
    if matched_rule is not None:
        return {
            "target_type": matched_rule.get("target_type") or ("expense" if amount < 0 else "income"),
            "target_name": matched_rule.get("target_name") or merchant_display,
            "category": matched_rule.get("category") or ("Unexpected" if amount < 0 else ""),
            "account_id": _pick_rule_account(
                str(matched_rule.get("account_id") or ""), bank, accounts, default_account_id
            ),
            "confidence": "high",
            "reason": "Aprendido de importação anterior",
            "merchant_key": merchant_key,
        }

    # 2. Automatic noise / refunds / reversals
    if any(k in ndesc for k in IGNORE_NOISE_KEYWORDS):
        is_refund = "estorno" in ndesc or "pix devolvido" in ndesc
        return {
            "target_type": "ignore",
            "target_name": merchant_display,
            "category": "",
            "account_id": default_account_id,
            "confidence": "medium" if is_refund else "high",
            "reason": (
                "Estorno ou devolução — revise se deve abater alguma despesa"
                if is_refund
                else "Saldo anterior / linha informativa"
            ),
            "merchant_key": merchant_key,
        }

    # 3. Credit card invoice payment (strict card keywords anywhere; generic payment
    # acknowledgment phrases only inside credit card invoices so checking-account
    # income like "Pagamento recebido - consultoria" is never swallowed).
    is_card_payment = any(k in ndesc for k in CARD_PAYMENT_KEYWORDS) or (
        is_card_item and any(k in ndesc for k in CARD_PAYMENT_INVOICE_ONLY_KEYWORDS)
    )
    if is_card_payment:
        return {
            "target_type": "card_payment",
            "target_name": merchant_display,
            "category": "",
            "account_id": default_account_id,
            "confidence": "high",
            "reason": "Pagamento de fatura de cartão",
            "merchant_key": merchant_key,
        }

    # 4. Self-transfer between user's own accounts (must match the holder's first name
    # plus at least one surname/middle name so family members sharing surnames are never
    # misclassified as self-transfers).
    if holder_name and len(holder_name) >= 6:
        holder_words = [t for t in holder_name.split() if len(t) >= 3]
        if len(holder_words) >= 2:
            first_name = holder_words[0]
            other_toks = set(holder_words[1:])
            desc_toks = set(ndesc.split()) | set(merchant_key.split())
            if first_name in desc_toks and (other_toks & desc_toks):
                return {
                    "target_type": "transfer",
                    "target_name": merchant_display,
                    "category": "",
                    "account_id": default_account_id,
                    "confidence": "high",
                    "reason": "Transferência entre contas próprias",
                    "merchant_key": merchant_key,
                }

    # 5. Investment yield / deposit / withdrawal
    is_withdraw_phrase = (
        any(k in ndesc for k in INVEST_WITHDRAW_KEYWORDS)
        or _match_word_phrase(ndesc, "resg")
        or _match_word_phrase(ndesc, "resgate")
    )
    if amount > 0 and not is_withdraw_phrase and any(k in ndesc for k in INVEST_YIELD_KEYWORDS):
        inv_name = f"Rendimento {bank}".strip() if bank else "Rendimento de investimento"
        inv_cat = "Reserve"
        matched_inv, exact_prod = _match_investment(desc, merchant_display, bank, investments)
        if matched_inv:
            inv_name = matched_inv.get("name") or inv_name
            inv_cat = matched_inv.get("category") or inv_cat
        return {
            "target_type": "investment_deposit",
            "target_name": inv_name,
            "category": inv_cat,
            "account_id": default_account_id,
            "confidence": "high" if (exact_prod or not matched_inv) else "medium",
            "reason": (
                f"Rendimento de investimento ({inv_name})"
                if exact_prod
                else f"Rendimento de investimento — confirme o produto ({inv_name})"
            ),
            "merchant_key": merchant_key,
        }

    if amount < 0 and any(k in ndesc for k in INVEST_DEPOSIT_KEYWORDS):
        inv_name = merchant_display
        inv_cat = "Reserve"
        matched_inv, exact_prod = _match_investment(desc, merchant_display, bank, investments)
        if matched_inv:
            inv_name = matched_inv.get("name") or inv_name
            inv_cat = matched_inv.get("category") or inv_cat
        return {
            "target_type": "investment_deposit",
            "target_name": inv_name,
            "category": inv_cat,
            "account_id": default_account_id,
            "confidence": "high" if (exact_prod or not matched_inv) else "medium",
            "reason": (
                f"Aplicação em investimento ({inv_name})"
                if exact_prod
                else "Aplicação em investimento detectada — confirme o destino"
            ),
            "merchant_key": merchant_key,
        }

    if amount > 0 and is_withdraw_phrase:
        inv_name = merchant_display
        inv_cat = "Reserve"
        matched_inv, exact_prod = _match_investment(desc, merchant_display, bank, investments)
        if matched_inv:
            inv_name = matched_inv.get("name") or inv_name
            inv_cat = matched_inv.get("category") or inv_cat
        return {
            "target_type": "investment_withdraw",
            "target_name": inv_name,
            "category": inv_cat,
            "account_id": default_account_id,
            "confidence": "high" if (exact_prod or not matched_inv) else "medium",
            "reason": (
                f"Resgate de investimento ({inv_name})"
                if exact_prod
                else "Resgate de investimento detectado — confirme o destino"
            ),
            "merchant_key": merchant_key,
        }

    # 6. Income (positive amounts)
    if amount > 0:
        if any(k in ndesc for k in SALARY_KEYWORDS):
            salary_name = "Salário"
            for inc in incomes:
                if "salari" in norm_text(inc.get("name", "")):
                    salary_name = inc["name"]
                    break
            return {
                "target_type": "income",
                "target_name": salary_name,
                "category": "",
                "account_id": default_account_id,
                "confidence": "high",
                "reason": "Salário detectado no extrato",
                "merchant_key": merchant_key,
            }
        row_toks = tokens(merchant_display)
        for inc in incomes:
            inc_name = inc.get("name", "")
            if inc_name and (norm_text(inc_name) in merchant_key or (row_toks & tokens(inc_name))):
                return {
                    "target_type": "income",
                    "target_name": inc_name,
                    "category": "",
                    "account_id": default_account_id,
                    "confidence": "high",
                    "reason": f"Compatível com renda cadastrada ({inc_name})",
                    "merchant_key": merchant_key,
                }
        return {
            "target_type": "income",
            "target_name": merchant_display,
            "category": "",
            "account_id": default_account_id,
            "confidence": "medium",
            "reason": "Entrada / Pix recebido — confirme a origem",
            "merchant_key": merchant_key,
        }

    # 7. Expenses (negative amounts)
    if any(k in ndesc for k in BANK_INSURANCE_FEE_KEYWORDS):
        return {
            "target_type": "expense",
            "target_name": merchant_display,
            "category": "Unexpected",
            "account_id": default_account_id,
            "confidence": "high",
            "reason": "Seguro ou tarifa bancária (imprevisível)",
            "merchant_key": merchant_key,
        }

    # Word-boundary matching prevents "posto" from matching "imposto" or "composto".
    # Never invent a predictable expense/category when the user has none registered.
    if _matches_any_word_keyword(ndesc, FUEL_KEYWORDS):
        fuel_exp = next(
            (
                e
                for e in expenses
                if any(w in norm_text(e.get("name", "")) for w in ("combustivel", "gasolina", "posto", "abastecimento"))
            ),
            None,
        )
        if fuel_exp is not None:
            return {
                "target_type": "expense",
                "target_name": fuel_exp["name"],
                "category": fuel_exp.get("category") or "Essential",
                "account_id": default_account_id,
                "confidence": "high",
                "reason": f"Posto de combustível → {fuel_exp['name']}",
                "merchant_key": merchant_key,
            }
        return {
            "target_type": "expense",
            "target_name": merchant_display,
            "category": "Unexpected",
            "account_id": default_account_id,
            "confidence": "medium",
            "reason": "Posto de combustível sem despesa cadastrada — confirme o destino",
            "merchant_key": merchant_key,
        }

    if _matches_any_word_keyword(ndesc, CONSORTIUM_KEYWORDS):
        cons_exp = next(
            (
                e
                for e in expenses
                if any(w in norm_text(e.get("name", "")) for w in ("consorcio", "yamaha", "honda", "moto", "financiamento"))
            ),
            None,
        )
        if cons_exp is not None:
            return {
                "target_type": "expense",
                "target_name": cons_exp["name"],
                "category": cons_exp.get("category") or "Strategic",
                "account_id": default_account_id,
                "confidence": "high",
                "reason": f"Consórcio / financiamento → {cons_exp['name']}",
                "merchant_key": merchant_key,
            }
        return {
            "target_type": "expense",
            "target_name": merchant_display,
            "category": "Unexpected",
            "account_id": default_account_id,
            "confidence": "medium",
            "reason": "Consórcio / financiamento sem despesa cadastrada — confirme o destino",
            "merchant_key": merchant_key,
        }

    row_toks = tokens(merchant_display)
    best_exp = None
    best_score = 0
    for exp in expenses:
        en = norm_text(exp.get("name", ""))
        if not en:
            continue
        direct_hit = (
            (_match_word_phrase(merchant_key, en) or (len(merchant_key) >= 3 and _match_word_phrase(en, merchant_key)))
            if len(en) < 6
            else (en in merchant_key or (len(merchant_key) >= 4 and merchant_key in en))
        )
        if len(en) >= 3 and direct_hit:
            best_exp = exp
            best_score = 100
            break
        exp_toks = tokens(en)
        if not exp_toks:
            continue
        shared = row_toks & exp_toks
        overlap = len(shared)
        if overlap == 0:
            continue
        exp_amt = abs(int(exp.get("amount_cents") or 0))
        amount_close = exp_amt > 0 and abs(abs_amount - exp_amt) / exp_amt <= 0.15
        strong_brand = any(len(t) >= 5 for t in shared)
        if overlap == len(exp_toks) or amount_close or strong_brand:
            score = overlap * 10 + (5 if amount_close else 0) + (3 if strong_brand else 0)
            if score > best_score:
                best_score = score
                best_exp = exp
    if best_exp is not None and best_score >= 1:
        return {
            "target_type": "expense",
            "target_name": best_exp["name"],
            "category": best_exp.get("category") or "Essential",
            "account_id": default_account_id,
            "confidence": "high",
            "reason": f"Nome compatível com despesa cadastrada ({best_exp['name']})",
            "merchant_key": merchant_key,
        }

    # Semantic rule base: map recognized Brazilian segments (e.g. Lazer, Alimentação,
    # Mercado, Saúde, Transporte, Academia, Contas, Educação) ONLY to a matching
    # registered recurring expense — never inventing categories the user does not have.
    desc_toks = set(ndesc.split()) | set(merchant_key.split())
    is_marketplace_brand = "mercado livre" in ndesc or "mercado pago" in ndesc or "mercadolivre" in ndesc
    for rule in SEMANTIC_EXPENSE_RULES:
        if rule["id"] == "supermarket" and is_marketplace_brand:
            continue
        if not any(_matches_semantic_keyword(ndesc, desc_toks, kw) for kw in rule["keywords"]):
            continue
        matched_exp = _find_expense_by_aliases(expenses, rule["target_aliases"])
        if matched_exp is None and rule.get("fallback_aliases"):
            matched_exp = _find_expense_by_aliases(expenses, rule["fallback_aliases"])
        if matched_exp is not None:
            return {
                "target_type": "expense",
                "target_name": matched_exp["name"],
                "category": matched_exp.get("category") or rule["default_category"],
                "account_id": default_account_id,
                "confidence": "medium",
                "reason": f"{rule['label']} → {matched_exp['name']} ({merchant_display})",
                "merchant_key": merchant_key,
            }

    return {
        "target_type": "expense",
        "target_name": merchant_display,
        "category": "Unexpected",
        "account_id": default_account_id,
        "confidence": "low",
        "reason": "Despesa não reconhecida — confirme o destino",
        "merchant_key": merchant_key,
    }


def analyze_batch(payload: dict[str, Any]) -> dict[str, Any]:
    files = payload.get("files") or []
    password = str(payload.get("password") or "")
    context = payload.get("context") or {}

    parsed_docs: list[dict[str, Any]] = []
    file_results: list[dict[str, Any]] = []

    for f in files:
        path = str(f.get("path") or "")
        name = str(f.get("name") or Path(path).name)
        src_kind = _normalize_source_kind(f.get("source_kind"))
        try:
            parsed = parse_document(path, name, password=password, source_kind=src_kind)
        except Exception:
            parsed = {
                "status": "error",
                "file_name": name,
                "file_sha256": "",
                "bank": "",
                "source_priority": 9,
                "error": "Não foi possível ler este arquivo. Verifique se não está corrompido ou protegido.",
                "rows": [],
            }
        parsed_docs.append(parsed)
        file_results.append(
            {
                "file_name": name,
                "file_sha256": parsed.get("file_sha256", ""),
                "status": parsed.get("status", "error"),
                "bank": parsed.get("bank") or "",
                "record_count": len(parsed.get("rows") or []),
                "error": parsed.get("error", ""),
            }
        )

    # Process higher-fidelity formats first (OFX -> CSV/XLSX -> PDF) so cross-file deduplication
    # keeps the cleanest representation when the user uploads the same statement in multiple formats.
    ordered_docs = sorted(parsed_docs, key=lambda d: d.get("source_priority", 5))
    seen_cross_file: dict[tuple[str, int, str, str], int] = defaultdict(int)
    items: list[dict[str, Any]] = []

    for doc in ordered_docs:
        name = doc["file_name"]
        bank = doc.get("bank") or ""
        rows = doc.get("rows") or []
        per_file_counts: dict[tuple[str, int, str, str], int] = defaultdict(int)

        for idx, r in enumerate(rows, start=1):
            if doc.get("source_kind") != "invoice" and _is_checking_account_only_desc(norm_text(r.get("description") or "")):
                if norm_text(r.get("payment_method") or "").startswith("cartao"):
                    r = {**r, "payment_method": bank}
            cls = classify_row(r, bank, context)
            pm_norm = norm_text(r.get("payment_method") or "")
            # Keep checking-account movements and credit-card purchases in separate dedup channels
            # so a R$ 50 Pix and a R$ 50 card charge on the same day at the same bank never collide.
            channel = pm_norm if pm_norm.startswith("cartao") else "account"
            dedup_key = (r["effective_date"], int(r["amount_cents"]), norm_text(bank) or "generic", channel)
            per_file_counts[dedup_key] += 1
            if per_file_counts[dedup_key] <= seen_cross_file[dedup_key]:
                # Already emitted by a higher-priority file (e.g., same Inter statement in OFX + CSV + PDF)
                continue

            occ = per_file_counts[dedup_key]
            ev_id = hashlib.sha256(
                f"{r['effective_date']}|{r['amount_cents']}|{cls['merchant_key']}|{occ}".encode("utf-8")
            ).hexdigest()
            items.append(
                {
                    "id": ev_id,
                    "file_name": name,
                    "file_sha256": doc.get("file_sha256", ""),
                    "record_number": idx,
                    "bank": bank,
                    "effective_date": r["effective_date"],
                    "month": r["effective_date"][:7],
                    "description": r["description"],
                    "payment_method": r.get("payment_method") or bank,
                    "amount_cents": str(r["amount_cents"]),
                    "merchant_key": cls["merchant_key"],
                    "target_type": cls["target_type"],
                    "target_name": cls["target_name"],
                    "category": cls["category"],
                    "account_id": cls["account_id"],
                    "confidence": cls["confidence"],
                    "reason": cls["reason"],
                }
            )

        for k, cnt in per_file_counts.items():
            if cnt > seen_cross_file[k]:
                seen_cross_file[k] = cnt

    _pair_self_transfers(items)
    _pair_refunds(items)
    _reconcile_card_payments(items)
    # Do not auto-ignore third-party Pix received against arbitrary expenses of the same value;
    # the user can explicitly link any Pix received as 'Ajuda de custo' (cost_offset) in review.
    items.sort(key=lambda it: (it["effective_date"], it["file_name"], it["record_number"]), reverse=True)
    return {
        "protocol_version": 2,
        "files": file_results,
        "items": items,
    }


def _pair_refunds(items: list[dict[str, Any]]) -> None:
    """Highlights refund/reversal credits when a matching debit of the exact same amount exists
    within +/-7 days, so the user sees the pair clearly and avoids counting a refunded expense."""
    def _parse_iso(d: str) -> date | None:
        try:
            return date.fromisoformat(d[:10])
        except ValueError:
            return None

    def _fmt_dm(d: str) -> str:
        return f"{d[8:10]}/{d[5:7]}" if len(d) >= 10 else d

    used_debits: set[int] = set()
    for ref_idx, ref_it in enumerate(items):
        if ref_it.get("reason") == "Aprendido de importação anterior":
            continue
        nd = norm_text(ref_it.get("description") or "")
        amt = int(ref_it.get("amount_cents") or 0)
        if amt <= 0 or not ("estorno" in nd or "pix devolvido" in nd):
            continue
        ref_date = _parse_iso(ref_it.get("effective_date") or "")
        if ref_date is None:
            continue
        best_deb = -1
        best_delta = 999
        for deb_idx, deb_it in enumerate(items):
            if deb_idx == ref_idx or deb_idx in used_debits:
                continue
            deb_amt = int(deb_it.get("amount_cents") or 0)
            if deb_amt >= 0 or abs(deb_amt) != amt:
                continue
            deb_date = _parse_iso(deb_it.get("effective_date") or "")
            if deb_date is None:
                continue
            delta = abs((ref_date - deb_date).days)
            if delta <= 7 and delta < best_delta:
                best_delta = delta
                best_deb = deb_idx
        if best_deb >= 0:
            used_debits.add(best_deb)
            deb_it = items[best_deb]
            ref_it["confidence"] = "medium"
            ref_it["reason"] = (
                f"Estorno/devolução compatível com débito de {_fmt_dm(deb_it.get('effective_date', ''))} "
                f"({deb_it.get('target_name') or deb_it.get('description')}) — revise para evitar duplicidade"
            )
            if deb_it.get("confidence") == "low":
                deb_it["confidence"] = "medium"
            deb_it["reason"] = (
                f"Possui estorno/devolução em {_fmt_dm(ref_it.get('effective_date', ''))} — confirme se deve ignorar"
            )


def _pair_self_transfers(items: list[dict[str, Any]]) -> None:
    """Pairs an outflow (-X) and inflow (+X) of the exact same amount within +/-3 days
    across different banks (or matching Pix/transfer movements) when compatible counterparties
    exist, never overwriting high-confidence registered expenses/incomes or unrelated third parties."""
    def _parse_iso(d: str) -> date | None:
        try:
            return date.fromisoformat(d[:10])
        except ValueError:
            return None

    def _fmt_dm(d: str) -> str:
        return f"{d[8:10]}/{d[5:7]}" if len(d) >= 10 else d

    def _is_transfer_like(it: dict[str, Any]) -> bool:
        if it.get("target_type") == "transfer":
            return True
        nd = norm_text(it.get("description") or "")
        return any(k in nd for k in ("pix", "transf", "ted", "doc"))

    def _is_protected(it: dict[str, Any]) -> bool:
        if it.get("reason") == "Aprendido de importação anterior":
            return True
        if it.get("target_type") in ("card_payment", "investment_deposit", "investment_withdraw"):
            return True
        if it.get("target_type") in ("expense", "income") and it.get("confidence") == "high":
            return True
        return False

    def _counterparties_compatible(out_it: dict[str, Any], in_it: dict[str, Any]) -> bool:
        if out_it.get("target_type") == "transfer" or in_it.get("target_type") == "transfer":
            return True
        t1 = tokens(out_it.get("merchant_key") or out_it.get("description") or "")
        t2 = tokens(in_it.get("merchant_key") or in_it.get("description") or "")
        if not t1 or not t2:
            return True
        return bool(t1 & t2)

    used_in: set[int] = set()
    for out_idx, out_it in enumerate(items):
        if _is_protected(out_it):
            continue
        out_amt = int(out_it.get("amount_cents") or 0)
        if out_amt >= 0 or not _is_transfer_like(out_it):
            continue
        out_date = _parse_iso(out_it.get("effective_date") or "")
        if out_date is None:
            continue
        out_bank = _short_institution(out_it.get("bank") or "")

        best_in_idx = -1
        best_delta = 999
        for in_idx, in_it in enumerate(items):
            if in_idx == out_idx or in_idx in used_in:
                continue
            if _is_protected(in_it):
                continue
            in_amt = int(in_it.get("amount_cents") or 0)
            if in_amt <= 0 or in_amt != abs(out_amt) or not _is_transfer_like(in_it):
                continue
            in_date = _parse_iso(in_it.get("effective_date") or "")
            if in_date is None:
                continue
            delta = abs((in_date - out_date).days)
            if delta > 3:
                continue
            in_bank = _short_institution(in_it.get("bank") or "")
            # Pair if across different banks with compatible counterparties OR either side was
            # already confirmed as a self-transfer by holder_name.
            cross_bank = bool(out_bank and in_bank and out_bank != in_bank)
            already_self = out_it.get("target_type") == "transfer" or in_it.get("target_type") == "transfer"
            if (already_self or (cross_bank and _counterparties_compatible(out_it, in_it))) and delta < best_delta:
                best_delta = delta
                best_in_idx = in_idx

        if best_in_idx >= 0:
            used_in.add(best_in_idx)
            in_it = items[best_in_idx]
            b1 = out_it.get("bank") or "Conta origem"
            b2 = in_it.get("bank") or "Conta destino"
            note = f"Transferência entre contas próprias ({b1} ↔ {b2} em {_fmt_dm(out_it.get('effective_date', ''))})"
            for side in (out_it, in_it):
                side["target_type"] = "transfer"
                side["category"] = ""
                side["confidence"] = "high"
                side["reason"] = note


def _reconcile_card_payments(items: list[dict[str, Any]]) -> None:
    """Keeps lump-sum card payments as card_payment when itemized invoice purchases for that
    issuer/month are already imported (including cross-bank bill payments, e.g. paying a
    Nubank invoice from an Itaú checking account), and promotes checking-account invoice
    payments to expense ('Fatura do cartão ...') when no itemized invoice was imported."""
    itemized_bank_months: set[tuple[str, str]] = set()
    for it in items:
        pm = norm_text(it.get("payment_method") or "")
        if pm.startswith("cartao") and it.get("target_type") == "expense":
            b = _short_institution(it.get("bank") or "")
            m = str(it.get("month") or "")
            if b and m:
                itemized_bank_months.add((b, m))

    def _prev_month(ym: str) -> str:
        if len(ym) != 7 or ym[4] != "-":
            return ""
        y, m = int(ym[:4]), int(ym[5:7])
        if m == 1:
            return f"{y - 1:04d}-12"
        return f"{y:04d}-{m - 1:02d}"

    for it in items:
        if it.get("target_type") != "card_payment":
            continue
        if it.get("reason") == "Aprendido de importação anterior":
            continue
        amt = int(it.get("amount_cents") or 0)
        if amt > 0:
            # Credit entry inside the invoice PDF acknowledging payment
            it["reason"] = "Crédito de pagamento de fatura (evita duplicidade)"
            continue
        payer_bank = _short_institution(it.get("bank") or "")
        mentioned_issuer = _short_institution(canonical_bank_name(it.get("description") or "", strict=True))
        candidate_issuers = [x for x in (mentioned_issuer, payer_bank) if x]
        m = str(it.get("month") or "")
        prev_m = _prev_month(m)
        has_itemized = any(
            (iss, m) in itemized_bank_months or (iss, prev_m) in itemized_bank_months
            for iss in candidate_issuers
        )
        if has_itemized:
            it["reason"] = "Pagamento de fatura (itens já detalhados na fatura importada)"
            continue
        # No itemized invoice imported for this issuer/month -> promote to expense!
        last4 = _extract_card_last4(it.get("description") or "")
        issuer_label = (canonical_bank_name(it.get("description") or "", strict=True) or it.get("bank") or "").strip()
        if last4:
            exp_name = f"Fatura do cartão {last4}"
        elif issuer_label:
            exp_name = f"Fatura do cartão {issuer_label}"
        else:
            exp_name = "Fatura do cartão"
        it["target_type"] = "expense"
        it["target_name"] = exp_name
        it["category"] = "Unexpected"
        it["confidence"] = "high"
        it["reason"] = "Pagamento de fatura (sem fatura detalhada importada)"
