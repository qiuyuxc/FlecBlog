<script setup lang="ts">
const props = defineProps<{ icon?: string }>();
// 早期社交配置迁移会给所有图标补上 ri-，包括图片地址。
const value = computed(() =>
  props.icon?.trim().replace(/^ri-(?=https?:\/\/|\/|data:image\/)/i, '')
);
const image = computed(() => themeImage(value.value));
</script>

<template>
  <UiProviderIcon v-if="value" :icon="image ? 'ri-link' : value" :logo="image" class="theme-icon" />
</template>

<style scoped>
.theme-icon {
  flex-shrink: 0;
  vertical-align: middle;
  line-height: 1;
}
</style>
