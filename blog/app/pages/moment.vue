<script lang="ts" setup>
import mediumZoom from 'medium-zoom';

definePageMeta({ showSidebar: false });

const { basicConfig } = useSysConfig();
const route = useRoute();
const avatarUrl = computed(() => basicConfig.value.author_avatar || '/avatar.webp');
const pageSize = 12;
const { page, changePage } = usePageQuery();
const selectedId = computed(() => {
  const id = Number(route.query.moment);
  return Number.isSafeInteger(id) && id > 0 ? id : undefined;
});
const { title } = usePageSeo({
  path: '/moment',
  title: $t('moment.title'),
  description: $t('moment.description'),
});

const { data, status, error } = await useMomentList(pageSize, {
  page,
  withComments: true,
  id: selectedId,
});
const moments = computed(() => data.value?.list ?? []);
const active = ref<number | null>(null);
const feed = ref<HTMLElement>();
let zoom: ReturnType<typeof mediumZoom> | undefined;

function attachImages() {
  zoom?.detach();
  const images = feed.value?.querySelectorAll<HTMLImageElement>('.moment-images img');
  if (images?.length) {
    zoom = mediumZoom(images, { margin: 24, background: 'rgba(0, 0, 0, 0.9)', scrollOffset: 48 });
  }
}

function locateComment() {
  if (/^#comment-\d+$/.test(route.hash) && feed.value?.querySelector(route.hash)) {
    scrollToElement(route.hash);
  }
}

onMounted(() => {
  attachImages();
  locateComment();
  if (basicConfig.value.emojis) void loadEmojiMap(basicConfig.value.emojis);
});
watch(
  moments,
  () => {
    active.value = null;
    attachImages();
    locateComment();
  },
  { flush: 'post' }
);
watch(() => route.hash, locateComment, { flush: 'post' });
onUnmounted(() => zoom?.detach());
</script>

<template>
  <div id="moment-page">
    <header class="page-heading">
      <h1>{{ title }}</h1>
      <NuxtLink v-if="selectedId || (page > 1 && !moments.length)" to="/moment">
        {{ $t('moment.all') }}
      </NuxtLink>
    </header>
    <p v-if="status === 'pending'" class="moment-tip">{{ $t('common.loadingEllipsis') }}</p>
    <p v-else-if="error" class="moment-tip" role="alert">{{ error.message }}</p>
    <p v-else-if="!moments.length" class="moment-tip">{{ $t('common.noMoments') }}</p>
    <div v-else ref="feed">
      <article
        v-for="moment in moments"
        :id="`moment-${moment.id}`"
        :key="moment.id"
        class="moment-item"
      >
        <img
          class="moment-avatar"
          :src="avatarUrl"
          width="46"
          height="46"
          loading="lazy"
          decoding="async"
          alt=""
        />
        <div class="moment-content">
          <div class="moment-author">{{ basicConfig.author || basicConfig.title }}</div>
          <div v-if="moment.content.text" class="moment-text">{{ moment.content.text }}</div>
          <div
            v-if="moment.content.images?.length"
            class="moment-images"
            :class="`images-${moment.content.images.length}`"
          >
            <img
              v-for="(image, index) in moment.content.images"
              :key="index"
              :src="image"
              :alt="$t('moment.imageAlt', { n: index + 1 })"
              loading="lazy"
              decoding="async"
            />
          </div>

          <!-- 视频内容 -->
          <div v-if="moment.content.video" class="moment-video">
            <video
              v-if="!moment.content.video.platform || moment.content.video.platform === 'local'"
              :src="moment.content.video.url"
              controls
              preload="none"
            />

            <iframe
              v-else-if="moment.content.video.platform === 'bilibili'"
              loading="lazy"
              :title="$t('moment.videoType')"
              :src="`//player.bilibili.com/player.html?bvid=${moment.content.video.video_id}&autoplay=0`"
              scrolling="no"
              border="0"
              frameborder="no"
              framespacing="0"
              allowfullscreen="true"
            />

            <iframe
              v-else-if="moment.content.video.platform === 'youtube'"
              loading="lazy"
              :title="$t('moment.videoType')"
              :src="`https://www.youtube.com/embed/${moment.content.video.video_id}`"
              frameborder="0"
              allow="
                accelerometer;
                autoplay;
                clipboard-write;
                encrypted-media;
                gyroscope;
                picture-in-picture;
              "
              allowfullscreen
            />
          </div>

          <!-- 音频内容 -->
          <div v-if="moment.content.audio" class="moment-audio">
            <audio :src="moment.content.audio.url" controls preload="none" />
          </div>

          <!-- 音乐内容 -->
          <div v-if="moment.content.music" class="moment-music">
            <FeaturesMomentMusicPlayer
              :key="`${moment.content.music.server}:${moment.content.music.type}:${moment.content.music.id}`"
              :moment-id="moment.id"
              :music="moment.content.music"
            />
          </div>

          <!-- 链接内容 -->
          <a
            v-if="moment.content.link"
            :href="moment.content.link.url"
            target="_blank"
            rel="noopener noreferrer"
            class="moment-link"
          >
            <img
              v-if="moment.content.link.favicon"
              decoding="async"
              :src="moment.content.link.favicon"
              alt=""
              loading="lazy"
              class="link-favicon"
            />
            <div class="link-info">
              <div class="link-title">{{ moment.content.link.title }}</div>
              <div class="link-url">{{ moment.content.link.url }}</div>
            </div>
            <i class="ri-external-link-line" />
          </a>
          <div v-if="moment.content.location || moment.content.tags" class="moment-info">
            <span v-if="moment.content.location">
              <i class="ri-map-pin-line" /> {{ moment.content.location }}
            </span>
            <span v-if="moment.content.tags">
              <i class="ri-price-tag-3-line" /> {{ moment.content.tags }}
            </span>
          </div>
          <FeaturesMomentConversation v-model:active="active" :moment="moment" />
        </div>
      </article>
    </div>
    <UiPagination
      v-if="!selectedId && data && moments.length"
      :total="data.total"
      :current-page="page"
      :page-size="pageSize"
      @change="changePage"
    />
  </div>
</template>

<style>
.medium-zoom-overlay {
  z-index: 9999 !important;
}
.medium-zoom-image--opened {
  z-index: 10000 !important;
}
</style>

<style lang="scss" scoped>
@use '@/assets/css/mixins' as *;

#moment-page {
  @extend .cardHover;
  max-width: 780px;
  margin: 0 auto;
  padding: 28px 38px;
  color: var(--flec-moment-font);
}

.page-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  h1 {
    margin: 0;
    font-size: 1.75rem;
  }
  a {
    color: var(--theme-color);
  }
}

.moment-item {
  display: grid;
  grid-template-columns: 46px minmax(0, 1fr);
  gap: 14px;
  padding: 26px 0 20px;
  scroll-margin-top: 80px;
  & + & {
    border-top: 1px solid var(--flec-moment-divider);
  }
}

.moment-avatar {
  border-radius: 8px;
  object-fit: cover;
  background: var(--flec-moment-card-bg);
}

.moment-content {
  overflow-wrap: anywhere;
}
.moment-author {
  line-height: 1.45;
  font-weight: 600;
  color: var(--theme-color);
}
.moment-text {
  white-space: pre-wrap;
  line-height: 1.7;
  margin-top: 4px;
}

.moment-images {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 5px;
  margin-top: 12px;
  max-width: 450px;

  img {
    display: block;
    width: 100%;
    aspect-ratio: 1;
    border-radius: 4px;
    object-fit: cover;
    background: var(--flec-moment-card-bg);
  }

  &.images-2,
  &.images-4 {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    max-width: 300px;
  }
  &.images-1 {
    grid-template-columns: minmax(0, 1fr);
    max-width: 380px;
    img {
      width: auto;
      max-width: 100%;
      max-height: 460px;
      aspect-ratio: auto 4 / 3;
      object-fit: contain;
    }
  }
}

.moment-video,
.moment-audio,
.moment-music,
.moment-link {
  margin-top: 12px;
  max-width: 490px;
  border-radius: 6px;
  overflow: hidden;
}
.moment-video :is(video, iframe) {
  display: block;
  border: 0;
  aspect-ratio: 16 / 9;
  width: 100%;
  height: auto;
  background: #111;
}
.moment-audio audio {
  width: 100%;
}
.moment-link {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px;
  text-decoration: none;
  background: var(--flec-moment-card-bg);
  color: inherit;
  .link-favicon {
    width: 38px;
    height: 38px;
    border-radius: 4px;
  }
  .link-info {
    flex: 1;
    min-width: 0;
  }
  .link-title,
  .link-url {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .link-url {
    color: var(--theme-meta-color);
    font-size: 0.78rem;
  }
}
.moment-info {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 12px;
  margin-top: 10px;
  font-size: 0.85rem;
  color: var(--theme-color);
}
.moment-tip {
  margin: 8px 0;
  text-align: center;
  color: var(--theme-meta-color);
  font-size: 0.85rem;
}

@media (max-width: 640px) {
  #moment-page {
    padding: 18px 14px;
  }
  .moment-item {
    grid-template-columns: 36px minmax(0, 1fr);
    gap: 10px;
    padding: 20px 0 16px;
  }
  .moment-avatar {
    width: 36px;
    height: 36px;
  }
  .moment-images {
    gap: 4px;
  }
  .moment-content :deep(.composer) {
    margin-left: -46px;
  }
}
</style>
