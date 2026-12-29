<script setup lang="ts">
import { ref } from "vue";
import ErrorCard from "./ErrorCard.vue";

const dialog = ref<HTMLDialogElement>(),
  title = ref(""),
  detail = ref(""),
  busy = ref(false),
  error = ref<unknown>(null);
let run: () => Promise<void>;
function ask(question: string, info: string, action: () => Promise<void>) {
  title.value = question;
  detail.value = info;
  run = action;
  error.value = null;
  dialog.value?.showModal();
}
defineExpose({ ask });
async function confirm() {
  if (busy.value) return;
  busy.value = true;
  error.value = null;
  try {
    await run();
    dialog.value?.close();
  } catch (e) {
    error.value = e;
  } finally {
    busy.value = false;
  }
}
</script>
<template>
  <dialog
    v-dismiss="() => null"
    ref="dialog"
    class="delete-dialog"
    :aria-label="title"
    @cancel="busy && $event.preventDefault()"
  >
    <form @submit.prevent="confirm">
      <h2>{{ title }}</h2>
      <p>{{ detail }}</p>
      <ErrorCard v-if="error" :error="error" variant="inline" />
      <div class="bar">
        <button
          autofocus
          type="button"
          :disabled="busy"
          @click="dialog?.close()"
        >
          Cancelar</button
        ><button class="primary" :disabled="busy">Confirmar</button>
      </div>
    </form>
  </dialog>
</template>
