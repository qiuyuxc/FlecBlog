<script setup lang="ts">
import { getAnnouncement } from '~/composables/api/announcement';

definePageMeta({
  showSidebar: false,
  key: route => route.path,
  validate: route => /^[1-9]\d*$/.test(String(route.params.id)),
});

const route = useRoute();
const id = Number(route.params.id);
const { page } = usePageQuery();
const { data: item, error } = await useAsyncData(`announcement:${id}`, () => getAnnouncement(id));
if (error.value || !item.value) {
  const status = error.value?.statusCode;
  throw createError({ statusCode: status === 400 || status === 404 ? 404 : 502, fatal: true });
}

const title = item.value.title || $t('nav.announcement');
useSeoMeta({ title, ogTitle: title, ogType: 'article' });
</script>

<template>
  <article v-if="item" class="announcement-detail">
    <NuxtLink
      class="back-link"
      :to="{ path: '/announcements', query: { page: page > 1 ? page : undefined } }"
    >
      <i class="ri-arrow-left-line" aria-hidden="true" />
      {{ $t('nav.announcementCenter') }}
    </NuxtLink>
    <header>
      <h1>{{ title }}</h1>
      <time :datetime="item.published_at">{{ formatDate(item.published_at) }}</time>
    </header>
    <FeaturesAnnouncementContent :content="item.content" />
  </article>
</template>

<style lang="scss" scoped>
@use '@/assets/css/mixins' as *;

.announcement-detail {
  @extend .cardHover;
  max-width: 780px;
  margin: 0 auto;
  padding: clamp(22px, 5vw, 46px);
  overflow-wrap: anywhere;
}

.back-link {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--prose-light);
  &:hover {
    color: var(--theme-color);
  }
}

header {
  margin: 24px 0;
  padding-bottom: 20px;
  border-bottom: 1px solid var(--flec-border);
  h1 {
    color: var(--prose-heading);
    font-size: clamp(1.5rem, 4vw, 2rem);
    margin-bottom: 8px;
  }
  time {
    color: var(--prose-light);
    font-size: 0.9rem;
  }
}
</style>
