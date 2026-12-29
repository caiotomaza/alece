<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from "vue";
import {
  AlertCircle,
  Check,
  ChevronRight,
  Clock,
  Copy,
  RefreshCw,
  ShieldAlert,
  WifiOff,
  X,
} from "lucide-vue-next";
import { copyText } from "../finance";
import { describeError, type DetailedError } from "../lib/errors";

const props = withDefaults(
  defineProps<{
    error: unknown;
    variant?: "inline" | "banner" | "panel";
    endpoint?: string;
    retryable?: boolean;
    dismissible?: boolean;
    retryLabel?: string;
  }>(),
  {
    variant: "inline",
    retryable: undefined,
    dismissible: false,
    retryLabel: "Tentar novamente",
  },
);

const emit = defineEmits<{
  retry: [];
  dismiss: [];
}>();

const hasError = computed(() => {
  if (!props.error) return false;
  if (typeof props.error === "string") return props.error.trim().length > 0;
  return true;
});

const detail = computed<DetailedError | null>(() => {
  if (!hasError.value) return null;
  return describeError(props.error, { endpoint: props.endpoint });
});

const showRetry = computed(() => {
  if (!detail.value) return false;
  if (props.retryable !== undefined) return props.retryable;
  return detail.value.retryable;
});

const iconComponent = computed(() => {
  switch (detail.value?.category) {
    case "network":
      return WifiOff;
    case "timeout":
      return Clock;
    case "permission":
    case "blocked":
    case "rate_limit":
    case "auth":
      return ShieldAlert;
    default:
      return AlertCircle;
  }
});

const pulseKey = ref(0);
watch(
  () => [detail.value?.title, detail.value?.technical],
  () => {
    if (hasError.value) pulseKey.value++;
  },
);

const copied = ref(false);
let copyTimer: number | null = null;

async function copyTechnical() {
  if (!detail.value) return;
  const text = [
    `Erro: ${detail.value.title}`,
    `Causa: ${detail.value.cause}`,
    detail.value.technical,
  ].join("\n");
  const ok = await copyText(text);
  if (ok) {
    copied.value = true;
    if (copyTimer !== null) window.clearTimeout(copyTimer);
    copyTimer = window.setTimeout(() => {
      copied.value = false;
      copyTimer = null;
    }, 2000);
  }
}

onUnmounted(() => {
  if (copyTimer !== null) {
    window.clearTimeout(copyTimer);
    copyTimer = null;
  }
});
</script>

<template>
  <div
    v-if="detail"
    :key="pulseKey"
    class="error-card"
    :class="[
      `error-card--${variant}`,
      detail.isDenial ? 'error-card--denial' : 'error-card--fault',
    ]"
    role="alert"
    aria-live="assertive"
  >
    <div class="error-card__head">
      <span class="error-card__icon" aria-hidden="true">
        <component :is="iconComponent" :size="variant === 'panel' ? 22 : 18" />
      </span>
      <div class="error-card__body">
        <strong class="error-card__title">{{ detail.title }}</strong>
        <p class="error-card__cause">{{ detail.cause }}</p>
        <p class="error-card__action">{{ detail.action }}</p>
      </div>
      <button
        v-if="dismissible"
        type="button"
        class="error-card__close"
        aria-label="Fechar aviso"
        @click="emit('dismiss')"
      >
        <X :size="16" aria-hidden="true" />
      </button>
    </div>

    <div class="error-card__footer">
      <button
        v-if="showRetry"
        type="button"
        class="error-card__retry"
        @click="emit('retry')"
      >
        <RefreshCw :size="14" aria-hidden="true" />
        {{ retryLabel }}
      </button>

      <details class="error-card__details">
        <summary>
          <ChevronRight :size="14" class="error-card__chev" aria-hidden="true" />
          Detalhes técnicos
        </summary>
        <div class="error-card__tech-box">
          <pre>{{ detail.technical }}</pre>
          <button
            type="button"
            class="error-card__copy"
            @click="copyTechnical"
          >
            <Check v-if="copied" :size="13" aria-hidden="true" />
            <Copy v-else :size="13" aria-hidden="true" />
            {{ copied ? "Copiado" : "Copiar diagnóstico" }}
          </button>
        </div>
      </details>
    </div>
  </div>
</template>
