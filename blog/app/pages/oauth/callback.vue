<script setup lang="ts">
const router = useRouter();
const route = useRoute();
const { loginWithToken } = useAuthActions();
const toast = useToast();

onMounted(async () => {
  // 只在客户端执行
  if (!import.meta.client) return;

  const token = route.query.token as string;
  const redirect = route.query.redirect as string;

  if (token) {
    // 保存 Access Token 并获取用户信息
    try {
      await loginWithToken(token);
    } catch (error) {
      console.error('登录失败:', error);
      toast.error($t('oauth.loginFailed'));
      router.push('/');
      return;
    }

    // 跳转回原页面，如果有 redirect 参数则使用，否则回首页
    if (typeof redirect === 'string' && /^\/(?![\\/])/.test(redirect)) {
      // 路由已经解码过一层，保留 OIDC 请求中回调地址和 state 的编码。
      router.replace(redirect);
    } else {
      router.push('/');
    }
  } else {
    const error = route.query.error;
    if (error === 'error.oauthRegistrationClosed') toast.error($t('error.oauthRegistrationClosed'));
    else if (error === 'error.emailExists') toast.error($t('oauth.bindExisting'));
    else toast.error($t('oauth.loginFailed'));
    router.push('/');
  }
});
</script>

<template>
  <div class="callback-page">
    <div class="loading-content">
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
