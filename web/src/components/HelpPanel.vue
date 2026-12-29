<script setup lang="ts">
import { ref } from "vue";
import { Globe, BookOpen, Mail, ExternalLink } from "lucide-vue-next";

defineEmits<{ close: [] }>();

const FEEDBACK_EMAIL = "caiotomazas@proton.me";
const REPO_URL = "https://github.com/caiotomaza/alece";
const SITE_URL = "https://caiotomaza.github.io/projetos/alece/";
const DOCS_URL = "https://caiotomaza.github.io/projetos/alece/documentacao/";

const showFeedback = ref(false);

const questions: [string, string][] = [
  [
    "Como começar a usar o ALECE?",
    "Crie seu primeiro perfil financeiro, informe os saldos atuais das suas contas em Visão geral → Ver saldos e registre a renda da competência ou importe seus extratos em Movimentações → Análises.",
  ],
  [
    "Qual a diferença entre saldo atual (posição) e renda ou despesas (fluxo)?",
    "O saldo atual mostra quanto existe hoje nas contas; renda e despesas representam o fluxo do mês. Ao pagar uma conta, o saldo cai e a pendência diminui na mesma proporção, mantendo a projeção de saldo livre consistente sem somar o salário em duplicidade.",
  ],
  [
    "Como funciona a importação de extratos e o salvamento em rascunho?",
    "Em Movimentações → Análises, envie extratos em PDF (inclusive protegidos por senha), OFX, CSV ou XLSX. O ALECE classifica e agrupa lançamentos automaticamente, salva seus ajustes de forma contínua em rascunho sem aplicar na base antes da confirmação e permite buscar por nome, descrição, banco, valor ou data — inclusive nos itens individuais mesclados.",
  ],
  [
    "Como os gastos de cartão de crédito evitam duplicidade?",
    "Compras no cartão entram como consumo na competência da compra ou parcela. Ao quitar a fatura, o sistema registra uma liquidação financeira (saída de caixa e baixa do passivo) sem contar o mesmo gasto duas vezes.",
  ],
  [
    "Qual a diferença entre usar Este computador e Servidor NAS?",
    "No aplicativo desktop, Este computador usa a base SQLite local 100% offline sem abrir portas de rede. Já Servidor NAS conecta o mesmo aplicativo a uma instância do ALECE em Docker na sua rede doméstica direto pela tela de login.",
  ],
  [
    "Como trocar ou criar outro perfil financeiro?",
    "Use o menu Perfis na base da barra lateral para alternar entre perfis individuais, abrir Todos os perfis ou criar um novo perfil (administrador). Cada perfil mantém contas, despesas, metas e permissões próprias.",
  ],
  [
    "Como funcionam os backups automáticos e a restauração?",
    "O ALECE gera backups diários automáticos em arquivo .zip verificado por SHA-256 mantendo os últimos 3 dias. Em Configurações → Backup, você pode baixar cópias sob demanda ou restaurar um backup anterior com cópia preventiva automática antes da troca.",
  ],
  [
    "Como acompanhar o tema do dispositivo ou recuperar minha senha?",
    "Para o tema, abra o menu do seu usuário → Configurações e escolha Sistema, Claro ou Escuro. Se esquecer a senha, use Esqueci minha senha na tela de login com seu e-mail e um dos 6 códigos de recuperação de uso único (novos códigos podem ser gerados em Configurações → Conta).",
  ],
  [
    "Os meus dados saem do meu computador?",
    "Não. O banco SQLite, os rascunhos de análise, os backups e o processamento de extratos ficam inteiramente no seu dispositivo (ou no seu próprio NAS). Não há telemetria, e avisos por Gmail ou checagem de atualizações são opcionais e começam desligados.",
  ],
];
</script>

<template>
  <header class="help-head">
    <h2 id="help-title">Ajuda e feedback</h2>
  </header>

  <nav class="help-tabs" aria-label="Ajuda e feedback">
    <button
      type="button"
      :aria-pressed="!showFeedback"
      @click="showFeedback = false"
    >
      Ajuda
    </button>
    <button
      type="button"
      :aria-pressed="showFeedback"
      @click="showFeedback = true"
    >
      Feedback
    </button>
  </nav>

  <div v-if="showFeedback" class="feedback-links">
    <p>
      Conte o que aconteceu e como podemos melhorar. Remova dados pessoais,
      senhas, códigos e informações financeiras antes de enviar.
    </p>
    <a
      :href="`mailto:${FEEDBACK_EMAIL}?subject=Feedback%20ALECE`"
      class="feedback-link"
    >
      <Mail :size="16" aria-hidden="true" />
      <span>Enviar e-mail para {{ FEEDBACK_EMAIL }}</span>
    </a>
    <a
      :href="`${REPO_URL}/issues`"
      rel="noopener noreferrer"
      target="_blank"
      class="feedback-link"
    >
      <ExternalLink :size="16" aria-hidden="true" />
      <span>Abrir ou comentar em uma issue no GitHub</span>
    </a>
    <small>Os comentários no repositório são públicos.</small>
  </div>

  <div v-else class="faq-body">
    <h3>Perguntas frequentes</h3>
    <details v-for="[q, a] in questions" :key="q">
      <summary>{{ q }}</summary>
      <p>{{ a }}</p>
    </details>
  </div>

  <footer class="help-footer">
    <span>ALECE · GPL-3.0-only</span>
    <div class="project-links">
      <a
        :href="SITE_URL"
        target="_blank"
        rel="noopener noreferrer"
        aria-label="Site do ALECE"
        title="Site do ALECE"
      >
        <Globe :size="16" aria-hidden="true" />
      </a>
      <a
        :href="DOCS_URL"
        target="_blank"
        rel="noopener noreferrer"
        aria-label="Documentação do ALECE"
        title="Documentação do ALECE"
      >
        <BookOpen :size="16" aria-hidden="true" />
      </a>
      <a
        :href="REPO_URL"
        target="_blank"
        rel="noopener noreferrer"
        aria-label="Repositório do ALECE no GitHub (nova aba)"
        title="GitHub"
      >
        <svg
          viewBox="0 0 24 24"
          width="16"
          height="16"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path
            d="M8 20c0-2 0-3 1-4-4-1-6-3-6-6 0-2 .8-3.6 2-4.7-.2-1.4 0-2.5.5-3.3C7 2 8.6 3 9.5 4a10 10 0 0 1 5 0C15.4 3 17 2 18.5 2c.5.8.7 1.9.5 3.3A6 6 0 0 1 21 10c0 3-2 5-6 6 1 1 1 2 1 4v2 M8 20C5 20 5 17 3 17 M8 20v2"
          />
        </svg>
      </a>
    </div>
  </footer>
  <div class="bar">
    <button class="primary" @click="$emit('close')">Fechar</button>
  </div>
</template>
