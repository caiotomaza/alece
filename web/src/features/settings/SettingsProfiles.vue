<script setup lang="ts">
import { computed, nextTick, reactive, ref } from "vue";
import { api } from "../../finance";
import { Plus } from "lucide-vue-next";
import RowActions from "../../components/RowActions.vue";
import DeleteDialog from "../../components/DeleteDialog.vue";
import AppSelect from "../../components/AppSelect.vue";
import SortTh from "../../components/SortTh.vue";
import ErrorCard from "../../components/ErrorCard.vue";
import { createSortState, sortRows, toggleSort, type SortType } from "../../lib/tableSort";

type Row = Record<string, any>;

const props = defineProps<{
  profiles: Row[];
  profile: string;
  users: Row[];
  loading?: boolean;
}>();

const emit = defineEmits<{
  selectProfile: [id: string];
  newProfile: [];
  renameProfile: [p: Row];
  archiveProfile: [];
  changed: [];
}>();

const permDialog = ref<HTMLDialogElement | null>(null);
const addDialog = ref<HTMLDialogElement | null>(null);
const deletion = ref<InstanceType<typeof DeleteDialog> | null>(null);

const selectedUser = ref<Row | null>(null);
const permLevel = ref<"view" | "edit">("view");
const addUserId = ref("");
const addLevel = ref<"view" | "edit">("view");
const busy = ref(false);
const error = ref<unknown>(null);
const notice = ref("");
const accessSort = reactive(createSortState());
const sortedUsersWithAccess = computed(() =>
  sortRows(usersWithAccess.value, accessSort, {
    name: { type: "text", get: (u) => String(u.DisplayName || "") },
    username: { type: "text", get: (u) => String(u.Username || "") },
    level: {
      type: "text",
      get: (u) =>
        u.Role === "admin" ? "Administrador" : u.Edit ? "Edição" : "Visualização",
    },
  }),
);

const currentProfileObj = computed(() =>
  props.profiles.find((p) => p.id === props.profile),
);

const usersWithAccess = computed(() =>
  props.users.filter((u) => u.Role === "admin" || u.View),
);

const eligibleUsers = computed(() =>
  props.users.filter((u) => u.Role !== "admin" && !u.View),
);

function openEditPerm(u: Row) {
  if (u.Role === "admin") return;
  selectedUser.value = u;
  permLevel.value = u.Edit ? "edit" : "view";
  error.value = null;
  nextTick(() => permDialog.value?.showModal());
}

function openAddUser() {
  if (!eligibleUsers.value.length) return;
  addUserId.value = eligibleUsers.value[0].ID;
  addLevel.value = "view";
  error.value = null;
  nextTick(() => addDialog.value?.showModal());
}

async function savePerm() {
  if (!selectedUser.value || busy.value) return;
  busy.value = true;
  error.value = null;
  notice.value = "";
  try {
    const permissions =
      permLevel.value === "edit"
        ? { View: true, Edit: true, Delete: true }
        : { View: true, Edit: false, Delete: false };
    await api("permissions", {
      Profile: props.profile,
      UserID: selectedUser.value.ID,
      Permissions: permissions,
    });
    permDialog.value?.close();
    notice.value = `Permissão de ${selectedUser.value.DisplayName} atualizada.`;
    emit("changed");
  } catch (e) {
    error.value = e;
  } finally {
    busy.value = false;
  }
}

async function addUserToProfile() {
  if (!addUserId.value || busy.value) return;
  busy.value = true;
  error.value = null;
  notice.value = "";
  try {
    const permissions =
      addLevel.value === "edit"
        ? { View: true, Edit: true, Delete: true }
        : { View: true, Edit: false, Delete: false };
    await api("permissions", {
      Profile: props.profile,
      UserID: addUserId.value,
      Permissions: permissions,
    });
    addDialog.value?.close();
    notice.value = "Usuário adicionado ao perfil.";
    emit("changed");
  } catch (e) {
    error.value = e;
  } finally {
    busy.value = false;
  }
}

function askRevoke(u: Row) {
  if (u.Role === "admin") return;
  deletion.value?.ask(
    "Revogar acesso ao perfil?",
    `${u.DisplayName} (@${u.Username}) deixará de visualizar este perfil imediatamente. A conta do usuário e os registros financeiros não serão excluídos.`,
    async () => {
      await api("permissions", {
        Profile: props.profile,
        UserID: u.ID,
        Permissions: { View: false, Edit: false, Delete: false },
      });
      notice.value = `Acesso de ${u.DisplayName} revogado.`;
      emit("changed");
    },
  );
}
</script>

<template>
  <section class="settings-card">
    <div class="card-head">
      <h2>Perfis financeiros</h2>
      <button type="button" class="primary" @click="emit('newProfile')">
        <Plus :size="16" aria-hidden="true" /> Novo
      </button>
    </div>

    <template v-if="profile">
      <div class="bar left-actions">
        <label class="profile-select-field" style="margin: 0; flex: 1; max-width: 340px">
          <AppSelect
            aria-label="Perfil selecionado"
            :model-value="profile"
            :disabled="Boolean(loading || busy)"
            :options="profiles.map((p) => ({ value: p.id, label: p.name }))"
            @update:model-value="(val) => emit('selectProfile', String(val))"
          />
        </label>
        <button
          v-if="currentProfileObj"
          type="button"
          @click="emit('renameProfile', currentProfileObj)"
        >
          Renomear
        </button>
        <button
          v-if="currentProfileObj"
          type="button"
          @click="emit('archiveProfile')"
        >
          Arquivar
        </button>
      </div>

      <div class="card-head" style="margin-top: 12px">
        <h3>Acesso ao perfil</h3>
        <button
          type="button"
          :disabled="!eligibleUsers.length"
          @click="openAddUser"
        >
          Adicionar usuário
        </button>
      </div>
      <p v-if="notice" role="status">{{ notice }}</p>

      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <SortTh label="Usuário" column="name" type="text" :sort="accessSort" @sort="(c: string, t: SortType) => toggleSort(accessSort, c, t)" />
              <SortTh label="Login" column="username" type="text" :sort="accessSort" @sort="(c: string, t: SortType) => toggleSort(accessSort, c, t)" />
              <SortTh label="Nível de acesso" column="level" type="text" :sort="accessSort" @sort="(c: string, t: SortType) => toggleSort(accessSort, c, t)" />
              <th>Ações</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="u in sortedUsersWithAccess"
              :key="u.ID"
              :class="{ editable: u.Role !== 'admin' }"
              @dblclick="openEditPerm(u)"
            >
              <td data-label="Usuário">{{ u.DisplayName }}</td>
              <td data-label="Login">@{{ u.Username }}</td>
              <td data-label="Nível de acesso">
                <span v-if="u.Role === 'admin'" class="badge accent">
                  Administrador · acesso total
                </span>
                <span v-else class="badge">
                  {{ u.Edit ? "Edição" : "Visualização" }}
                </span>
              </td>
              <td data-label="Ações">
                <span v-if="u.Role === 'admin'" class="muted">Acesso implícito</span>
                <RowActions
                  v-else
                  :name="u.DisplayName"
                  :edit="true"
                  :remove="true"
                  @edit="openEditPerm(u)"
                  @remove="askRevoke(u)"
                />
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
    <p v-else class="muted">Nenhum perfil financeiro ativo.</p>

    <dialog ref="permDialog" @cancel="busy && $event.preventDefault()">
      <form @submit.prevent="savePerm">
        <h2>Permissão de acesso</h2>
        <p class="muted">{{ selectedUser?.DisplayName }}</p>
        <label>
          Nível no perfil
          <AppSelect
            v-model="permLevel"
            aria-label="Nível no perfil"
            :options="[
              { value: 'view', label: 'Visualização (somente leitura)' },
              { value: 'edit', label: 'Edição (visualizar, editar e excluir)' },
            ]"
          />
        </label>
        <ErrorCard v-if="error" :error="error" variant="inline" />
        <div class="bar">
          <button class="primary" type="submit" :disabled="busy">Salvar</button>
          <button type="button" :disabled="busy" @click="permDialog?.close()">Cancelar</button>
        </div>
      </form>
    </dialog>

    <dialog ref="addDialog" @cancel="busy && $event.preventDefault()">
      <form @submit.prevent="addUserToProfile">
        <h2>Adicionar usuário ao perfil</h2>
        <label>
          Usuário
          <AppSelect
            v-model="addUserId"
            aria-label="Usuário"
            :options="
              eligibleUsers.map((u) => ({
                value: u.ID,
                label: `${u.DisplayName} (@${u.Username})`,
              }))
            "
          />
        </label>
        <label>
          Nível de acesso
          <AppSelect
            v-model="addLevel"
            aria-label="Nível de acesso"
            :options="[
              { value: 'view', label: 'Visualização (somente leitura)' },
              { value: 'edit', label: 'Edição (visualizar, editar e excluir)' },
            ]"
          />
        </label>
        <ErrorCard v-if="error" :error="error" variant="inline" />
        <div class="bar">
          <button class="primary" type="submit" :disabled="busy">
            Adicionar
          </button>
          <button type="button" :disabled="busy" @click="addDialog?.close()">Cancelar</button>
        </div>
      </form>
    </dialog>

    <DeleteDialog ref="deletion" />
  </section>
</template>
