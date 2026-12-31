<script setup lang="ts">
import { createApi } from '@/composables/api/createApi';

definePageMeta({ showSidebar: false, key: route => route.fullPath });
useSeoMeta({ title: $t('oidc.title'), robots: 'noindex, nofollow', referrer: 'no-referrer' });

interface Application {
  name: string;
  redirect_uri: string;
  scope: string[];
  redirect?: string;
}

const api = createApi<Application>('/oidc');
const { query } = useRoute();
const request = { ...query };
const { userInfo, fetchUserInfo } = useUser();
const loggedIn = useAuth();
const { open } = useLoginModal();
const sending = ref(false);
const failed = ref(false);
const app = ref<Application>();

onMounted(async () => {
  try {
    const result = await api.post('/request', request);
    if (result.redirect) {
      location.replace(result.redirect);
      return;
    }
    app.value = result;
    if (!loggedIn.value) open();
  } catch {
    failed.value = true;
  }
});

watch(
  loggedIn,
  () => {
    if (import.meta.client) fetchUserInfo();
  },
  { immediate: true }
);

const toast = useToast();
async function decide(allow: boolean) {
  if (sending.value) return;
  sending.value = true;
  try {
    const { redirect } = await api.post<{ redirect: string }>('/authorize', { request, allow });
    location.replace(redirect);
  } catch (error) {
    toast.error((error as Error).message);
    sending.value = false;
  }
}
</script>

<template>
  <section class="consent">
    <i class="ri-shield-user-line" aria-hidden="true" />
    <h1>{{ $t('oidc.title') }}</h1>
    <p v-if="failed" role="alert">{{ $t('oidc.invalid') }}</p>
    <template v-else-if="app">
      <strong>{{ app.name }}</strong>
      <p dir="ltr">{{ app.redirect_uri }}</p>
      <ul>
        <li v-for="scope in app.scope" :key="scope">{{ $t(`oidc.${scope}`) }}</li>
      </ul>
      <ClientOnly>
        <template v-if="loggedIn && userInfo">
          <p>{{ $t('oidc.account', { name: userInfo.nickname }) }}</p>
          <button :disabled="sending" @click="decide(false)">{{ $t('oidc.deny') }}</button>
          <button class="primary" :disabled="sending" @click="decide(true)">
            {{ $t('oidc.allow') }}
          </button>
        </template>
        <button v-else class="primary" @click="open">{{ $t('auth.login') }}</button>
      </ClientOnly>
    </template>
    <i v-else class="ri-loader-4-line" />
  </section>
</template>

<style scoped lang="scss">
@use '@/assets/css/mixins' as *;
.consent {
  @extend .cardHover;
  max-width: 500px;
  margin: 5vh auto;
  padding: clamp(20px, 5vw, 40px);
  overflow-wrap: anywhere;
  text-align: center;
  i {
    color: var(--theme-color);
    font-size: 2rem;
  }
  h1 {
    font-size: 1.4rem;
    margin: 0 0 18px;
  }
  p {
    color: var(--theme-meta-color);
  }
  ul {
    padding: 12px 32px;
    text-align: left;
    background: var(--flec-heavy-bg);
    border-radius: 10px;
  }
  button {
    margin: 8px;
    padding: 10px 24px;
    border: 0;
    border-radius: 8px;
    cursor: pointer;
    color: inherit;
    background: var(--flec-heavy-bg);
  }
  .primary {
    color: white;
    background: var(--theme-color);
  }
}
</style>
