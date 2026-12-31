<script setup lang="ts">
definePageMeta({ showSidebar: false });
const route = useRoute();
const { origin } = useRequestURL();
const { apiUrl } = useRuntimeConfig().public;
const destination = computed(() => externalDestination(route.query.url, origin));
const confirmUrl = computed(() => {
  const { url, link } = route.query;
  if (typeof url === 'string' && typeof link === 'string' && /^\d+$/.test(link)) {
    return `${apiUrl.replace(/\/+$/, '')}/links/${link}/redirect?target_url=${encodeURIComponent(url)}`;
  }
  return destination.value?.href;
});
useSeoMeta({ title: $t('outbound.title'), robots: 'noindex, nofollow', referrer: 'no-referrer' });
</script>

<template>
  <section class="outbound-card">
    <i class="ri-external-link-line" aria-hidden="true" />
    <h1>{{ $t('outbound.title') }}</h1>
    <template v-if="destination">
      <strong>{{ destination.host }}</strong>
      <p dir="ltr">{{ destination.href }}</p>
      <a id="outbound-confirm" :href="confirmUrl" rel="noopener noreferrer nofollow">{{
        $t('outbound.continue')
      }}</a>
    </template>
    <p v-else>{{ $t('outbound.invalid') }}</p>
    <NuxtLink to="/">{{ $t('outbound.home') }}</NuxtLink>
  </section>
</template>

<style lang="scss" scoped>
@use '@/assets/css/mixins' as *;
.outbound-card {
  @extend .cardHover;
  max-width: 560px;
  margin: 6vh auto;
  padding: clamp(24px, 5vw, 44px);
  text-align: center;
  overflow-wrap: anywhere;
  i {
    color: var(--theme-color);
    font-size: 2rem;
  }
  h1 {
    margin: 8px 0 18px;
    font-size: 1.45rem;
  }
  p {
    color: var(--theme-meta-color);
    max-height: 25vh;
    overflow: auto;
    margin-bottom: 24px;
  }
  a {
    display: inline-block;
    padding: 6px 18px;
  }
  #outbound-confirm {
    background: var(--theme-color);
    color: #fff;
    border-radius: 8px;
  }
}
</style>
