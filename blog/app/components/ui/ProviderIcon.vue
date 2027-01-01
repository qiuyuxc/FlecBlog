<script setup lang="ts">
const props = defineProps<{ icon: string; logo?: string }>();
const failed = ref(false);
watch(
  () => props.logo,
  () => {
    failed.value = false;
  }
);
</script>

<template>
  <img v-if="logo && !failed" :src="logo" alt="" decoding="async" @error="failed = true" />
  <i v-else :class="icon" aria-hidden="true" />
</template>

<style scoped>
img {
  width: 1em;
  height: 1em;
  object-fit: contain;
}
</style>
