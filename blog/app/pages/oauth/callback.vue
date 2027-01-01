<script setup lang="ts">
const router = useRouter();
const route = useRoute();
const { finishLogin } = useAuthActions();
const toast = useToast();
const challenge = ref('');
const redirect = route.query.redirect;

function returnToBlog() {
  // 路由已解码一层，保留 OIDC 请求中的回调地址和 state 编码。
  router.replace(typeof redirect === 'string' && /^\/(?![\\/])/.test(redirect) ? redirect : '/');
}

onMounted(async () => {
  const fragment = new URLSearchParams(window.location.hash.slice(1));
  const ticket = fragment.get('challenge');
  if (ticket) {
    await router.replace({ path: route.path, query: route.query });
    if (fragment.get('two_factor') === '1') {
      challenge.value = ticket;
      return;
    }
    try {
      await finishLogin(ticket);
      returnToBlog();
      return;
    } catch {
      toast.error($t('oauth.loginFailed'));
    }
  } else {
    const error = route.query.error;
    if (error === 'error.oauthRegistrationClosed') toast.error($t('error.oauthRegistrationClosed'));
    else if (error === 'error.emailExists') toast.error($t('oauth.bindExisting'));
    else toast.error($t('oauth.loginFailed'));
  }
  router.replace('/');
});
</script>

<template>
  <div class="callback-page">
    <FeaturesModalsTwoFactorDialog
      v-if="challenge"
      :challenge="challenge"
      @verified="returnToBlog"
      @close="router.replace('/')"
    />
    <div v-else class="loading-content">
      <i class="ri-loader-4-line spin" />
      <p>{{ $t('common.loggingIn') }}</p>
    </div>
  </div>
</template>

<style scoped>
.callback-page {
  height: 60vh;
  display: flex;
  align-items: center;
  justify-content: center;
}

.loading-content {
  text-align: center;
  color: var(--theme-meta-color);
}

.spin {
  font-size: 2rem;
  animation: spin 1s linear infinite;
  display: block;
  margin: 0 auto 1rem;
}

@keyframes spin {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}
</style>
