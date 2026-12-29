<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { apiFetch, copyText } from "../../finance";
import { getActiveApiBase } from "../../lib/connection";
import { AppError } from "../../lib/errors";
import ErrorCard from "../../components/ErrorCard.vue";
import {
  Check,
  Copy,
  RefreshCw,
  Server,
  ShieldBan,
  ShieldCheck,
  Trash2,
} from "lucide-vue-next";

type ClientSession = {
  session_id: string;
  user_id: string;
  display_name: string;
  username: string;
  role: string;
  ip_address: string;
  client_os: string;
  client_app: string;
  created_at: number;
  last_seen_at: number;
  blocked_at?: number | null;
  status: "connected" | "offline" | "blocked";
  is_current: boolean;
};

type HostingStatus = {
  runtime_mode: string;
  server_urls: string[];
  connections: ClientSession[];
};

const loading = ref(false);
const busyId = ref("");
const error = ref<unknown>(null);
const notice = ref("");
const copiedUrl = ref("");
const data = ref<HostingStatus>({
  runtime_mode: "docker-nas",
  server_urls: [],
  connections: [],
});

const primaryUrl = computed(() => {
  const fromServer = data.value.server_urls?.[0];
  if (fromServer) return fromServer;
  const remoteBase = getActiveApiBase();
  if (remoteBase) return remoteBase;
  if (typeof window !== "undefined") return window.location.origin;
  return "";
});

const extraUrls = computed(() =>
  (data.value.server_urls || []).filter((u) => u && u !== primaryUrl.value),
);

function formatLastSeen(unixSeconds: number): string {
  if (!unixSeconds) return "—";
  const d = new Date(unixSeconds * 1000);
  return d.toLocaleString("pt-BR", {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

function statusLabel(st: ClientSession["status"]): string {
  if (st === "connected") return "Conectado";
  if (st === "blocked") return "Bloqueado";
  return "Offline";
}

let copyTimer: number | null = null;

async function copyUrl(url: string) {
  if (!url) return;
  error.value = null;
  const ok = await copyText(url);
  if (ok) {
    copiedUrl.value = url;
    if (copyTimer !== null) window.clearTimeout(copyTimer);
    copyTimer = window.setTimeout(() => {
      if (copiedUrl.value === url) copiedUrl.value = "";
      copyTimer = null;
    }, 2000);
  } else {
    error.value = new AppError("Não foi possível copiar o endereço automaticamente.");
  }
}

onUnmounted(() => {
  if (copyTimer !== null) {
    window.clearTimeout(copyTimer);
    copyTimer = null;
  }
});

async function load() {
  loading.value = true;
  error.value = null;
  try {
    const res = await apiFetch("/api/hosting/status");
    if (!res.ok) {
      throw new AppError(
        (await res.text()).trim() || "Não foi possível carregar dados de hospedagem.",
        { status: res.status, endpoint: "/api/hosting/status" },
      );
    }
    data.value = (await res.json()) as HostingStatus;
  } catch (e: unknown) {
    error.value = e;
  } finally {
    loading.value = false;
  }
}

async function toggleBlock(conn: ClientSession) {
  if (conn.is_current || busyId.value) return;
  busyId.value = conn.session_id;
  error.value = null;
  notice.value = "";
  const nextBlocked = conn.status !== "blocked";
  try {
    const res = await apiFetch("/api/hosting/session/block", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        session_id: conn.session_id,
        blocked: nextBlocked,
      }),
    });
    if (!res.ok) {
      throw new AppError(
        (await res.text()).trim() || "Não foi possível alterar o bloqueio.",
        { status: res.status, endpoint: "/api/hosting/session/block" },
      );
    }
    notice.value = nextBlocked
      ? `Acesso bloqueado para ${conn.display_name} (${conn.ip_address}).`
      : `Acesso desbloqueado para ${conn.display_name} (${conn.ip_address}).`;
    await load();
  } catch (e: unknown) {
    error.value = e;
  } finally {
    busyId.value = "";
  }
}

async function removeSession(conn: ClientSession) {
  if (conn.is_current || busyId.value) return;
  busyId.value = conn.session_id;
  error.value = null;
  notice.value = "";
  try {
    const res = await apiFetch("/api/hosting/session/remove", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ session_id: conn.session_id }),
    });
    if (!res.ok) {
      throw new AppError(
        (await res.text()).trim() || "Não foi possível remover o registro.",
        { status: res.status, endpoint: "/api/hosting/session/remove" },
      );
    }
    notice.value = `Conexão de ${conn.display_name} removida.`;
    await load();
  } catch (e: unknown) {
    error.value = e;
  } finally {
    busyId.value = "";
  }
}

onMounted(load);
</script>

<template>
  <section class="settings-card">
    <div class="hosting-head">
      <div>
        <h2>Hospedagem</h2>
        <p>
          Copie o endereço abaixo e cole na opção <strong>Servidor NAS</strong> dos
          aplicativos desktop (Windows ou Linux) para conectar à mesma base de dados.
        </p>
      </div>
      <button type="button" :disabled="loading" @click="load">
        <RefreshCw :size="15" :class="{ spin: loading }" aria-hidden="true" />
        Atualizar
      </button>
    </div>

    <div class="hosting-url-box">
      <div class="hosting-url-meta">
        <Server :size="16" aria-hidden="true" />
        <span>URL do servidor para clientes</span>
      </div>
      <div class="hosting-url-row">
        <code>{{ primaryUrl || "—" }}</code>
        <button
          type="button"
          class="primary"
          :disabled="!primaryUrl"
          @click="copyUrl(primaryUrl)"
        >
          <Check v-if="copiedUrl === primaryUrl" :size="15" aria-hidden="true" />
          <Copy v-else :size="15" aria-hidden="true" />
          {{ copiedUrl === primaryUrl ? "Copiado" : "Copiar URL" }}
        </button>
      </div>
      <div v-if="extraUrls.length" class="hosting-alt-urls">
        <small>Endereços alternativos na rede local:</small>
        <div class="hosting-alt-list">
          <button
            v-for="u in extraUrls"
            :key="u"
            type="button"
            class="hosting-alt-chip"
            :title="`Copiar ${u}`"
            @click="copyUrl(u)"
          >
            <code>{{ u }}</code>
            <Check v-if="copiedUrl === u" :size="13" aria-hidden="true" />
            <Copy v-else :size="13" aria-hidden="true" />
          </button>
        </div>
      </div>
    </div>

    <ErrorCard
      v-if="error"
      :error="error"
      variant="banner"
      dismissible
      @dismiss="error = null"
      @retry="load"
    />
    <p v-if="notice" class="hosting-msg is-ok">{{ notice }}</p>

    <div class="hosting-subhead">
      <h3>Conexões e dispositivos</h3>
      <small>{{ data.connections.length }} sessão(ões) registrada(s)</small>
    </div>

    <div class="table-wrap">
      <table>
        <thead>
          <tr>
            <th>Usuário</th>
            <th>IP</th>
            <th>Sistema</th>
            <th>Cliente</th>
            <th>Última atividade</th>
            <th>Status</th>
            <th>Ações</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="!data.connections.length">
            <td colspan="7">Nenhuma conexão registrada no momento.</td>
          </tr>
          <tr v-for="conn in data.connections" :key="conn.session_id">
            <td data-label="Usuário">
              <strong>{{ conn.display_name }}</strong>
              <small v-if="conn.is_current" class="hosting-self-tag">Atual</small>
              <div class="hosting-user-sub">@{{ conn.username }}</div>
            </td>
            <td data-label="IP"><code>{{ conn.ip_address }}</code></td>
            <td data-label="Sistema">{{ conn.client_os }}</td>
            <td data-label="Cliente">{{ conn.client_app }}</td>
            <td data-label="Última atividade">{{ formatLastSeen(conn.last_seen_at) }}</td>
            <td data-label="Status">
              <span class="hosting-status" :class="`is-${conn.status}`">
                {{ statusLabel(conn.status) }}
              </span>
            </td>
            <td data-label="Ações">
              <div class="row-actions" v-if="!conn.is_current">
                <button
                  type="button"
                  :disabled="busyId === conn.session_id"
                  :title="conn.status === 'blocked' ? 'Desbloquear conexão' : 'Bloquear conexão'"
                  :aria-label="conn.status === 'blocked' ? 'Desbloquear conexão' : 'Bloquear conexão'"
                  @click="toggleBlock(conn)"
                >
                  <ShieldCheck v-if="conn.status === 'blocked'" :size="17" aria-hidden="true" />
                  <ShieldBan v-else :size="17" aria-hidden="true" />
                </button>
                <button
                  type="button"
                  class="danger"
                  :disabled="busyId === conn.session_id"
                  title="Remover registro de conexão"
                  aria-label="Remover registro de conexão"
                  @click="removeSession(conn)"
                >
                  <Trash2 :size="17" aria-hidden="true" />
                </button>
              </div>
              <span v-else class="hosting-user-sub">—</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>

<style scoped>
.hosting-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.hosting-head h2 {
  margin: 0 0 4px;
}
.hosting-head p {
  margin: 0;
}
.hosting-url-box {
  display: grid;
  gap: 10px;
  padding: 14px 16px;
  border: 1px solid var(--table-line, var(--line));
  border-radius: var(--radius-control);
  background: var(--bg);
}
.hosting-url-meta {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  font-weight: 600;
  color: var(--muted);
}
.hosting-url-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.hosting-url-row code {
  font-size: 14px;
  font-weight: 600;
  color: var(--text);
  word-break: break-all;
}
.hosting-alt-urls {
  display: grid;
  gap: 6px;
  padding-top: 8px;
  border-top: 1px solid var(--table-line, var(--divider));
}
.hosting-alt-list {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.hosting-alt-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  font-size: 12px;
}
.hosting-subhead {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
  margin-top: 4px;
}
.hosting-subhead h3 {
  margin: 0;
  font-size: 15px;
}
.hosting-user-sub {
  font-size: 12px;
  color: var(--muted);
}
.hosting-self-tag {
  display: inline-block;
  margin-left: 6px;
  padding: 1px 6px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 600;
  background: color-mix(in srgb, var(--green) 16%, transparent);
  color: var(--green);
}
.hosting-status {
  display: inline-flex;
  align-items: center;
  padding: 3px 9px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 600;
}
.hosting-status.is-connected {
  background: color-mix(in srgb, var(--green) 18%, transparent);
  color: var(--green);
}
.hosting-status.is-offline {
  background: color-mix(in srgb, var(--muted) 16%, transparent);
  color: var(--muted);
}
.hosting-status.is-blocked {
  background: color-mix(in srgb, var(--danger) 18%, transparent);
  color: var(--danger);
}
.hosting-msg {
  margin: 0;
  font-size: 13px;
}
.hosting-msg.is-error {
  color: var(--danger);
}
.hosting-msg.is-ok {
  color: var(--green);
}
</style>
