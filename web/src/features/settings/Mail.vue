<script setup lang="ts">
import { nextTick, onMounted, reactive, ref } from "vue";
import { api } from "../../finance";
import ErrorCard from "../../components/ErrorCard.vue";
import FieldError from "../../components/FieldError.vue";
import {
  focusFirstInvalidField,
  hasFieldErrors,
  validateEmail,
  type FieldErrors,
} from "../../lib/validation";

const sender = ref("");
const email = ref("");
const appPassword = ref("");
const password = ref("");
const message = ref("");
const error = ref<unknown>(null);
const busy = ref(false);
const fieldErrors = reactive<FieldErrors>({});
const formEl = ref<HTMLFormElement | null>(null);

function clearFieldErrors() {
  for (const k of Object.keys(fieldErrors)) delete fieldErrors[k];
}

async function load() {
  error.value = null;
  try {
    sender.value = await api("mailStatus");
    email.value = sender.value;
  } catch (e) {
    error.value = e;
  }
}

async function save(disable = false) {
  if (busy.value) return;
  error.value = null;
  message.value = "";
  clearFieldErrors();
  if (!disable) {
    const emailErr = validateEmail(email.value, true);
    if (emailErr) fieldErrors.email = emailErr;
    const compactAppPass = appPassword.value.replace(/\s+/g, "");
    if (!compactAppPass) {
      fieldErrors.appPassword = "Informe a senha de aplicativo do Gmail (16 caracteres).";
    } else if (/[\r\n]/.test(appPassword.value) || compactAppPass.length !== 16) {
      fieldErrors.appPassword = "A senha de aplicativo do Gmail deve ter exatamente 16 caracteres.";
    }
  }
  if (!password.value) {
    fieldErrors.password = "Informe sua senha atual de administrador para confirmar.";
  }
  if (hasFieldErrors(fieldErrors)) {
    nextTick(() => focusFirstInvalidField(formEl.value));
    return;
  }
  busy.value = true;
  try {
    await api("mailConfigure", {
      Email: disable ? "" : email.value.trim(),
      AppPassword: disable ? "" : appPassword.value,
      Password: password.value,
    });
    appPassword.value = "";
    password.value = "";
    await load();
    message.value = disable
      ? "Envio de e-mail desativado."
      : "Configuração de e-mail salva para esta sessão do servidor.";
  } catch (e) {
    error.value = e;
  } finally {
    busy.value = false;
  }
}

async function test() {
  if (busy.value) return;
  busy.value = true;
  error.value = null;
  message.value = "";
  try {
    message.value = await api("mailTest");
  } catch (e) {
    error.value = e;
  } finally {
    busy.value = false;
  }
}

onMounted(load);
</script>

<template>
  <section class="settings-card">
    <div class="card-head">
      <h2>Envio de e-mail (Gmail)</h2>
      <span class="badge" :class="sender ? 'accent' : ''">
        {{ sender ? `Ativo (${sender})` : "Envio desativado" }}
      </span>
    </div>
    <p class="muted">
      Configure uma conta Gmail com senha de aplicativo (16 caracteres). A senha
      de app nunca é exibida de volta e permanece apenas na memória do servidor.
    </p>
    <form ref="formEl" class="settings-form" novalidate @submit.prevent="save(false)">
      <label>
        Remetente Gmail
        <input
          type="email"
          v-model="email"
          placeholder="seuemail@gmail.com"
          autocomplete="email"
          required
          :aria-invalid="Boolean(fieldErrors.email)"
          :aria-describedby="fieldErrors.email ? 'mail-email-err' : undefined"
          @input="delete fieldErrors.email"
        />
        <FieldError id="mail-email-err" :message="fieldErrors.email" />
      </label>
      <label>
        Senha de aplicativo do Gmail (16 caracteres)
        <input
          type="password"
          v-model="appPassword"
          placeholder="xxxx xxxx xxxx xxxx"
          autocomplete="off"
          required
          :aria-invalid="Boolean(fieldErrors.appPassword)"
          :aria-describedby="fieldErrors.appPassword ? 'mail-apppass-err' : undefined"
          @input="delete fieldErrors.appPassword"
        />
        <FieldError id="mail-apppass-err" :message="fieldErrors.appPassword" />
      </label>
      <label>
        Sua senha atual de administrador
        <input
          type="password"
          v-model="password"
          autocomplete="current-password"
          required
          :aria-invalid="Boolean(fieldErrors.password)"
          :aria-describedby="fieldErrors.password ? 'mail-pass-err' : undefined"
          @input="delete fieldErrors.password"
        />
        <FieldError id="mail-pass-err" :message="fieldErrors.password" />
      </label>
      <div class="bar left-actions">
        <button class="primary" type="submit" :disabled="busy">
          Salvar configuração
        </button>
        <button
          type="button"
          :disabled="busy || !sender"
          @click="test"
        >
          Enviar e-mail de teste
        </button>
        <button
          v-if="sender"
          type="button"
          class="danger"
          :disabled="busy"
          @click="save(true)"
        >
          Desativar envio
        </button>
      </div>
    </form>
    <p v-if="message" role="status">{{ message }}</p>
    <ErrorCard v-if="error" :error="error" variant="inline" @retry="load" />
  </section>
</template>
