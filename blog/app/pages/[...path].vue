<script setup lang="ts">
import { createApi } from '@/composables/api/createApi';

definePageMeta({ layout: false, key: route => route.path });
const route = useRoute();
const api = createApi<{ id: number; title: string; html: string }>('/pages');
let path: string;
try {
  path = decodeURI(route.path);
} catch {
  throw createError({ statusCode: 404, fatal: true });
}
if (import.meta.server) useResponseHeader('Cache-Control').value = 'no-store';
const { data: page, error } = await useAsyncData(
  `custom-page:${path}`,
  () => api.get('', { path }),
  {
    getCachedData: (key, app) => (app.isHydrating ? app.payload.data[key] : undefined),
  }
);
if (!page.value || error.value) {
  throw createError({ statusCode: error.value?.statusCode === 404 ? 404 : 502, fatal: true });
}
useSeoMeta({ title: page.value.title });
onMounted(() => {
  if (page.value) api.post(`/${page.value.id}/visit`).catch(() => {});
});
</script>

<template>
  <iframe
    v-if="page"
    :title="page.title"
    :srcdoc="page.html"
    sandbox="allow-scripts allow-forms"
    referrerpolicy="no-referrer"
  />
</template>

<style scoped>
iframe {
  display: block;
  width: 100%;
  height: 100vh;
  height: 100dvh;
  background: white;
  border: 0;
}
</style>
