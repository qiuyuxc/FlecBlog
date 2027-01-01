<script setup lang="ts">
import { getAnnouncementList } from '~/composables/api/announcement';

definePageMeta({ showSidebar: false });

const { title } = usePageSeo({
  path: '/announcements',
  title: $t('nav.announcementCenter'),
  description: $t('seo.announcementsDescription'),
});
const pageSize = 12;
const selectedId = ref<number>();
const { page, changePage } = usePageQuery();
const { data, status, error } = await useAsyncData(
  () => `announcements:${page.value}`,
  () => getAnnouncementList(page.value, pageSize)
);
</script>

<template>
  <section class="announcement-center">
    <h1>{{ title }}</h1>
    <p v-if="status === 'pending'" role="status">{{ $t('common.loadingEllipsis') }}</p>
    <p v-else-if="error" role="alert">{{ error.message }}</p>
    <template v-else-if="data?.list.length">
      <ol>
        <li v-for="item in data.list" :key="item.id">
          <a
            :href="`/announcements/${item.id}${page > 1 ? `?page=${page}` : ''}`"
            aria-haspopup="dialog"
            @click.exact.prevent="selectedId = item.id"
          >
            <time :datetime="item.published_at">{{ formatDate(item.published_at) }}</time>
            <span>{{ item.title || $t('nav.announcement') }}</span>
            <i class="ri-arrow-right-s-line" aria-hidden="true" />
          </a>
        </li>
      </ol>
      <UiPagination
        :total="data.total"
        :current-page="page"
        :page-size="pageSize"
        @change="changePage"
      />
    </template>
    <NuxtLink v-else-if="page > 1" to="/announcements">{{ $t('nav.announcementCenter') }}</NuxtLink>
    <p v-else>{{ $t('common.noAnnouncements') }}</p>
    <FeaturesModalsAnnouncementModal
      v-if="selectedId"
      :id="selectedId"
      :key="selectedId"
      @close="selectedId = undefined"
    />
  </section>
</template>

<style lang="scss" scoped>
@use '@/assets/css/mixins' as *;

.announcement-center {
  @extend .cardHover;
  max-width: 780px;
  margin: 0 auto;
  padding: clamp(22px, 5vw, 46px);

  h1 {
    color: var(--prose-heading);
    font-size: clamp(1.5rem, 4vw, 2rem);
    margin-bottom: 24px;
  }
}

ol {
  margin: 0;
  padding: 0;
}

li {
  position: relative;

  &:not(:last-child)::before {
    content: '';
    position: absolute;
    top: 24px;
    left: 5px;
    height: 100%;
    width: 1px;
    background: var(--flec-border);
  }

  a {
    position: relative;
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 4px 12px;
    padding: 14px 0 16px 28px;
    line-height: 1.5;

    &::before {
      content: '';
      position: absolute;
      top: 19px;
      left: 0;
      width: 11px;
      height: 11px;
      border-radius: 50%;
      border: 2px solid var(--theme-color);
      background: var(--flec-card-bg);
    }

    &:hover,
    &:focus-visible {
      color: var(--theme-color);
      &::before {
        background: var(--theme-color);
      }
    }
  }

  time {
    font-size: 0.875rem;
    color: var(--prose-light);
    font-variant-numeric: tabular-nums;
  }

  span {
    font-size: 1.15rem;
    overflow-wrap: anywhere;
  }

  i {
    grid-column: 2;
    grid-row: 1 / 3;
    font-size: 1.25rem;
  }
}
</style>
