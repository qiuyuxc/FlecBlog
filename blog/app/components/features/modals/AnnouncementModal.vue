<script setup lang="ts">
import { getAnnouncement } from '~/composables/api/announcement';

const props = defineProps<{ id: number }>();
const emit = defineEmits<{ close: [] }>();
const { data: item, error } = useLazyAsyncData(`announcement:${props.id}`, () =>
  getAnnouncement(props.id)
);
const title = computed(() => item.value?.title || $t('nav.announcement'));
const body = ref<HTMLElement>();

const close = () => emit('close');
onKeyStroke('Escape', close);
if (import.meta.client) {
  const trigger = document.activeElement;
  useScrollLock(document.documentElement, true);
  onMounted(() => body.value?.focus({ preventScroll: true }));
  onUnmounted(() => {
    if (trigger instanceof HTMLElement) trigger.focus({ preventScroll: true });
  });
}
</script>

<template>
  <UiBaseDialog
    :model-value="true"
    :title="title"
    role="dialog"
    aria-modal="true"
    :aria-label="title"
    style="--dialog-width: 560px"
    @update:model-value="close"
    @confirm="close"
  >
    <div ref="body" tabindex="-1" class="announcement-body" aria-live="polite">
      <p v-if="error" role="alert">{{ error.message }}</p>
      <template v-else-if="item">
        <time :datetime="item.published_at">{{ formatDate(item.published_at) }}</time>
        <FeaturesAnnouncementContent :content="item.content" />
      </template>
      <p v-else>{{ $t('common.loadingEllipsis') }}</p>
    </div>
  </UiBaseDialog>
</template>

<style scoped>
.announcement-body {
  text-align: left;
  outline: none;
}

time {
  display: block;
  margin-bottom: 12px;
  color: var(--prose-light);
  font-size: 0.875rem;
}
</style>
