<script setup lang="ts">
import { AlertCircle } from "lucide-vue-next";

defineProps<{
  id?: string;
  message?: string;
}>();
</script>

<template>
  <p
    v-if="message"
    :id="id"
    class="field-error"
    role="alert"
    aria-live="polite"
  >
    <AlertCircle :size="14" aria-hidden="true" />
    <span>{{ message }}</span>
  </p>
</template>
