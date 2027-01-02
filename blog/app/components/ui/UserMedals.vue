<script setup lang="ts">
import type { UserMedal } from '~~/types/user';

defineProps<{ medals?: UserMedal[]; showNames?: boolean }>();

function threshold(minutes: number) {
  if (minutes === 0) return $t('medal.registered');
  if (minutes % 1440 === 0) return $t('medal.days', { n: minutes / 1440 });
  if (minutes % 60 === 0) return $t('medal.hours', { n: minutes / 60 });
  return $t('medal.minutes', { n: minutes });
}
</script>

<template>
  <span v-if="medals?.length" class="user-medals" :class="{ named: showNames }">
    <span
      v-for="medal in medals"
      :key="medal.id"
      class="medal"
      :title="`${medal.name} · ${threshold(medal.minutes)}`"
      role="img"
      :aria-label="`${medal.name} · ${threshold(medal.minutes)}`"
    >
      {{ medal.icon }}<span v-if="showNames">{{ medal.name }}</span>
    </span>
  </span>
</template>

<style scoped lang="scss">
.user-medals {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 3px;
  margin-inline-start: 5px;
  max-width: 100%;
  vertical-align: middle;
  color: var(--font-color);
  font-size: 0.88rem;
  line-height: 1.4;
  overflow-wrap: anywhere;

  &.named {
    gap: 6px;
    justify-content: flex-end;

    .medal {
      padding: 4px 8px;
      border: 1px solid var(--flec-border);
      background: var(--flec-card-bg);
      border-radius: 6px;

      span {
        margin-inline-start: 5px;
      }
    }
  }
}
</style>
