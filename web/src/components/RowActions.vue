<script setup lang="ts">
import { Banknote, Pencil, Trash2 } from "lucide-vue-next";
defineProps<{
  name: string;
  edit: boolean;
  remove: boolean;
  pay?: boolean;
  payTitle?: string;
  payDisabled?: boolean;
  payDone?: boolean;
  editDisabled?: boolean;
  editTitle?: string;
  removeDisabled?: boolean;
  removeTitle?: string;
}>();
defineEmits<{ edit: []; remove: []; pay: [] }>();
</script>
<template>
  <span class="row-actions" @dblclick.stop>
    <button
      type="button"
      v-if="pay"
      :class="{ done: payDone }"
      :disabled="payDisabled"
      :aria-label="payTitle || 'Pagar ' + name"
      :title="payTitle || (payDone ? 'Pago' : 'Pagar')"
      @click.stop="$emit('pay')"
    >
      <Banknote :size="17" />
    </button>
    <button
      type="button"
      v-if="edit"
      :disabled="editDisabled"
      :aria-label="'Editar ' + name"
      :title="editTitle || (editDisabled ? 'Despesa com pagamento registrado' : 'Editar')"
      @click.stop="$emit('edit')"
    >
      <Pencil :size="17" />
    </button>
    <button
      type="button"
      v-if="remove"
      class="remove"
      :disabled="removeDisabled"
      :aria-label="'Excluir ' + name"
      :title="removeTitle || (removeDisabled ? 'Despesa com pagamento registrado' : 'Excluir')"
      @click.stop="$emit('remove')"
    >
      <Trash2 :size="17" />
    </button>
  </span>
</template>
