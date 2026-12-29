<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { api, apiFetch } from "../../finance";
import { AppError } from "../../lib/errors";
import AppSelect from "../../components/AppSelect.vue";
import ErrorCard from "../../components/ErrorCard.vue";

type AuditItem = {
  id: number;
  occurred_at: string;
  actor_id: string;
  actor_name: string;
  actor_role: string;
  action: string;
  entity_type: string;
  entity_id: string;
  profile_id: string;
  summary: string;
  outcome: string;
};

type AuditActor = { id: string; name: string };

const items = ref<AuditItem[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(25);
const actions = ref<string[]>([]);
const actors = ref<AuditActor[]>([]);
const chainValid = ref(true);

const monthFilter = ref("");
const actorFilter = ref("");
const actionFilter = ref("");
const sortDir = ref<"desc" | "asc">("desc");
const selectedIds = ref<number[]>([]);

const busy = ref(false);
const error = ref<unknown>(null);
const notice = ref("");

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)));

const allSelectedOnPage = computed(
  () =>
    items.value.length > 0 &&
    items.value.every((i) => selectedIds.value.includes(i.id)),
);

function toggleAllOnPage() {
  if (allSelectedOnPage.value) {
    const pageIds = new Set(items.value.map((i) => i.id));
    selectedIds.value = selectedIds.value.filter((id) => !pageIds.has(id));
  } else {
    const merged = new Set([...selectedIds.value, ...items.value.map((i) => i.id)]);
    selectedIds.value = [...merged];
  }
}

function toggleRow(id: number) {
  if (selectedIds.value.includes(id)) {
    selectedIds.value = selectedIds.value.filter((x) => x !== id);
  } else {
    selectedIds.value = [...selectedIds.value, id];
  }
}

function formatDateTime(iso: string) {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString("pt-BR");
}

let loadSeq = 0;
let loadController: AbortController | null = null;

async function load(targetPage = page.value) {
  const seq = ++loadSeq;
  loadController?.abort();
  const controller = new AbortController();
  loadController = controller;
  busy.value = true;
  error.value = null;
  try {
    const res = await api(
      "auditLogs",
      {
        Audit: {
          month: monthFilter.value,
          actor_id: actorFilter.value,
          action: actionFilter.value,
          sort: sortDir.value,
          page: targetPage,
          page_size: pageSize.value,
        },
      },
      controller.signal,
    );
    if (seq !== loadSeq) return;
    items.value = res.items || [];
    total.value = res.total || 0;
    page.value = res.page || 1;
    actions.value = res.actions || [];
    actors.value = res.actors || [];
    chainValid.value = res.chain_valid !== false;
  } catch (e) {
    if (seq !== loadSeq || (e as Error)?.name === "AbortError") return;
    error.value = e;
  } finally {
    if (seq === loadSeq) busy.value = false;
  }
}

onUnmounted(() => {
  loadSeq++;
  loadController?.abort();
});

function resetFilters() {
  monthFilter.value = "";
  actorFilter.value = "";
  actionFilter.value = "";
  sortDir.value = "desc";
  selectedIds.value = [];
  load(1);
}

async function exportLogs(onlySelected: boolean) {
  if (busy.value) return;
  busy.value = true;
  error.value = null;
  notice.value = "";
  try {
    const payload = onlySelected
      ? { ids: selectedIds.value, sort: sortDir.value }
      : {
          month: monthFilter.value,
          actor_id: actorFilter.value,
          action: actionFilter.value,
          sort: sortDir.value,
        };
    const res = await apiFetch("/api/audit/export", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    });
    if (!res.ok) {
      throw new AppError((await res.text()).trim() || "Falha ao exportar logs.", {
        status: res.status,
        endpoint: "/api/audit/export",
      });
    }
    const text = await res.text();
    const blob = new Blob([text], { type: "text/plain;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `alece-auditoria-${new Date().toISOString().slice(0, 10)}.log`;
    a.click();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
    notice.value = "Arquivo .log exportado com sucesso.";
  } catch (e) {
    error.value = e;
  } finally {
    busy.value = false;
  }
}

onMounted(() => load(1));
</script>

<template>
  <section class="settings-card">
    <div class="card-head">
      <h2>Logs de auditoria</h2>
      <span class="badge" :class="chainValid ? 'accent' : 'danger'">
        {{ chainValid ? "Integridade verificada" : "Alerta de integridade" }}
      </span>
    </div>

    <div class="audit-filters">
      <label>
        Mês
        <input type="month" v-model="monthFilter" @change="load(1)" />
      </label>
      <label>
        Usuário
        <AppSelect
          v-model="actorFilter"
          aria-label="Usuário"
          :options="[
            { value: '', label: 'Todos' },
            ...actors.map((a) => ({ value: a.id, label: a.name })),
          ]"
          @change="load(1)"
        />
      </label>
      <label>
        Ação
        <AppSelect
          v-model="actionFilter"
          aria-label="Ação"
          :options="[
            { value: '', label: 'Todas' },
            ...actions.map((act) => ({ value: act, label: act })),
          ]"
          @change="load(1)"
        />
      </label>
      <label>
        Ordenação
        <AppSelect
          v-model="sortDir"
          aria-label="Ordenação"
          :options="[
            { value: 'desc', label: 'Mais recentes' },
            { value: 'asc', label: 'Mais antigos' },
          ]"
          @change="load(1)"
        />
      </label>
    </div>

    <div class="bar">
      <button
        type="button"
        class="primary"
        :disabled="busy || !total"
        @click="exportLogs(false)"
      >
        Exportar filtro atual (.log)
      </button>
      <button
        v-if="selectedIds.length"
        type="button"
        :disabled="busy"
        @click="exportLogs(true)"
      >
        Exportar selecionados ({{ selectedIds.length }})
      </button>
      <button type="button" :disabled="busy" @click="resetFilters">
        Limpar filtros
      </button>
    </div>

    <p v-if="notice" role="status">{{ notice }}</p>
    <ErrorCard
      v-if="error"
      :error="error"
      variant="banner"
      dismissible
      @dismiss="error = null"
      @retry="load(page)"
    />

    <div class="table-wrap">
      <table>
        <thead>
          <tr>
            <th style="width: 36px">
              <input
                type="checkbox"
                aria-label="Selecionar página atual"
                :checked="allSelectedOnPage"
                @change="toggleAllOnPage"
              />
            </th>
            <th>Data/Hora</th>
            <th>Usuário</th>
            <th>Ação</th>
            <th>Resumo</th>
            <th>Status</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="!items.length">
            <td colspan="6" class="muted">Nenhum registro encontrado.</td>
          </tr>
          <tr v-for="item in items" :key="item.id">
            <td data-label="Selecionar" class="col-check">
              <input
                type="checkbox"
                :aria-label="'Selecionar log ' + item.id"
                :checked="selectedIds.includes(item.id)"
                @change="toggleRow(item.id)"
              />
            </td>
            <td data-label="Data/Hora">{{ formatDateTime(item.occurred_at) }}</td>
            <td data-label="Usuário">
              {{ item.actor_name || "Sistema" }}
              <small v-if="item.actor_role" class="muted">
                ({{ item.actor_role === "admin" ? "Admin" : "Comum" }})
              </small>
            </td>
            <td data-label="Ação"><code>{{ item.action }}</code></td>
            <td data-label="Resumo">{{ item.summary || "—" }}</td>
            <td data-label="Status">
              <span
                class="badge"
                :class="item.outcome === 'failure' ? 'danger' : 'accent'"
              >
                {{ item.outcome === "failure" ? "Falha" : "Sucesso" }}
              </span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div class="bar" v-if="totalPages > 1" style="margin-top: 12px">
      <button type="button" :disabled="busy || page <= 1" @click="load(page - 1)">
        Anterior
      </button>
      <span class="muted">Página {{ page }} de {{ totalPages }}</span>
      <button
        type="button"
        :disabled="busy || page >= totalPages"
        @click="load(page + 1)"
      >
        Próxima
      </button>
    </div>
  </section>
</template>
