<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from "vue";
import { api, apiFetch } from "../../finance";
import { useAvatarUrl } from "../../lib/avatar";
import { AppError } from "../../lib/errors";
import {
  focusFirstInvalidField,
  hasFieldErrors,
  validateEmail,
  validatePassword,
  validateRequiredText,
  validateUsername,
  type FieldErrors,
} from "../../lib/validation";
import ErrorCard from "../../components/ErrorCard.vue";
import FieldError from "../../components/FieldError.vue";

type Row = Record<string, any>;

const props = defineProps<{
  user: Row;
  recoveryRemaining: number;
  codes: string[];
}>();

const emit = defineEmits<{
  updated: [user: Row];
  passwordChanged: [];
  codesGenerated: [codes: string[]];
  clearCodes: [];
  downloadCodes: [];
}>();

const displayName = ref("");
const username = ref("");
const email = ref("");
const profileBusy = ref(false);
const profileMsg = ref("");
const profileErr = ref<unknown>(null);
const profileFields = reactive<FieldErrors>({});
const profileFormEl = ref<HTMLFormElement | null>(null);

const currentPassword = ref("");
const newPassword = ref("");
const confirmPassword = ref("");
const passBusy = ref(false);
const passErr = ref<unknown>(null);
const passFields = reactive<FieldErrors>({});
const passFormEl = ref<HTMLFormElement | null>(null);

const codePassword = ref("");
const codeBusy = ref(false);
const codeErr = ref<unknown>(null);
const codeFields = reactive<FieldErrors>({});
const codeFormEl = ref<HTMLFormElement | null>(null);

const avatarBusy = ref(false);
const avatarMsg = ref("");
const avatarErr = ref<unknown>(null);
const fileInput = ref<HTMLInputElement | null>(null);

function clearMap(map: FieldErrors) {
  for (const k of Object.keys(map)) delete map[k];
}

watch(
  () => props.user,
  (u) => {
    if (!u) return;
    displayName.value = u.DisplayName || "";
    username.value = u.Username || "";
    email.value = u.Email || "";
  },
  { immediate: true },
);

const initials = computed(() => {
  const parts = String(props.user?.DisplayName || "U")
    .trim()
    .split(/\s+/)
    .filter(Boolean);
  if (!parts.length) return "U";
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase();
});

const rawAvatarUrl = computed(() => {
  if (!props.user?.AvatarPath || !props.user?.ID) return "";
  const v = encodeURIComponent(props.user.AvatarUpdatedAt || props.user.AvatarPath);
  return `/api/avatar/${encodeURIComponent(props.user.ID)}?v=${v}`;
});
const avatarUrl = useAvatarUrl(rawAvatarUrl);

async function saveProfile() {
  if (profileBusy.value) return;
  profileErr.value = null;
  profileMsg.value = "";
  clearMap(profileFields);
  const nameErr = validateRequiredText(displayName.value, "o nome de exibição", { max: 90 });
  if (nameErr) profileFields.displayName = nameErr;
  const userErr = validateUsername(username.value);
  if (userErr) profileFields.username = userErr;
  const emailErr = validateEmail(email.value, true);
  if (emailErr) profileFields.email = emailErr;
  if (hasFieldErrors(profileFields)) {
    nextTick(() => focusFirstInvalidField(profileFormEl.value));
    return;
  }
  profileBusy.value = true;
  try {
    const updated = await api("selfProfile", {
      Registration: {
        DisplayName: displayName.value.trim(),
        Username: username.value.trim(),
        Email: email.value.trim(),
      },
    });
    emit("updated", updated);
    profileMsg.value = "Dados pessoais salvos com sucesso.";
  } catch (e) {
    profileErr.value = e;
  } finally {
    profileBusy.value = false;
  }
}

async function savePassword() {
  if (passBusy.value) return;
  passErr.value = null;
  clearMap(passFields);
  if (!currentPassword.value) {
    passFields.currentPassword = "Informe sua senha atual.";
  }
  const newPassErr = validatePassword(newPassword.value, { required: true, minLength: 8 });
  if (newPassErr) passFields.newPassword = newPassErr;
  if (!confirmPassword.value) {
    passFields.confirmPassword = "Confirme a nova senha.";
  } else if (newPassword.value !== confirmPassword.value) {
    passFields.confirmPassword = "A confirmação não confere com a nova senha.";
  }
  if (hasFieldErrors(passFields)) {
    nextTick(() => focusFirstInvalidField(passFormEl.value));
    return;
  }
  passBusy.value = true;
  try {
    await api("selfPassword", {
      Password: currentPassword.value,
      Registration: { Password: newPassword.value },
      Confirmation: confirmPassword.value,
    });
    currentPassword.value = "";
    newPassword.value = "";
    confirmPassword.value = "";
    emit("passwordChanged");
  } catch (e) {
    passErr.value = e;
  } finally {
    passBusy.value = false;
  }
}

async function onFileSelected(event: Event) {
  if (avatarBusy.value) return;
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = "";
  if (!file) return;

  avatarErr.value = null;
  avatarMsg.value = "";
  if (file.size === 0) {
    avatarErr.value = new AppError("O arquivo selecionado está vazio.", {
      status: 400,
      endpoint: "/api/avatar",
    });
    return;
  }
  if (!["image/png", "image/jpeg"].includes(file.type)) {
    avatarErr.value = new AppError("Envie uma imagem PNG ou JPEG válida.", {
      status: 415,
      endpoint: "/api/avatar",
    });
    return;
  }
  if (file.size > 5 * 1024 * 1024) {
    avatarErr.value = new AppError("A foto deve ter no máximo 5 MB.", {
      status: 413,
      endpoint: "/api/avatar",
    });
    return;
  }

  avatarBusy.value = true;
  try {
    const bytes = await file.arrayBuffer();
    const res = await apiFetch("/api/avatar", {
      method: "POST",
      headers: {
        "Content-Type": "application/octet-stream",
      },
      body: bytes,
    });
    if (!res.ok) {
      throw new AppError((await res.text()).trim() || "Falha ao enviar a foto.", {
        status: res.status,
        endpoint: "/api/avatar",
      });
    }
    const updated = await res.json();
    emit("updated", updated);
    avatarMsg.value = "Foto de perfil atualizada.";
  } catch (e) {
    avatarErr.value = e;
  } finally {
    avatarBusy.value = false;
  }
}

async function removeAvatar() {
  if (avatarBusy.value) return;
  avatarBusy.value = true;
  avatarErr.value = null;
  avatarMsg.value = "";
  try {
    const res = await apiFetch("/api/avatar", { method: "DELETE" });
    if (!res.ok) {
      throw new AppError((await res.text()).trim() || "Falha ao remover a foto.", {
        status: res.status,
        endpoint: "/api/avatar",
      });
    }
    const updated = await res.json();
    emit("updated", updated);
    avatarMsg.value = "Foto de perfil removida.";
  } catch (e) {
    avatarErr.value = e;
  } finally {
    avatarBusy.value = false;
  }
}

async function generateCodes() {
  if (codeBusy.value) return;
  codeErr.value = null;
  clearMap(codeFields);
  if (!codePassword.value) {
    codeFields.codePassword = "Informe sua senha atual para gerar novos códigos.";
    nextTick(() => focusFirstInvalidField(codeFormEl.value));
    return;
  }
  codeBusy.value = true;
  try {
    const generated = await api("codes", { Password: codePassword.value });
    codePassword.value = "";
    emit("codesGenerated", generated);
  } catch (e) {
    codeErr.value = e;
  } finally {
    codeBusy.value = false;
  }
}
</script>

<template>
  <div class="settings-stack">
    <section class="settings-card">
      <h2>Foto de perfil</h2>
      <div class="avatar-row">
        <img
          v-if="avatarUrl"
          :src="avatarUrl"
          alt="Foto de perfil"
          class="account-avatar-img"
        />
        <span v-else class="account-avatar-fallback" aria-hidden="true">{{
          initials
        }}</span>
        <div class="avatar-actions">
          <p class="muted">PNG ou JPEG até 5 MB. Opcional.</p>
          <div class="bar">
            <input
              ref="fileInput"
              type="file"
              accept="image/png,image/jpeg"
              class="sr-only"
              @change="onFileSelected"
            />
            <button
              type="button"
              class="primary"
              :disabled="avatarBusy"
              @click="fileInput?.click()"
            >
              {{ avatarUrl ? "Alterar foto" : "Enviar foto" }}
            </button>
            <button
              v-if="avatarUrl"
              type="button"
              :disabled="avatarBusy"
              @click="removeAvatar"
            >
              Remover foto
            </button>
          </div>
        </div>
      </div>
      <p v-if="avatarMsg" role="status">{{ avatarMsg }}</p>
      <ErrorCard v-if="avatarErr" :error="avatarErr" variant="inline" dismissible @dismiss="avatarErr = null" />
    </section>

    <section class="settings-card">
      <h2>Dados pessoais</h2>
      <form ref="profileFormEl" class="settings-form" novalidate @submit.prevent="saveProfile">
        <label>
          Nome de exibição
          <input
            v-model="displayName"
            required
            maxlength="90"
            autocomplete="name"
            :aria-invalid="Boolean(profileFields.displayName)"
            :aria-describedby="profileFields.displayName ? 'acc-display-err' : undefined"
            @input="delete profileFields.displayName"
          />
          <FieldError id="acc-display-err" :message="profileFields.displayName" />
        </label>
        <label>
          Nome de usuário
          <input
            v-model="username"
            required
            maxlength="64"
            autocomplete="username"
            :aria-invalid="Boolean(profileFields.username)"
            :aria-describedby="profileFields.username ? 'acc-user-err' : undefined"
            @input="delete profileFields.username"
          />
          <FieldError id="acc-user-err" :message="profileFields.username" />
        </label>
        <label>
          E-mail
          <input
            v-model="email"
            type="email"
            required
            maxlength="254"
            autocomplete="email"
            :aria-invalid="Boolean(profileFields.email)"
            :aria-describedby="profileFields.email ? 'acc-email-err' : undefined"
            @input="delete profileFields.email"
          />
          <FieldError id="acc-email-err" :message="profileFields.email" />
        </label>
        <div class="bar">
          <button class="primary" type="submit" :disabled="profileBusy">
            Salvar dados
          </button>
        </div>
      </form>
      <p v-if="profileMsg" role="status">{{ profileMsg }}</p>
      <ErrorCard v-if="profileErr" :error="profileErr" variant="inline" />
    </section>

    <section class="settings-card">
      <h2>Alterar senha</h2>
      <p class="muted">
        Ao alterar sua senha, todas as sessões ativas serão encerradas e será
        necessário entrar novamente.
      </p>
      <form ref="passFormEl" class="settings-form" novalidate @submit.prevent="savePassword">
        <label>
          Senha atual
          <input
            v-model="currentPassword"
            type="password"
            required
            autocomplete="current-password"
            :aria-invalid="Boolean(passFields.currentPassword)"
            :aria-describedby="passFields.currentPassword ? 'acc-curpass-err' : undefined"
            @input="delete passFields.currentPassword"
          />
          <FieldError id="acc-curpass-err" :message="passFields.currentPassword" />
        </label>
        <label>
          Nova senha
          <input
            v-model="newPassword"
            type="password"
            required
            autocomplete="new-password"
            :aria-invalid="Boolean(passFields.newPassword)"
            :aria-describedby="passFields.newPassword ? 'acc-newpass-err' : undefined"
            @input="delete passFields.newPassword"
          />
          <FieldError id="acc-newpass-err" :message="passFields.newPassword" />
        </label>
        <label>
          Confirmar nova senha
          <input
            v-model="confirmPassword"
            type="password"
            required
            autocomplete="new-password"
            :aria-invalid="Boolean(passFields.confirmPassword)"
            :aria-describedby="passFields.confirmPassword ? 'acc-confpass-err' : undefined"
            @input="delete passFields.confirmPassword"
          />
          <FieldError id="acc-confpass-err" :message="passFields.confirmPassword" />
        </label>
        <div class="bar">
          <button class="primary" type="submit" :disabled="passBusy">
            Alterar senha
          </button>
        </div>
      </form>
      <ErrorCard v-if="passErr" :error="passErr" variant="inline" />
    </section>

    <section class="settings-card">
      <h2>Códigos de recuperação</h2>
      <p class="muted">{{ recoveryRemaining }} códigos disponíveis</p>
      <form ref="codeFormEl" class="settings-form inline-code-form" novalidate @submit.prevent="generateCodes">
        <label>
          Confirme sua senha atual para gerar novos códigos
          <input
            v-model="codePassword"
            type="password"
            required
            autocomplete="current-password"
            :aria-invalid="Boolean(codeFields.codePassword)"
            :aria-describedby="codeFields.codePassword ? 'acc-codepass-err' : undefined"
            @input="delete codeFields.codePassword"
          />
          <FieldError id="acc-codepass-err" :message="codeFields.codePassword" />
        </label>
        <div class="bar">
          <button type="submit" :disabled="codeBusy">Gerar códigos</button>
        </div>
      </form>
      <ErrorCard v-if="codeErr" :error="codeErr" variant="inline" />
      <div v-if="codes.length" class="codes-box">
        <p>Guarde estes códigos em local seguro. Eles só aparecem agora.</p>
        <div class="codes-grid">
          <code v-for="c in codes" :key="c">{{ c }}</code>
        </div>
        <div class="bar">
          <button type="button" class="primary" @click="emit('downloadCodes')">
            Baixar códigos
          </button>
          <button type="button" @click="emit('clearCodes')">Já guardei</button>
        </div>
      </div>
    </section>
  </div>
</template>
