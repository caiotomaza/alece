<script setup lang="ts">
import { computed, nextTick, reactive, ref } from "vue";
import { api } from "../../finance";
import { useAvatarMap } from "../../lib/avatar";
import { Plus } from "lucide-vue-next";
import RowActions from "../../components/RowActions.vue";
import DeleteDialog from "../../components/DeleteDialog.vue";
import AppSelect from "../../components/AppSelect.vue";
import SortTh from "../../components/SortTh.vue";
import ErrorCard from "../../components/ErrorCard.vue";
import FieldError from "../../components/FieldError.vue";
import { createSortState, sortRows, toggleSort, type SortType } from "../../lib/tableSort";
import {
  focusFirstInvalidField,
  hasFieldErrors,
  validateEmail,
  validatePassword,
  validateRequiredText,
  validateUsername,
  type FieldErrors,
} from "../../lib/validation";

type Row = Record<string, any>;

const props = defineProps<{
  users: Row[];
  currentUserId: string;
}>();

const emit = defineEmits<{
  changed: [];
}>();

const dialog = ref<HTMLDialogElement | null>(null);
const deletion = ref<InstanceType<typeof DeleteDialog> | null>(null);
const editingId = ref("");
const displayName = ref("");
const username = ref("");
const email = ref("");
const isAdmin = ref(false);
const password = ref("");
const busy = ref(false);
const error = ref<unknown>(null);
const notice = ref("");
const fieldErrors = reactive<FieldErrors>({});
function clearFieldErrors() {
  for (const k of Object.keys(fieldErrors)) delete fieldErrors[k];
}
const userSort = reactive(createSortState());
const sortedUsers = computed(() =>
  sortRows(props.users, userSort, {
    name: { type: "text", get: (u) => String(u.DisplayName || "") },
    username: { type: "text", get: (u) => String(u.Username || "") },
    email: { type: "text", get: (u) => String(u.Email || "") },
    role: { type: "text", get: (u) => (u.Role === "admin" ? "Administrador" : "Usuário") },
  }),
);

function userInitials(name: string) {
  const parts = String(name || "U")
    .trim()
    .split(/\s+/)
    .filter(Boolean);
  if (!parts.length) return "U";
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase();
}

const rawAvatarMap = computed<Record<string, string>>(() => {
  const out: Record<string, string> = {};
  for (const u of props.users) {
    if (u.AvatarPath && u.ID) {
      const v = encodeURIComponent(u.AvatarUpdatedAt || u.AvatarPath);
      out[u.ID] = `/api/avatar/${encodeURIComponent(u.ID)}?v=${v}`;
    }
  }
  return out;
});
const resolvedAvatars = useAvatarMap(rawAvatarMap);

function avatarUrl(u: Row) {
  if (!u.ID) return "";
  return resolvedAvatars.value[u.ID] || "";
}

function openCreate() {
  editingId.value = "";
  displayName.value = "";
  username.value = "";
  email.value = "";
  isAdmin.value = false;
  password.value = "";
  error.value = null;
  clearFieldErrors();
  nextTick(() => dialog.value?.showModal());
}

function openEdit(u: Row) {
  if (u.ID === props.currentUserId) return;
  editingId.value = u.ID;
  displayName.value = u.DisplayName || "";
  username.value = u.Username || "";
  email.value = u.Email || "";
  isAdmin.value = u.Role === "admin";
  password.value = "";
  error.value = null;
  clearFieldErrors();
  nextTick(() => dialog.value?.showModal());
}

async function submit() {
  if (busy.value) return;
  error.value = null;
  notice.value = "";
  clearFieldErrors();
  const nameErr = validateRequiredText(displayName.value, "o nome de exibição", { max: 90 });
  if (nameErr) fieldErrors.displayName = nameErr;
  const userErr = validateUsername(username.value);
  if (userErr) fieldErrors.username = userErr;
  const emailErr = validateEmail(email.value, true);
  if (emailErr) fieldErrors.email = emailErr;
  const passErr = validatePassword(password.value, {
    required: !editingId.value,
    minLength: 8,
  });
  if (passErr) fieldErrors.password = passErr;
  if (hasFieldErrors(fieldErrors)) {
    nextTick(() => focusFirstInvalidField(dialog.value));
    return;
  }
  busy.value = true;
  try {
    if (editingId.value) {
      await api("updateUser", {
        UserID: editingId.value,
        Admin: isAdmin.value,
        Registration: {
          DisplayName: displayName.value.trim(),
          Username: username.value.trim(),
          Email: email.value.trim(),
          Password: password.value,
        },
      });
      notice.value = "Conta atualizada com sucesso.";
    } else {
      await api("user", {
        Admin: isAdmin.value,
        Registration: {
          DisplayName: displayName.value.trim(),
          Username: username.value.trim(),
          Email: email.value.trim(),
          Password: password.value,
        },
      });
      notice.value = "Usuário criado com sucesso.";
    }
    dialog.value?.close();
    emit("changed");
  } catch (e) {
    error.value = e;
  } finally {
    busy.value = false;
  }
}

function askDisable(u: Row) {
  if (u.ID === props.currentUserId) return;
  deletion.value?.ask(
    "Desativar esta conta de usuário?",
    `${u.DisplayName} (@${u.Username}) perderá o acesso imediatamente. Os registros financeiros e logs históricos serão preservados.`,
    async () => {
      await api("disableUser", { UserID: u.ID });
      notice.value = `Conta de ${u.DisplayName} desativada.`;
      emit("changed");
    },
  );
}
</script>

<template>
  <section class="settings-card">
    <div class="card-head">
      <h2>Contas de usuário</h2>
      <button type="button" class="primary" @click="openCreate">
        <Plus :size="16" aria-hidden="true" /> Novo
      </button>
    </div>
    <p v-if="notice" role="status">{{ notice }}</p>
    <div class="table-wrap">
      <table>
        <thead>
          <tr>
            <SortTh label="Usuário" column="name" type="text" :sort="userSort" @sort="(c: string, t: SortType) => toggleSort(userSort, c, t)" />
            <SortTh label="Login" column="username" type="text" :sort="userSort" @sort="(c: string, t: SortType) => toggleSort(userSort, c, t)" />
            <SortTh label="E-mail" column="email" type="text" :sort="userSort" @sort="(c: string, t: SortType) => toggleSort(userSort, c, t)" />
            <SortTh label="Papel" column="role" type="text" :sort="userSort" @sort="(c: string, t: SortType) => toggleSort(userSort, c, t)" />
            <th>Ações</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="u in sortedUsers"
            :key="u.ID"
            :class="{ editable: u.ID !== currentUserId }"
            @dblclick="openEdit(u)"
          >
            <td data-label="Usuário">
              <div class="user-cell">
                <img
                  v-if="avatarUrl(u)"
                  :src="avatarUrl(u)"
                  alt=""
                  class="table-avatar-img"
                />
                <span v-else class="table-avatar-fallback" aria-hidden="true">{{
                  userInitials(u.DisplayName)
                }}</span>
                <span>{{ u.DisplayName }}</span>
                <span v-if="u.ID === currentUserId" class="badge">Você</span>
              </div>
            </td>
            <td data-label="Login">@{{ u.Username }}</td>
            <td data-label="E-mail">{{ u.Email || "—" }}</td>
            <td data-label="Papel">
              <span class="badge" :class="{ accent: u.Role === 'admin' }">
                {{ u.Role === "admin" ? "Administrador" : "Comum" }}
              </span>
            </td>
            <td data-label="Ações" class="actions-cell">
              <RowActions
                v-if="u.ID !== currentUserId"
                :name="u.DisplayName"
                :edit="true"
                :remove="true"
                @edit="openEdit(u)"
                @remove="askDisable(u)"
              />
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <dialog ref="dialog" @cancel="busy && $event.preventDefault()">
      <form novalidate @submit.prevent="submit">
        <h2>{{ editingId ? "Editar conta" : "Novo usuário" }}</h2>
        <label>
          Nome de exibição
          <input
            v-model="displayName"
            required
            maxlength="90"
            :aria-invalid="Boolean(fieldErrors.displayName)"
            :aria-describedby="fieldErrors.displayName ? 'usr-display-err' : undefined"
            @input="delete fieldErrors.displayName"
          />
          <FieldError id="usr-display-err" :message="fieldErrors.displayName" />
        </label>
        <label>
          Nome de usuário
          <input
            v-model="username"
            required
            maxlength="64"
            :aria-invalid="Boolean(fieldErrors.username)"
            :aria-describedby="fieldErrors.username ? 'usr-name-err' : undefined"
            @input="delete fieldErrors.username"
          />
          <FieldError id="usr-name-err" :message="fieldErrors.username" />
        </label>
        <label>
          E-mail
          <input
            v-model="email"
            type="email"
            required
            maxlength="254"
            :aria-invalid="Boolean(fieldErrors.email)"
            :aria-describedby="fieldErrors.email ? 'usr-email-err' : undefined"
            @input="delete fieldErrors.email"
          />
          <FieldError id="usr-email-err" :message="fieldErrors.email" />
        </label>
        <label>
          Papel
          <AppSelect
            v-model="isAdmin"
            aria-label="Papel"
            :options="[
              { value: false, label: 'Comum' },
              { value: true, label: 'Administrador' },
            ]"
          />
        </label>
        <label>
          {{ editingId ? "Nova senha (opcional)" : "Senha" }}
          <input
            v-model="password"
            type="password"
            :required="!editingId"
            autocomplete="new-password"
            :aria-invalid="Boolean(fieldErrors.password)"
            :aria-describedby="fieldErrors.password ? 'usr-pass-err' : undefined"
            @input="delete fieldErrors.password"
          />
          <FieldError id="usr-pass-err" :message="fieldErrors.password" />
        </label>
        <ErrorCard v-if="error" :error="error" variant="inline" />
        <div class="bar">
          <button class="primary" type="submit" :disabled="busy">Salvar</button>
          <button type="button" :disabled="busy" @click="dialog?.close()">Cancelar</button>
        </div>
      </form>
    </dialog>

    <DeleteDialog ref="deletion" />
  </section>
</template>
