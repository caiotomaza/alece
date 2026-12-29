<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { apiFetch, copyText } from "../../finance";
import { getActiveApiBase } from "../../lib/connection";
import { AppError } from "../../lib/errors";
import ErrorCard from "../../components/ErrorCard.vue";
import {
  AlertTriangle,
  CheckCircle2,
  Download,
  ExternalLink,
  Info,
  RefreshCw,
  ShieldCheck,
} from "lucide-vue-next";

type UpdateState = {
  status: string;
  percent: number;
  target_version: string;
  message: string;
  updated_at: string;
};

type PreFlightSummary = {
  ok: boolean;
  db_integrity: string;
  storage_writable: boolean;
  backup_count: number;
  checked_at: string;
  issues?: string[];
};

type UpdateStatus = {
  current_version: string;
  runtime_mode?: "windows-desktop" | "linux-appimage" | "docker-nas";
  supports_auto_update?: boolean;
  docker_image?: string;
  auto_update: boolean;
  last_checked_at: string;
  latest_version: string;
  latest_url: string;
  asset_name: string;
  asset_url: string;
  update_available: boolean;
  state: UpdateState;
  preflight?: PreFlightSummary;
};

const status = ref<UpdateStatus>({
  current_version: "dev",
  runtime_mode: "windows-desktop",
  supports_auto_update: true,
  auto_update: false,
  last_checked_at: "",
  latest_version: "",
  latest_url: "",
  asset_name: "",
  asset_url: "",
  update_available: false,
  state: { status: "idle", percent: 0, target_version: "", message: "", updated_at: "" },
});

const nasApiEndpoint = computed(() => {
  const remoteBase = getActiveApiBase();
  if (remoteBase) return remoteBase;
  if (typeof window === "undefined") return "";
  return window.location.origin;
});
const copiedApiUrl = ref(false);
let copyTimer: number | null = null;
async function copyNasApiUrl() {
  const ok = await copyText(nasApiEndpoint.value);
  if (ok) {
    copiedApiUrl.value = true;
    if (copyTimer !== null) window.clearTimeout(copyTimer);
    copyTimer = window.setTimeout(() => {
      copiedApiUrl.value = false;
      copyTimer = null;
    }, 2000);
  } else {
    setMessage("error", "Não foi possível copiar o endereço automaticamente.");
  }
}

onUnmounted(() => {
  if (copyTimer !== null) {
    window.clearTimeout(copyTimer);
    copyTimer = null;
  }
});

const busy = ref(false);
const notice = ref("");
const noticeKind = ref<"success" | "warning" | "info" | "error">("info");
const error = ref<unknown>(null);

const runtimeLabel = computed(() => {
  switch (status.value.runtime_mode) {
    case "docker-nas":
      return "NAS / Docker (AMD64)";
    case "linux-appimage":
      return "Linux Desktop (AppImage)";
    default:
      return "Windows Desktop (local)";
  }
});

const isDockerNAS = computed(() => status.value.runtime_mode === "docker-nas");
const isLinuxAppImage = computed(() => status.value.runtime_mode === "linux-appimage");

function setMessage(kind: "success" | "warning" | "info" | "error", text: string) {
  noticeKind.value = kind;
  notice.value = text;
}

function formatDate(iso: string) {
  if (!iso) return "Nunca verificado";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString("pt-BR");
}

async function load() {
  error.value = null;
  try {
    const res = await apiFetch("/api/update/status");
    if (!res.ok) {
      throw new AppError(
        (await res.text()).trim() || "Não foi possível carregar o status de atualização.",
        { status: res.status, endpoint: "/api/update/status" },
      );
    }
    status.value = await res.json();
  } catch (e) {
    error.value = e;
  }
}

async function toggleAutoUpdate(event: Event) {
  if (busy.value) return;
  const input = event.target as HTMLInputElement;
  const checked = input.checked;
  busy.value = true;
  notice.value = "";
  error.value = null;
  try {
    const res = await apiFetch("/api/update/settings", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ auto_update: checked }),
    });
    if (!res.ok) {
      throw new AppError((await res.text()).trim() || "Falha ao salvar preferência.", {
        status: res.status,
        endpoint: "/api/update/settings",
      });
    }
    status.value = await res.json();
    setMessage(
      "info",
      checked
        ? "Consulta automática ativada: em segundo plano, o ALECE consultará o GitHub (caiotomaza/alece) para verificar novas versões."
        : "Consulta automática desativada. O ALECE não fará consultas ao GitHub em segundo plano.",
    );
  } catch (e) {
    input.checked = status.value.auto_update;
    error.value = e;
  } finally {
    busy.value = false;
  }
}

async function checkNow() {
  if (busy.value) return;
  busy.value = true;
  notice.value = "";
  error.value = null;
  try {
    const res = await apiFetch("/api/update/check", { method: "POST" });
    if (!res.ok) {
      const msg = (await res.text()).trim();
      if (/nenhuma release/i.test(msg) || res.status === 404) {
        setMessage("warning", "Não encontramos nenhuma release disponível no GitHub.");
        return;
      }
      throw new AppError(msg || "Não foi possível verificar atualizações.", {
        status: res.status,
        endpoint: "/api/update/check",
      });
    }
    status.value = await res.json();
    if (status.value.update_available) {
      setMessage("info", `Nova versão disponível: ${status.value.latest_version}.`);
    } else if (status.value.latest_version) {
      setMessage("success", "Você já está com a versão mais recente do Alece.");
    } else {
      setMessage("warning", "Não encontramos nenhuma release disponível no GitHub.");
    }
  } catch (e) {
    const msg = (e as Error).message || "";
    if (/nenhuma release/i.test(msg)) {
      setMessage("warning", "Não encontramos nenhuma release disponível no GitHub.");
    } else {
      error.value = e;
    }
  } finally {
    busy.value = false;
  }
}

onMounted(load);
</script>

<template>
  <section class="settings-card">
    <div class="card-head">
      <h2>Atualização</h2>
      <div class="bar" style="gap: 8px">
        <span class="badge" :class="status.update_available ? 'accent' : ''">
          {{
            status.update_available
              ? `Disponível: ${status.latest_version}`
              : `Versão ${status.current_version}`
          }}
        </span>
        <button
          type="button"
          class="primary"
          :disabled="busy"
          @click="checkNow"
        >
          <RefreshCw :size="15" aria-hidden="true" />
          Verificar agora
        </button>
      </div>
    </div>

    <template v-if="status.supports_auto_update !== false">
      <label style="display: flex; align-items: center; gap: 10px; margin: 4px 0; cursor: pointer">
        <input
          type="checkbox"
          :checked="status.auto_update"
          :disabled="busy"
          @change="toggleAutoUpdate"
        />
        <span>Verificar novas versões automaticamente no GitHub (desativado por padrão)</span>
      </label>
      <p class="muted">
        Por padrão, o ALECE não faz nenhuma conexão externa em segundo plano. Ao ativar
        esta opção, você autoriza o aplicativo a consultar o repositório oficial no GitHub
        (<code>github.com/caiotomaza/alece</code>) em segundo plano para verificar e
        preparar atualizações.
      </p>
    </template>

    <p v-else-if="isLinuxAppImage" class="muted">
      No Linux, você tem controle visual completo sobre as atualizações do
      <strong>AppImage</strong>. Ao surgir uma nova versão, baixe o pacote oficial e
      atualize diretamente pelo <strong>GearLever</strong> ou seu gerenciador de AppImage.
    </p>

    <p v-else-if="isDockerNAS" class="muted">
      Em modo <strong>NAS / Docker (AMD64)</strong>, as atualizações são distribuídas via
      Docker Hub (<code>{{ status.docker_image || "caiotomaz/alece:latest" }}</code>).
      Atualize a imagem pelo painel do seu NAS (ZimaOS / CasaOS) ou via
      <code>docker compose pull && docker compose up -d</code> preservando o volume
      <code>/data</code>.
    </p>

    <div class="table-wrap">
      <table>
        <thead>
          <tr>
            <th>Item</th>
            <th>Valor</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td data-label="Item">Ambiente de execução</td>
            <td data-label="Valor">{{ runtimeLabel }}</td>
          </tr>
          <tr>
            <td data-label="Item">Versão instalada</td>
            <td data-label="Valor"><code>{{ status.current_version }}</code></td>
          </tr>
          <tr>
            <td data-label="Item">Última versão no GitHub</td>
            <td data-label="Valor">
              <code v-if="status.latest_version">{{ status.latest_version }}</code>
              <span v-else class="muted">—</span>
            </td>
          </tr>
          <tr v-if="isDockerNAS && nasApiEndpoint">
            <td data-label="Item">URL da API (cliente desktop)</td>
            <td data-label="Valor">
              <div style="display: inline-flex; align-items: center; gap: 8px; flex-wrap: wrap">
                <code>{{ nasApiEndpoint }}</code>
                <button type="button" class="secondary" style="padding: 4px 10px; font-size: 0.82rem" @click="copyNasApiUrl">
                  {{ copiedApiUrl ? "Copiado" : "Copiar URL" }}
                </button>
              </div>
            </td>
          </tr>
          <tr v-if="isDockerNAS && status.docker_image">
            <td data-label="Item">Imagem Docker (AMD64)</td>
            <td data-label="Valor"><code>{{ status.docker_image }}</code></td>
          </tr>
          <tr>
            <td data-label="Item">Última verificação</td>
            <td data-label="Valor">{{ formatDate(status.last_checked_at) }}</td>
          </tr>
          <tr v-if="status.preflight">
            <td data-label="Item">Check-up do sistema</td>
            <td data-label="Valor">
              <span class="preflight-pill" :class="status.preflight.ok ? 'ok' : 'warn'">
                <ShieldCheck v-if="status.preflight.ok" :size="15" aria-hidden="true" />
                <AlertTriangle v-else :size="15" aria-hidden="true" />
                {{
                  status.preflight.ok
                    ? `Saudável · SQLite OK · ${status.preflight.backup_count} backup(s)`
                    : `Atenção: ${(status.preflight.issues || []).join('; ')}`
                }}
              </span>
            </td>
          </tr>
          <tr>
            <td data-label="Item">Documentação oficial</td>
            <td data-label="Valor">
              <a
                href="https://caiotomaza.github.io/projetos/alece/documentacao/"
                target="_blank"
                rel="noopener noreferrer"
                style="display: inline-flex; align-items: center; gap: 6px; color: var(--green); text-decoration: none; font-weight: 500; overflow-wrap: anywhere"
              >
                caiotomaza.github.io/projetos/alece/documentacao
                <ExternalLink :size="14" aria-hidden="true" />
              </a>
            </td>
          </tr>
          <tr>
            <td data-label="Item">Link do repositório</td>
            <td data-label="Valor">
              <a
                href="https://github.com/caiotomaza/alece"
                target="_blank"
                rel="noopener noreferrer"
                style="display: inline-flex; align-items: center; gap: 6px; color: var(--green); text-decoration: none; font-weight: 500; overflow-wrap: anywhere"
              >
                github.com/caiotomaza/alece
                <ExternalLink :size="14" aria-hidden="true" />
              </a>
            </td>
          </tr>
          <tr v-if="status.state?.status === 'updating'">
            <td data-label="Item">Andamento</td>
            <td data-label="Valor">
              Atualizando para <code>{{ status.state.target_version }}</code> —
              {{ status.state.percent }}%
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div v-if="status.update_available && (status.asset_url || status.latest_url)" class="bar left-actions">
      <a
        v-if="status.asset_url"
        class="button-link"
        :href="status.asset_url"
        target="_blank"
        rel="noopener noreferrer"
      >
        <Download :size="15" style="margin-right: 6px" aria-hidden="true" />
        Baixar {{ status.asset_name || "nova versão" }}
      </a>
      <a
        v-if="status.latest_url"
        class="button-link"
        :href="status.latest_url"
        target="_blank"
        rel="noopener noreferrer"
      >
        <ExternalLink :size="15" style="margin-right: 6px" aria-hidden="true" />
        Ver release no GitHub
      </a>
    </div>

    <ErrorCard
      v-if="error"
      :error="error"
      variant="banner"
      dismissible
      @dismiss="error = null"
      @retry="checkNow"
    />
    <p v-if="notice" class="update-message" :class="noticeKind" role="status">
      <CheckCircle2 v-if="noticeKind === 'success'" :size="18" aria-hidden="true" />
      <AlertTriangle v-else-if="noticeKind === 'warning' || noticeKind === 'error'" :size="18" aria-hidden="true" />
      <Info v-else :size="18" aria-hidden="true" />
      <span>{{ notice }}</span>
    </p>
  </section>
</template>

<style scoped>
.preflight-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-weight: 500;
}
.preflight-pill.ok {
  color: var(--green);
}
.preflight-pill.warn {
  color: var(--warn);
}
.update-message {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  margin-top: 12px;
  padding: 10px 14px;
  border-radius: var(--radius-popover);
  border-left: none;
  font-weight: 500;
}
.update-message.success {
  color: var(--green);
  background: color-mix(in srgb, var(--green) 10%, transparent);
}
.update-message.warning {
  color: var(--warn);
  background: color-mix(in srgb, var(--warn) 14%, transparent);
}
.update-message.error {
  color: var(--danger);
  background: color-mix(in srgb, var(--danger) 10%, transparent);
}
.update-message.info {
  color: var(--text);
  background: var(--surface-alt);
}
.update-message svg {
  flex-shrink: 0;
}
</style>
