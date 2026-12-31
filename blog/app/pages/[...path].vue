<script setup lang="ts">
import { createApi } from '@/composables/api/createApi';

definePageMeta({ layout: false, key: route => route.path });
const route = useRoute();
type PublishedPage =
  { id: number; title: string; html: string } | { id: number; target_url: string };
const api = createApi<PublishedPage>('/pages');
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
if ('target_url' in page.value) {
  const { id, target_url: target } = page.value;
  if (target.startsWith('/')) {
    const event = useRequestEvent();
    const headers = useRequestHeaders(['purpose', 'sec-purpose']);
    const prefetch = /prefetch/i.test(`${headers.purpose} ${headers['sec-purpose']}`);
    if (!event || (event.method === 'GET' && !prefetch)) {
      try {
        await createApi('/links').post(`/${id}/redirect?target_url=${encodeURIComponent(target)}`);
      } catch (err) {
        const status = (err as { statusCode?: number }).statusCode;
        throw createError({ statusCode: status === 404 ? 404 : 502, fatal: true });
      }
    }
    await navigateTo(target, { replace: true, redirectCode: 302 });
  } else {
    await navigateTo(`${outboundPath(target)}&link=${id}`, { replace: true, redirectCode: 302 });
  }
} else {
  const { id, title } = page.value;
  useSeoMeta({ title });
  onMounted(() => api.post(`/${id}/visit`).catch(() => {}));
}
</script>

<template>
  <iframe
    v-if="page && 'html' in page"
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
