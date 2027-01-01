<script lang="ts" setup>
import type { Moment } from '~~/types';

// 动态列表
const { themeConfig } = useTheme();
const { data } = await useMomentList(() => Number(themeConfig.value.moments_size) || 30);
const moments = computed(() => data.value?.list ?? []);

// 当前显示的动态索引
const currentIndex = ref(0);

// 当前显示的动态
const currentMoment = computed(() => moments.value[currentIndex.value]);

const icons: Record<string, string> = {
  image: 'ri-image-fill',
  video: 'ri-video-fill',
  link: 'ri-link',
  music: 'ri-music-2-fill',
};

// 获取动态包含的内容类型
const getContentTypes = (moment: Moment) => {
  const types: string[] = [];
  if (moment.content.images && moment.content.images.length > 0) {
    types.push('image');
  }
  if (moment.content.video) {
    types.push('video');
  }
  if (moment.content.link) {
    types.push('link');
  }
  if (moment.content.music) {
    types.push('music');
  }
  return types;
};

// 下一条
const nextMoment = () => {
  currentIndex.value = (currentIndex.value + 1) % moments.value.length;
};

// 自动轮播
let timer: number | null = null;

const startAutoPlay = () => {
  stopAutoPlay();
  timer = window.setInterval(nextMoment, 3000);
};

const stopAutoPlay = () => {
  if (timer) {
    clearInterval(timer);
    timer = null;
  }
};

// 初始化
onMounted(() => {
  if (moments.value.length > 1) {
    startAutoPlay();
  }
});

onUnmounted(() => {
  stopAutoPlay();
});

// 鼠标悬停停止轮播
const onMouseEnter = stopAutoPlay;
const onMouseLeave = () => {
  if (moments.value.length > 1) {
    startAutoPlay();
  }
};
</script>

<template>
  <div
    v-if="currentMoment"
    class="card-widget moment-widget"
    @mouseenter="onMouseEnter"
    @mouseleave="onMouseLeave"
  >
    <NuxtLink to="/moment" class="item-headline">
      <i class="ri-send-ins-line" />{{ $t('moment.title') }}
      <i class="ri-arrow-right-s-line more-link" />
    </NuxtLink>
    <NuxtLink :to="{ path: '/moment', query: { moment: currentMoment.id } }" class="widget-center">
      <Transition name="slide" mode="out-in">
        <div :key="currentMoment.id" class="moment-content-wrapper">
          <span class="moment-content">{{ currentMoment.content.text }}</span>
          <span class="content-icons">
            <i v-for="type in getContentTypes(currentMoment)" :key="type" :class="icons[type]" />
          </span>
        </div>
      </Transition>
    </NuxtLink>
  </div>
</template>

<style lang="scss" scoped>
.widget-center {
  display: block;
  overflow: hidden;
}

.moment-content-wrapper {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 2em;
}

.moment-content {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.content-icons {
  display: flex;
  gap: 4px;
  color: var(--theme-meta-color);
}

.slide-enter-active,
.slide-leave-active {
  transition: all 0.3s ease;
}

.slide-enter-from {
  opacity: 0;
  transform: translateY(20px);
}

.slide-leave-to {
  opacity: 0;
  transform: translateY(-20px);
}
</style>
