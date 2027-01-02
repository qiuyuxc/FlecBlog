<script setup lang="ts">
interface Advertisement {
  position: 'home' | 'article' | 'sidebar' | 'footer';
  title?: string;
  image?: string;
  url?: string;
}

const props = defineProps<{ position: Advertisement['position'] }>();
const { themeConfig } = useTheme();
const failed = ref(new Set<string>());
const ads = computed(() => {
  if (parseJSON<boolean>(themeConfig.value.ads_enabled, false) !== true) return [];
  const slots = parseJSON<Advertisement[]>(themeConfig.value.ad_slots, []);
  if (!Array.isArray(slots)) return [];
  return slots.flatMap(slot => {
    if (slot?.position !== props.position) return [];
    const title = slot.title?.trim();
    const image = themeImage(slot.image);
    const showImage = image && !failed.value.has(image);
    if (!title && !showImage) return [];
    return [{ title, image: showImage ? image : '', url: themeLink(slot.url) }];
  });
});

const images = useTemplateRef<HTMLImageElement[]>('images');

function setImageRatio(image: HTMLImageElement) {
  if (props.position === 'footer' && image.naturalWidth) {
    image.style.setProperty('--image-ratio', String(image.naturalHeight / image.naturalWidth));
  }
}

onMounted(() => images.value?.forEach(setImageRatio));
</script>

<template>
  <div v-if="ads.length" class="placements" :class="position">
    <component
      :is="ad.url ? 'a' : 'div'"
      v-for="(ad, index) in ads"
      :key="index"
      class="placement"
      :class="{ banner: ad.image }"
      :href="ad.url || undefined"
      :rel="ad.url ? 'sponsored noopener noreferrer' : undefined"
      :target="ad.url ? '_blank' : undefined"
    >
      <img
        v-if="ad.image"
        ref="images"
        :src="ad.image"
        :alt="ad.title || $t('common.ad')"
        loading="lazy"
        decoding="async"
        referrerpolicy="no-referrer"
        @load="setImageRatio($event.currentTarget as HTMLImageElement)"
        @error="failed.add(ad.image)"
      />
      <span v-else>{{ ad.title }}</span>
      <small>{{ $t('common.ad') }}</small>
    </component>
  </div>
</template>

<style scoped lang="scss">
.placements {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
  margin-bottom: 20px;

  &.article {
    margin: 20px 0;
  }

  &.footer .banner {
    container-type: inline-size;

    img {
      // 横向与评论区外框对齐，高度按文章内的图片宽度计算。
      height: calc((100cqw - 2 * var(--post-padding)) * var(--image-ratio));
      object-fit: cover;
    }

    @media (max-width: 900px) {
      height: calc(var(--announcement-height) * 0.75);

      img {
        height: 100%;
      }
    }
  }
}

.placement {
  position: relative;
  overflow: hidden;
  display: flex;
  gap: 12px;
  align-items: center;
  justify-content: space-between;
  background: var(--flec-card-bg);
  border: 1px solid var(--flec-border);
  border-radius: 12px;
  color: var(--font-color);
  overflow-wrap: anywhere;

  &:not(.banner) {
    padding: 14px 18px;
  }

  img {
    display: block;
    width: 100%;
    height: auto;
  }

  small {
    flex-shrink: 0;
    font-size: 0.75rem;
    color: var(--theme-meta-color);
  }

  &.banner small {
    position: absolute;
    right: 8px;
    bottom: 8px;
    background: rgb(0 0 0 / 65%);
    color: white;
    border-radius: 4px;
    padding: 0 6px;
  }
}

a.placement:hover {
  color: var(--flec-btn);
  border-color: currentColor;
}
</style>
