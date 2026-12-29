<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref, watch } from "vue";
import {
  AlertTriangle,
  Download,
  Eye,
  EyeOff,
  FolderOpen,
  RefreshCw,
  RotateCcw,
  ShieldCheck,
} from "lucide-vue-next";
import { apiFetch } from "../../finance";
import { AppError } from "../../lib/errors";
import DeleteDialog from "../../components/DeleteDialog.vue";
import ErrorCard from "../../components/ErrorCard.vue";
import SortTh from "../../components/SortTh.vue";
import { createSortState, sortRows, toggleSort, type SortType } from "../../lib/tableSort";

type AutoBackupItem = {
  name: string;
  date: string;
  size_bytes: number;
  modified_at: string;
};

const props = defineProps<{
  runtimeMode?: string;
}>();

const emit = defineEmits<{
  restored: [];
  factoryReset: [];
}>();

const autoList = ref<AutoBackupItem[]>([]);
const backupSort = reactive(createSortState("date", "desc"));
const sortedAutoList = computed(() =>
  sortRows(autoList.value, backupSort, {
    date: { type: "date", get: (b) => b.date || "" },
    name: { type: "text", get: (b) => b.name || "" },
    size: { type: "number", get: (b) => b.size_bytes },
    modified: { type: "date", get: (b) => b.modified_at || "" },
  }),
);
const runtimeMode = ref<string>(props.runtimeMode || "windows-desktop");
watch(
  () => props.runtimeMode,
  (val) => {
    if (val) runtimeMode.value = val;
  },
);
const isDockerNAS = computed(() => runtimeMode.value === "docker-nas");
const busy = ref(false);
const error = ref<unknown>(null);
const notice = ref("");
const selectedFile = ref<File | null>(null);
const dragActive = ref(false);
const fileInput = ref<HTMLInputElement | null>(null);
const confirmDialog = ref<InstanceType<typeof DeleteDialog> | null>(null);
const factoryResetDialog = ref<HTMLDialogElement | null>(null);
const factoryResetPasswordInput = ref<HTMLInputElement | null>(null);
const factoryResetPassword = ref("");
const factoryResetError = ref("");
const showFactoryPassword = ref(false);

function formatSize(bytes: number) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

function formatDateTime(iso: string) {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString("pt-BR");
}

async function loadAuto() {
  try {
    const res = await apiFetch("/api/backup/auto");
    if (!res.ok) {
      throw new AppError(
        (await res.text()).trim() || "Não foi possível carregar o registro de backups.",
        { status: res.status, endpoint: "/api/backup/auto" },
      );
    }
    const modeHeader = res.headers.get("X-Alece-Runtime-Mode");
    if (modeHeader) runtimeMode.value = modeHeader;
    autoList.value = await res.json();
  } catch (e) {
    error.value = e;
  }
}

async function createManualBackup() {
  if (busy.value) return;
  busy.value = true;
  error.value = null;
  notice.value = "";
  try {
    const res = await apiFetch("/api/backup/run", { method: "POST" });
    if (!res.ok) {
      throw new AppError((await res.text()).trim() || "Falha ao gerar backup.", {
        status: res.status,
        endpoint: "/api/backup/run",
      });
    }
    const created = (await res.json()) as AutoBackupItem;
    notice.value = `Backup manual salvo: ${created.name}`;
    await loadAuto();
  } catch (e) {
    error.value = e;
  } finally {
    busy.value = false;
  }
}

async function openBackupLocation(name: string) {
  error.value = null;
  notice.value = "";
  try {
    const res = await apiFetch("/api/backup/open-location", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ name }),
    });
    if (!res.ok) {
      throw new AppError(
        (await res.text()).trim() || "Não foi possível abrir a pasta do backup.",
        { status: res.status, endpoint: "/api/backup/open-location" },
      );
    }
    const data = (await res.json().catch(() => ({}))) as { path?: string };
    notice.value = data.path ? `Pasta aberta: ${data.path}` : "Pasta de backups aberta.";
  } catch (e) {
    error.value = e;
  }
}

async function downloadNow() {
  if (busy.value) return;
  busy.value = true;
  error.value = null;
  notice.value = "";
  try {
    const res = await apiFetch("/api/backup/download");
    if (!res.ok) {
      throw new AppError((await res.text()).trim() || "Falha ao gerar backup.", {
        status: res.status,
        endpoint: "/api/backup/download",
      });
    }
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `alece-backup-${new Date().toISOString().slice(0, 10)}.zip`;
    a.click();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
    notice.value = "Backup completo (.zip) gerado e baixado.";
    await loadAuto();
  } catch (e) {
    error.value = e;
  } finally {
    busy.value = false;
  }
}

async function downloadAutoBackup(name: string) {
  if (busy.value) return;
  busy.value = true;
  error.value = null;
  notice.value = "";
  try {
    const res = await apiFetch(`/api/backup/auto/${encodeURIComponent(name)}`);
    if (!res.ok) {
      throw new AppError(
        (await res.text()).trim() || "Falha ao baixar o arquivo de backup.",
        { status: res.status, endpoint: "/api/backup/auto" },
      );
    }
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = name;
    a.click();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
    notice.value = `Backup baixado: ${name}`;
  } catch (e) {
    error.value = e;
  } finally {
    busy.value = false;
  }
}

const MAX_BACKUP_BYTES = 512 * 1024 * 1024;

function setFile(file: File | null) {
  error.value = null;
  notice.value = "";
  if (!file) {
    selectedFile.value = null;
    return;
  }
  const lower = file.name.toLowerCase();
  if (!lower.endsWith(".zip") && !lower.endsWith(".db")) {
    selectedFile.value = null;
    error.value = new AppError(
      "Formato de backup não aceito. Escolha um arquivo .zip ou .db gerado pelo ALECE.",
      { status: 415, endpoint: "/api/backup/restore" },
    );
    return;
  }
  if (file.size === 0) {
    selectedFile.value = null;
    error.value = new AppError("O arquivo de backup selecionado está vazio ou corrompido.", {
      status: 400,
      endpoint: "/api/backup/restore",
    });
    return;
  }
  if (file.size > MAX_BACKUP_BYTES) {
    selectedFile.value = null;
    error.value = new AppError("O arquivo de backup excede o limite de 512 MB.", {
      status: 413,
      endpoint: "/api/backup/restore",
    });
    return;
  }
  selectedFile.value = file;
}

function onFileChange(event: Event) {
  const input = event.target as HTMLInputElement;
  setFile(input.files?.[0] || null);
}

function onDrop(event: DragEvent) {
  dragActive.value = false;
  const file = event.dataTransfer?.files?.[0] || null;
  if (file) {
    setFile(file);
  }
}

function askRestore() {
  if (!selectedFile.value || busy.value) return;
  const file = selectedFile.value;
  confirmDialog.value?.ask(
    "Restaurar este backup completo?",
    `O arquivo "${file.name}" substituirá o banco de dados e os anexos atuais. Um backup preventivo será salvo automaticamente antes da troca, e todas as sessões serão encerradas.`,
    async () => {
      busy.value = true;
      error.value = null;
      notice.value = "";
      try {
        const bytes = await file.arrayBuffer();
        const res = await apiFetch("/api/backup/restore", {
          method: "POST",
          headers: {
            "Content-Type": "application/octet-stream",
          },
          body: bytes,
        });
        if (!res.ok) {
          throw new AppError((await res.text()).trim() || "Falha na restauração.", {
            status: res.status,
            endpoint: "/api/backup/restore",
          });
        }
        selectedFile.value = null;
        if (fileInput.value) fileInput.value.value = "";
        emit("restored");
      } catch (e) {
        error.value = e;
        throw e;
      } finally {
        busy.value = false;
      }
    },
  );
}

function openFactoryReset() {
  if (busy.value) return;
  factoryResetPassword.value = "";
  factoryResetError.value = "";
  showFactoryPassword.value = false;
  factoryResetDialog.value?.showModal();
  nextTick(() => factoryResetPasswordInput.value?.focus());
}

function closeFactoryReset() {
  if (busy.value) return;
  factoryResetPassword.value = "";
  factoryResetError.value = "";
  showFactoryPassword.value = false;
  factoryResetDialog.value?.close();
}

async function confirmFactoryReset() {
  if (busy.value) return;
  const password = factoryResetPassword.value;
  if (!password.trim()) {
    factoryResetError.value = "Informe a senha do usuário administrador.";
    factoryResetPasswordInput.value?.focus();
    return;
  }
  busy.value = true;
  factoryResetError.value = "";
  error.value = null;
  notice.value = "";
  try {
    const res = await apiFetch(
      "/api/backup/factory-reset",
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ password }),
      },
      { allowUnauthorized: true },
    );
    if (!res.ok) {
      factoryResetError.value =
        (await res.text()).trim() || "Não foi possível restaurar para o modo de fábrica.";
      factoryResetPassword.value = "";
      nextTick(() => factoryResetPasswordInput.value?.focus());
      return;
    }
    factoryResetPassword.value = "";
    factoryResetDialog.value?.close();
    try {
      localStorage.removeItem("alece_last_page");
      for (let i = localStorage.length - 1; i >= 0; i--) {
        const k = localStorage.key(i);
        if (k && k.startsWith("alece_expense_status_overrides::")) {
          localStorage.removeItem(k);
        }
      }
    } catch {
      // ignore storage errors
    }
    emit("factoryReset");
  } catch (e) {
    factoryResetError.value =
      e instanceof Error ? e.message : "Não foi possível restaurar para o modo de fábrica.";
  } finally {
    busy.value = false;
  }
}

onMounted(loadAuto);
</script>

<template>
  <div class="settings-stack">
    <section class="settings-card">
      <div class="card-head">
        <h2>Backup manual completo</h2>
        <div class="bar" style="gap: 8px">
          <button
            type="button"
            class="primary"
            :disabled="busy"
            @click="createManualBackup"
          >
            {{ busy ? "Gerando…" : "Fazer backup manual" }}
          </button>
          <button
            v-if="isDockerNAS"
            type="button"
            class="icon-btn"
            style="width: 38px; height: 38px; min-height: 38px; padding: 0"
            :disabled="busy"
            aria-label="Baixar backup manual (.zip)"
            title="Baixar backup manual (.zip)"
            @click="downloadNow"
          >
            <Download :size="17" aria-hidden="true" />
          </button>
        </div>
      </div>
      <p class="muted">
        Gera um pacote <code>.zip</code> íntegro contendo o banco de dados
        SQLite (<code>VACUUM INTO</code>), fotos de perfil/anexos, configurações
        e manifesto com hashes SHA-256.
      </p>
      <p v-if="notice" role="status">{{ notice }}</p>
      <ErrorCard
        v-if="error"
        :error="error"
        variant="banner"
        dismissible
        @dismiss="error = null"
        @retry="loadAuto"
      />
    </section>

    <section class="settings-card">
      <div class="card-head">
        <h2>Restaurar backup</h2>
      </div>
      <p class="muted">
        Arraste ou selecione um pacote <code>.zip</code> ou banco legado
        <code>.db</code> gerado pelo alece. Um backup preventivo é salvo
        automaticamente antes da troca.
      </p>
      <div
        class="dropzone-box"
        :class="{ 'drag-active': dragActive }"
        @dragover.prevent="dragActive = true"
        @dragleave="dragActive = false"
        @drop.prevent="onDrop"
      >
        <div class="dropzone-info">
          <input
            ref="fileInput"
            type="file"
            accept=".zip,.db,application/zip"
            class="sr-only"
            @change="onFileChange"
          />
          <button type="button" :disabled="busy" @click="fileInput?.click()">
            Selecionar arquivo (.zip ou .db)
          </button>
          <span class="muted">
            {{
              selectedFile
                ? selectedFile.name
                : "Arraste um arquivo .zip ou .db aqui ou clique para escolher"
            }}
          </span>
        </div>
        <button
          type="button"
          class="danger"
          :disabled="busy || !selectedFile"
          @click="askRestore"
        >
          {{ busy ? "Restaurando…" : "Restaurar backup" }}
        </button>
      </div>
    </section>

    <section class="settings-card">
      <div class="card-head">
        <h2>Registro de backups</h2>
        <button
          type="button"
          style="width: 34px; height: 34px; min-height: 34px; padding: 0; border: none; background: transparent"
          :disabled="busy"
          aria-label="Atualizar lista"
          title="Atualizar lista"
          @click="loadAuto"
        >
          <RefreshCw :size="16" aria-hidden="true" />
        </button>
      </div>
      <p class="muted">
        O alece mantém automaticamente até 3 backups: apenas o arquivo mais
        recente de cada dia, nos 3 dias mais recentes.
      </p>
      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <SortTh label="Data" column="date" type="date" :sort="backupSort" @sort="(c: string, t: SortType) => toggleSort(backupSort, c, t)" />
              <SortTh label="Arquivo" column="name" type="text" :sort="backupSort" @sort="(c: string, t: SortType) => toggleSort(backupSort, c, t)" />
              <SortTh label="Tamanho" column="size" type="number" :sort="backupSort" @sort="(c: string, t: SortType) => toggleSort(backupSort, c, t)" />
              <SortTh label="Atualizado em" column="modified" type="date" :sort="backupSort" @sort="(c: string, t: SortType) => toggleSort(backupSort, c, t)" />
              <th>Ações</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="!sortedAutoList.length">
              <td colspan="5" class="muted">
                Nenhum backup registrado ainda.
              </td>
            </tr>
            <tr v-for="item in sortedAutoList" :key="item.name">
              <td data-label="Data">{{ item.date }}</td>
              <td data-label="Arquivo"><code>{{ item.name }}</code></td>
              <td data-label="Tamanho">{{ formatSize(item.size_bytes) }}</td>
              <td data-label="Atualizado em">
                {{ formatDateTime(item.modified_at) }}
              </td>
              <td data-label="Ações" class="actions-cell">
                <span class="row-actions">
                  <button
                    v-if="!isDockerNAS"
                    type="button"
                    style="width: 34px; height: 34px; min-height: 34px; padding: 0; border: none; background: transparent"
                    aria-label="Abrir local do backup"
                    title="Abrir local do backup"
                    @click="openBackupLocation(item.name)"
                  >
                    <FolderOpen :size="17" aria-hidden="true" />
                  </button>
                  <button
                    v-else
                    type="button"
                    style="width: 34px; height: 34px; min-height: 34px; padding: 0; border: none; background: transparent"
                    :disabled="busy"
                    aria-label="Baixar backup"
                    title="Baixar backup"
                    @click="downloadAutoBackup(item.name)"
                  >
                    <Download :size="17" aria-hidden="true" />
                  </button>
                </span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <section class="settings-card">
      <div class="card-head">
        <h2>Restaurar para o modo de fábrica</h2>
        <button
          type="button"
          class="danger factory-reset-trigger"
          :disabled="busy"
          @click="openFactoryReset"
        >
          <RotateCcw :size="15" aria-hidden="true" />
          <span>Restaurar para o modo de fábrica</span>
        </button>
      </div>
      <p class="muted">
        Apaga todos os usuários, perfis financeiros, contas, cartões, despesas,
        lançamentos, anexos e configurações, retornando o alece ao estado inicial.
        Um backup preventivo completo é salvo automaticamente na pasta de backups
        antes da limpeza.
      </p>
    </section>

    <dialog
      ref="factoryResetDialog"
      class="delete-dialog factory-reset-dialog"
      aria-labelledby="factory-reset-title"
      @cancel.prevent="closeFactoryReset"
    >
      <form @submit.prevent="confirmFactoryReset" novalidate>
        <div class="factory-reset-head">
          <span class="factory-reset-icon" aria-hidden="true">
            <AlertTriangle :size="18" :stroke-width="1.75" />
          </span>
          <h2 id="factory-reset-title">Restaurar para o modo de fábrica</h2>
        </div>

        <p class="factory-reset-desc">
          Apaga todos os usuários, perfis, contas, lançamentos, anexos e
          configurações e encerra todas as sessões ativas.
        </p>

        <div class="factory-reset-safeguard">
          <ShieldCheck :size="16" :stroke-width="1.75" aria-hidden="true" />
          <span>Um backup preventivo completo (.zip) será salvo automaticamente antes da limpeza.</span>
        </div>

        <label class="factory-reset-field">
          <span>Senha do administrador <em class="req">*</em></span>
          <div class="factory-reset-password-wrap">
            <input
              ref="factoryResetPasswordInput"
              v-model="factoryResetPassword"
              :type="showFactoryPassword ? 'text' : 'password'"
              autocomplete="current-password"
              placeholder="Digite a senha do administrador"
              :disabled="busy"
              :aria-invalid="Boolean(factoryResetError)"
              required
            />
            <button
              type="button"
              class="factory-reset-eye"
              :aria-label="showFactoryPassword ? 'Ocultar senha' : 'Mostrar senha'"
              :title="showFactoryPassword ? 'Ocultar senha' : 'Mostrar senha'"
              :disabled="busy"
              @click="showFactoryPassword = !showFactoryPassword"
            >
              <EyeOff v-if="showFactoryPassword" :size="16" :stroke-width="1.75" aria-hidden="true" />
              <Eye v-else :size="16" :stroke-width="1.75" aria-hidden="true" />
            </button>
          </div>
        </label>

        <p v-if="factoryResetError" class="factory-reset-error" role="alert">
          {{ factoryResetError }}
        </p>

        <div class="bar">
          <button
            type="button"
            class="factory-reset-cancel"
            :disabled="busy"
            @click="closeFactoryReset"
          >
            Cancelar
          </button>
          <button
            type="submit"
            class="primary"
            :disabled="busy || !factoryResetPassword.trim()"
          >
            {{ busy ? "Restaurando…" : "Restaurar de fábrica" }}
          </button>
        </div>
      </form>
    </dialog>

    <DeleteDialog ref="confirmDialog" />
  </div>
</template>
