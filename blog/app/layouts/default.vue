<script lang="ts" setup>
import Navbar from '@/components/layouts/navbar/index.vue';
import Header from '@/components/layouts/header/index.vue';
import Sidebar from '@/components/layouts/sidebar/index.vue';
import Footer from '@/components/layouts/footer/index.vue';
import FloatButton from '@/components/ui/FloatButton.vue';

const route = useRoute();
const showSidebar = computed(() => (route.meta.showSidebar as boolean | undefined) ?? true);
const sidebar = useTemplateRef('sidebar');
const announcementHeight = computed(() => {
  const height = sidebar.value?.announcementHeight;
  return height ? `${height}px` : undefined;
});
</script>

<template>
  <div class="layout-wrapper">
    <Navbar />
    <Header />
    <main class="page-main">
      <LayoutsSidebarAnnouncementCard v-if="route.path === '/'" banner />
      <div class="main-layout" :class="{ 'with-sidebar': showSidebar }">
        <div class="columns">
          <div class="main-content">
            <slot />
          </div>
          <Sidebar v-if="showSidebar" ref="sidebar" />
        </div>
        <UiAdSlot
          position="footer"
          class="footer-ads"
          :style="{ '--announcement-height': announcementHeight }"
        />
      </div>
    </main>
    <Footer />
    <FloatButton />
  </div>
</template>

<style lang="scss" scoped>
@use '@/assets/css/mixins' as *;

.layout-wrapper {
  display: flex;
  flex-direction: column;
  min-height: 100vh;
}

.page-main {
  --post-padding: 40px;

  background: var(--flec-page-bg);
  width: 100%;
  padding: 40px 0;
  flex: 1;

  @media (max-width: 1024px) {
    --post-padding: 30px;
  }

  @media (max-width: 768px) {
    --post-padding: 18px;
  }

  .main-layout {
    position: relative;
    margin: 0 auto;
    padding: 0 15px;
    max-width: 1200px;
    width: 100%;

    .columns {
      display: flex;
    }

    .main-content {
      width: 100%;
      transition: width 0.3s ease;
    }

    .footer-ads {
      margin: 24px 0 0;
    }

    &:not(.with-sidebar) .footer-ads {
      margin-inline: auto;
    }

    @media (width > 900px) {
      &.with-sidebar .main-content,
      .footer-ads {
        width: 74%;
      }
    }
  }
}

// 响应式设计
@media screen and (max-width: 900px) {
  .page-main {
    .main-layout {
      padding: 0 12px;

      .columns {
        flex-direction: column;
      }
    }
  }
}
</style>
