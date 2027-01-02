<script setup lang="ts">
import { getAnnouncementList } from '~/composables/api/announcement';

defineProps<{ banner?: boolean }>();
const card = useTemplateRef('card');
defineExpose({ card });

const { data } = await useAsyncData('announcement:latest', () => getAnnouncementList(1, 1));
const latest = computed(() => data.value?.list[0]);
const selectedId = ref<number>();
</script>

<template>
  <div v-if="latest" ref="card" :class="banner ? 'home-announcement' : 'card-widget'">
    <div :class="banner ? 'announcement-banner' : 'announcement-sidebar'">
      <a
        :href="`/announcements/${latest.id}`"
        class="latest"
        aria-haspopup="dialog"
        @click.exact.prevent="selectedId = latest.id"
      >
        <i v-if="banner" class="ri-megaphone-line" aria-hidden="true" />
        <span>{{ latest.title || $t('nav.announcement') }}</span>
        <time v-if="!banner" :datetime="latest.published_at">{{
          formatDate(latest.published_at)
        }}</time>
      </a>
      <NuxtLink to="/announcements" class="center-link">
        <i v-if="!banner" class="ri-megaphone-line" aria-hidden="true" />
        {{ $t('nav.announcementCenter') }}
        <i class="ri-arrow-right-s-line" aria-hidden="true" />
      </NuxtLink>
    </div>
  </div>
  <FeaturesModalsAnnouncementModal
    v-if="selectedId"
    :id="selectedId"
    :key="selectedId"
    @close="selectedId = undefined"
  />
</template>

<style lang="scss" scoped>
@use '@/assets/css/mixins' as *;

.home-announcement {
  margin: 0 auto 20px;
  padding: 0 15px;
  max-width: 1200px;

  @media (max-width: 900px) {
    padding: 0 12px;
  }
}

.latest,
.center-link {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;

  &:hover {
    color: var(--theme-color);
  }
}

.ri-megaphone-line {
  color: #e03131;
  font-size: 1.2em;
}

.announcement-banner {
  @extend .cardHover;
  display: flex;
  align-items: center;
  padding: 0 clamp(12px, 3vw, 20px);
  gap: 14px;

  .latest {
    flex: 1;
    padding: 10px 0;

    span {
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
  }

  .center-link {
    flex: none;
    gap: 3px;
    padding: 8px 0;
    color: var(--prose-light);
    font-size: 0.9rem;
    &:hover {
      color: var(--theme-color);
    }
  }
}

.announcement-sidebar {
  display: flex;
  flex-direction: column-reverse;
  gap: 8px;

  .center-link {
    font-size: 1.15rem;
    .ri-arrow-right-s-line {
      margin-left: auto;
    }
  }

  .latest {
    flex-direction: column;
    align-items: flex-start;
    gap: 4px;
    line-height: 1.65;
    overflow-wrap: anywhere;
  }

  time {
    color: var(--prose-light);
    font-size: 0.85rem;
  }
}
</style>
