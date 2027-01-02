<template>
  <div class="admin-login">
    <div class="login-container">
      <div class="login-card">
        <div class="top-actions">
          <button type="button" :title="t('layout.switchTheme')" @click="cycleMode">
            <i :class="themeIcon"></i>
          </button>
          <el-dropdown class="language-switch" trigger="click" @command="setLanguage">
            <button type="button" :title="t('layout.switchLanguage')">
              <i class="ri-translate-2"></i>
            </button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item
                  v-for="meta in LANGUAGES"
                  :key="meta.code"
                  :command="meta.code"
                  :disabled="currentLanguage.code === meta.code"
                >
                  {{ t(meta.labelKey) }}
                </el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
        <div class="login-header">
          <h1>{{ challenge ? t('security.twoFactor') : t('login.title') }}</h1>
          <p>{{ challenge ? t('security.codeHint') : t('login.subtitle') }}</p>
        </div>
        <form class="login-form" @submit.prevent="handleLogin">
          <div v-if="challenge" class="form-item">
            <i class="ri-shield-keyhole-line"></i>
            <input
              ref="codeInput"
              v-model.trim="code"
              type="text"
              :placeholder="t('security.code')"
              :aria-label="t('security.code')"
              autocomplete="one-time-code"
              autocapitalize="characters"
              maxlength="32"
              required
            />
          </div>
          <div v-if="!challenge" class="form-item">
            <i class="ri-user-line"></i>
            <input
              type="email"
              v-model.trim="formState.email"
              :placeholder="t('login.emailPlaceholder')"
              autocomplete="username"
            />
          </div>
          <div v-if="!challenge" class="form-item">
            <i class="ri-lock-line"></i>
            <input
              type="password"
              v-model="formState.password"
              :placeholder="t('login.passwordPlaceholder')"
              autocomplete="current-password"
            />
          </div>
          <p v-if="loginError" class="login-error" role="alert">{{ loginError }}</p>
          <button type="submit" class="submit-btn" :disabled="loading">
            <span v-if="!loading">{{ challenge ? t('security.verify') : t('login.submit') }}</span>
            <span v-else class="loading-text">
              <i class="ri-loader-4-line"></i>
              {{ t('login.submitting') }}
            </span>
          </button>
        </form>
        <button
          v-if="challenge"
          type="button"
          class="back-link"
          :disabled="loading"
          @click="resetChallenge"
        >
          {{ t('security.back') }}
        </button>
        <div v-else-if="providerRows.length" class="oauth-login">
          <div class="divider">{{ t('login.other') }}</div>
          <div v-for="(row, index) in providerRows" :key="index" class="provider-list">
            <a
              v-for="provider in row"
              :key="provider.id"
              :href="oauthLoginUrl(provider.id)"
              :class="provider.id"
              :title="provider.name"
              :aria-label="row.length === 1 ? undefined : provider.name"
            >
              <i :class="provider.icon" aria-hidden="true" />
              <span v-if="row.length === 1">{{
                provider.id === 'feishu' ? t('login.feishuLogin') : provider.name
              }}</span>
            </a>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref } from 'vue';
import { loadRouteLocation, useRouter } from 'vue-router';
import { ElMessage } from 'element-plus';
import { completeLogin, getAdminProviders, login, oauthLoginUrl } from '@/api/user';
import { oauthProviders } from '@/utils/oauth';
import { checkAuth, fetchUserInfo, setAccessToken, clearAuthState } from '@/utils/auth';
import { getLanguage, LANGUAGES, setLanguage, t } from '@/utils/i18n';
import { useTheme } from '@/composables/useTheme';
import type { LoginParams } from '@/types/user';

const router = useRouter();
const currentLanguage = getLanguage();
const { mode, cycleMode } = useTheme();
const themeIcon = computed(() => {
  if (mode.value === 'light') return 'ri-sun-line';
  if (mode.value === 'dark') return 'ri-moon-line';
  return 'ri-computer-line';
});
const loading = ref(false);
const challenge = ref('');
const code = ref('');
const codeInput = ref<HTMLInputElement>();
const loginError = ref('');
const enabledProviders = ref<string[]>([]);
const providerRows = computed(() => {
  const items = oauthProviders.filter(p => enabledProviders.value.includes(p.id));
  if (!items.length) return [];
  if (items.length === 5 && items[4]?.id === 'feishu') {
    return [items.slice(0, 4), items.slice(4)];
  }
  if (items.length <= 5) return [items];
  const columns = Math.ceil(items.length / 2);
  return [items.slice(0, columns), items.slice(columns)];
});
const formState = reactive<LoginParams>({
  email: '',
  password: '',
});

function resetChallenge() {
  challenge.value = '';
  code.value = '';
  loginError.value = '';
}

function promptCode(value: string) {
  formState.password = '';
  challenge.value = value;
  nextTick(() => codeInput.value?.focus());
}

const handleLogin = async () => {
  if (loading.value) return;
  if (!challenge.value && (!formState.email || !formState.password)) {
    ElMessage.warning(t('login.required'));
    return;
  }

  loading.value = true;
  loginError.value = '';
  try {
    const result = challenge.value
      ? await completeLogin(challenge.value, code.value)
      : await login(formState);
    if ('challenge' in result) {
      promptCode(result.challenge);
      loading.value = false;
      return;
    }
    setAccessToken(result.access_token);
    const user = await fetchUserInfo();
    if (!user) throw new Error(t('login.failed'));
  } catch (error) {
    clearAuthState();
    loginError.value = error instanceof Error ? error.message : t('login.failed');
    code.value = '';
    codeInput.value?.focus();
    loading.value = false;
    return;
  }

  const dashboard = router.resolve({ name: 'Dashboard' });
  try {
    // 一起加载布局和仪表盘，任一模块失效都能在这里捕获。
    await loadRouteLocation(dashboard);
    await router.replace(dashboard.fullPath);
  } catch (error) {
    console.warn('加载管理页失败', error);
  } finally {
    loading.value = false;
  }

  if (router.currentRoute.value.name === 'Dashboard') {
    ElMessage.success(t('login.success'));
  } else if (router.currentRoute.value.name === 'Login' && checkAuth()) {
    // 发布后旧登录页引用的脚本可能已下线。保留登录状态，从最新入口进入后台。
    window.location.replace(dashboard.href);
  }
};

onMounted(async () => {
  getAdminProviders()
    .then(names => {
      enabledProviders.value = names;
    })
    .catch(() => {});
  const route = router.currentRoute.value;
  const fragment = new URLSearchParams(window.location.hash.slice(1));
  const ticket = fragment.get('challenge');
  if (!ticket && !route.query.error) return;
  await router.replace({ name: 'Login' });
  if (!ticket) {
    loginError.value =
      route.query.error === 'error.forbidden' ? t('login.adminOnly') : t('login.oauthFailed');
    return;
  }
  if (fragment.get('two_factor') === '1') {
    promptCode(ticket);
  } else {
    challenge.value = ticket;
    await handleLogin();
    challenge.value = '';
  }
});
</script>

<style scoped lang="scss">
.admin-login {
  --login-bg: #f8fafc;
  --login-decor: #e2e8f0;
  --login-card-bg: #fff;
  --login-card-border: #e2e8f0;
  --login-card-shadow: 0 4px 24px rgba(0, 0, 0, 0.06);
  --login-text: #1e293b;
  --login-muted: #64748b;
  --login-icon: #94a3b8;
  --login-input-bg: #f8fafc;
  --login-hover-bg: #f1f5f9;
  --login-btn-bg: #1e293b;
  --login-btn-hover: #334155;
  --login-focus-ring: rgba(30, 41, 59, 0.1);

  display: flex;
  justify-content: center;
  align-items: center;
  min-height: 100vh;
  background: var(--login-bg);
  position: relative;
  overflow: hidden;

  &::before {
    content: '';
    position: absolute;
    top: -50%;
    right: -20%;
    width: 600px;
    height: 600px;
    background: var(--login-decor);
    border-radius: 50%;
    opacity: 0.5;
  }

  &::after {
    content: '';
    position: absolute;
    bottom: -30%;
    left: -10%;
    width: 400px;
    height: 400px;
    background: var(--login-decor);
    border-radius: 50%;
    opacity: 0.5;
  }
}

html.dark .admin-login {
  --login-bg: var(--el-bg-color-page);
  --login-decor: var(--el-fill-color);
  --login-card-bg: var(--el-bg-color);
  --login-card-border: var(--el-border-color-light);
  --login-card-shadow: var(--el-box-shadow-light);
  --login-text: var(--el-text-color-primary);
  --login-muted: var(--el-text-color-secondary);
  --login-icon: var(--el-text-color-placeholder);
  --login-input-bg: var(--el-fill-color-light);
  --login-hover-bg: var(--el-fill-color);
  --login-btn-bg: var(--el-color-primary);
  --login-btn-hover: var(--el-color-primary-light-3);
  --login-focus-ring: rgba(64, 158, 255, 0.2);
}

.login-container {
  width: 100%;
  max-width: 400px;
  padding: 20px;
  position: relative;
  z-index: 1;
}

.login-card {
  position: relative;
  background: var(--login-card-bg);
  border-radius: 16px;
  box-shadow: var(--login-card-shadow);
  padding: 48px 40px;
  border: 1px solid var(--login-card-border);
}

.top-actions {
  position: absolute;
  top: 16px;
  right: 16px;
  display: flex;
  align-items: center;
  gap: 8px;

  button {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 32px;
    height: 32px;
    border: none;
    background: transparent;
    color: var(--login-icon);
    font-size: 18px;
    cursor: pointer;
    border-radius: 4px;
    transition:
      background-color 0.3s,
      color 0.3s;

    &:hover {
      background-color: var(--login-hover-bg);
      color: var(--login-text);
    }
  }
}

.login-header {
  text-align: center;
  margin-bottom: 36px;

  h1 {
    font-size: 24px;
    color: var(--login-text);
    margin-bottom: 8px;
    font-weight: 600;
  }

  p {
    color: var(--login-muted);
    font-size: 14px;
  }
}

.login-form {
  .login-error {
    color: var(--el-color-danger);
    font-size: 14px;
    line-height: 1.6;
    text-align: center;
    margin-bottom: 8px;
  }

  .form-item {
    position: relative;
    margin-bottom: 20px;

    i {
      position: absolute;
      left: 14px;
      top: 50%;
      transform: translateY(-50%);
      color: var(--login-icon);
      font-size: 18px;
    }

    input {
      width: 100%;
      height: 48px;
      line-height: 48px;
      padding: 0 16px 0 44px;
      border: 1px solid var(--login-card-border);
      border-radius: 10px;
      color: var(--login-text);
      font-size: 15px;
      background: var(--login-input-bg);
      transition: all 0.2s ease;

      &:focus {
        border-color: var(--login-text);
        background: var(--login-card-bg);
        box-shadow: 0 0 0 3px var(--login-focus-ring);
      }

      &::placeholder {
        color: var(--login-icon);
      }
    }
  }

  .submit-btn {
    width: 100%;
    height: 48px;
    background: var(--login-btn-bg);
    border: none;
    border-radius: 10px;
    color: #fff;
    font-size: 16px;
    font-weight: 500;
    cursor: pointer;
    transition: all 0.2s ease;
    margin-top: 8px;

    &:hover:not(:disabled) {
      background: var(--login-btn-hover);
    }

    &:active:not(:disabled) {
      transform: scale(0.98);
    }

    &:disabled {
      opacity: 0.7;
      cursor: not-allowed;
    }

    .loading-text {
      display: flex;
      align-items: center;
      justify-content: center;
      gap: 8px;

      i {
        animation: spin 1s linear infinite;
        position: static;
        transform: none;
        color: #fff;
        font-size: 16px;
      }
    }
  }
}

.back-link {
  display: block;
  border: 0;
  background: none;
  color: var(--login-muted);
  margin: 20px auto 0;
  cursor: pointer;
}

.oauth-login {
  .divider {
    display: flex;
    align-items: center;
    gap: 14px;
    margin: 24px 0 16px;
    font-size: 13px;
    color: var(--login-muted);

    &::before,
    &::after {
      content: '';
      flex: 1;
      height: 1px;
      background: var(--login-card-border);
    }
  }

  .provider-list {
    display: grid;
    grid-auto-flow: column;
    grid-auto-columns: minmax(0, 1fr);
    gap: 8px;

    & + .provider-list {
      margin-top: 10px;
    }

    a {
      display: flex;
      align-items: center;
      justify-content: center;
      gap: 8px;
      color: var(--login-text);
      font-size: 14px;
      border: 1px solid var(--login-card-border);
      border-radius: 10px;
      min-height: 44px;
      text-decoration: none;

      i {
        font-size: 21px;
      }
      &:only-child {
        font-weight: 500;
      }
      &:hover {
        background: var(--login-hover-bg);
      }
    }
  }
}

@keyframes spin {
  from {
    transform: rotate(0deg);
  }

  to {
    transform: rotate(360deg);
  }
}

@media (max-width: 768px) {
  .admin-login {
    &::before,
    &::after {
      display: none;
    }
  }

  .login-container {
    max-width: 100%;
    padding: 16px;
  }

  .login-card {
    padding: 36px 24px;
    border-radius: 12px;
  }

  .login-header {
    margin-bottom: 28px;

    h1 {
      font-size: 22px;
    }

    p {
      font-size: 13px;
    }
  }

  .login-form {
    .form-item {
      margin-bottom: 16px;

      input {
        height: 44px;
        font-size: 14px;
      }
    }

    .submit-btn {
      height: 44px;
      font-size: 15px;
    }
  }
}
</style>
