<script setup lang="ts">
defineProps<{
  modelValue: boolean;
}>();

const emit = defineEmits<{
  'update:modelValue': [value: boolean];
  loginSuccess: [];
}>();

const mode = ref<'login' | 'register' | 'forgot'>('login');

const {
  providers,
  feishuHint,
  emailRegistration,
  oauthRegistration,
  verifyEmail,
  registrationOpen,
} = useRegistration();
const registrationCodeRequested = ref(false);
const codeInput = useTemplateRef<HTMLInputElement>('codeInput');
const showEmailForm = computed(() => mode.value !== 'register' || emailRegistration.value);
const needsRegistrationCode = computed(() => mode.value === 'register' && verifyEmail.value);
const needsCode = computed(() => mode.value === 'forgot' || needsRegistrationCode.value);
const showCodeInput = computed(
  () => mode.value === 'forgot' || (needsRegistrationCode.value && registrationCodeRequested.value)
);
const showProviders = computed(() =>
  mode.value === 'login'
    ? providers.value.length > 0
    : mode.value === 'register' && oauthRegistration.value
);
const providerRows = computed(() => {
  const items = providers.value;
  // 四个通用图标可以单独成行，其余组合尽量平分，避免末行只剩一个图标。
  if (items.length === 5 && items[4]?.id === 'feishu') {
    return [items.slice(0, 4), items.slice(4)];
  }
  if (items.length <= 5) return [items];
  const columns = Math.ceil(items.length / 2);
  return [items.slice(0, columns), items.slice(columns)];
});
const {
  loginUser,
  registerUser,
  sendRegistrationCode,
  forgotPassword,
  resetPassword,
  loginWithToken,
  getWechatQrcode,
  getWechatScene,
  getOAuthUrl,
} = useAuthActions();
const route = useRoute();

const currentPath = computed(() => route.fullPath);

const oauthLoading = ref<string | null>(null);
const challenge = ref('');

const handleOAuthClick = (provider: string) => {
  oauthLoading.value = provider;
  window.location.href = getOAuthUrl(provider, currentPath.value);
};

// 微信扫码登录
const wechatQR = ref<{
  visible: boolean;
  imageUrl: string;
  scene: string;
  status: string;
  error: string;
}>({
  visible: false,
  imageUrl: '',
  scene: '',
  status: '',
  error: '',
});
let wechatPollTimer: ReturnType<typeof setInterval> | null = null;

const clearWechatPoll = () => {
  if (wechatPollTimer) {
    clearInterval(wechatPollTimer);
    wechatPollTimer = null;
  }
};

const showWechatQR = async () => {
  wechatQR.value = { visible: true, imageUrl: '', scene: '', status: 'loading', error: '' };
  try {
    const { blob, scene } = await getWechatQrcode();
    wechatQR.value.imageUrl = URL.createObjectURL(blob);
    wechatQR.value.scene = scene;
    wechatQR.value.status = 'scanning';
    startWechatPoll(scene);
  } catch {
    wechatQR.value.status = 'error';
    wechatQR.value.error = $t('auth.qrFailed');
  }
};

const startWechatPoll = (scene: string) => {
  clearWechatPoll();
  let elapsed = 0;
  wechatPollTimer = setInterval(async () => {
    elapsed += 2;
    if (elapsed > 300) {
      wechatQR.value.status = 'expired';
      wechatQR.value.error = $t('auth.qrExpired');
      clearWechatPoll();
      return;
    }
    try {
      const res = await getWechatScene(scene);
      if (res.status === 'confirmed' && res.challenge) {
        backToLoginForm();
        challenge.value = res.challenge;
      } else if (res.status === 'confirmed' && res.access_token) {
        clearWechatPoll();
        await loginWithToken(res.access_token);
        emit('loginSuccess');
        closeModal();
      } else if (res.status === 'expired') {
        wechatQR.value.status = 'expired';
        wechatQR.value.error = $t('auth.qrExpired');
        clearWechatPoll();
      }
    } catch {
      // 轮询失败静默忽略
    }
  }, 2000);
};

const refreshWechatQR = () => {
  showWechatQR();
};

const backToLoginForm = () => {
  wechatQR.value = { visible: false, imageUrl: '', scene: '', status: '', error: '' };
  clearWechatPoll();
};

const formData = ref({
  email: '',
  nickname: '',
  password: '',
  website: '',
  code: '',
});

const confirmPassword = ref('');
const loading = ref(false);
const errorMessage = ref('');
const successMessage = ref('');
const showPassword = ref(false);
const showConfirmPassword = ref(false);

const sendingCode = ref(false);
const countdown = ref(0);

const canSubmit = computed(
  () =>
    !loading.value &&
    !sendingCode.value &&
    (!needsRegistrationCode.value || formData.value.code.length === 6)
);

const { pause: pauseCountdown, resume: startCountdown } = useIntervalFn(
  () => {
    if (--countdown.value <= 0) {
      pauseCountdown();
    }
  },
  1000,
  { immediate: false }
);

const clearMessages = () => {
  errorMessage.value = '';
  successMessage.value = '';
};

watch([mode, () => formData.value.email], () => {
  formData.value.code = '';
  registrationCodeRequested.value = false;
  pauseCountdown();
  countdown.value = 0;
  clearMessages();
});

const closeModal = () => {
  challenge.value = '';
  emit('update:modelValue', false);
  pauseCountdown();
  clearWechatPoll();
  setTimeout(() => {
    formData.value = { email: '', nickname: '', password: '', website: '', code: '' };
    confirmPassword.value = '';
    clearMessages();
    countdown.value = 0;
    mode.value = 'login';
    wechatQR.value = { visible: false, imageUrl: '', scene: '', status: '', error: '' };
  }, 300);
};

const loginSuccess = () => {
  emit('loginSuccess');
  closeModal();
};

const sendCode = async () => {
  if (sendingCode.value || countdown.value > 0) return;
  const email = formData.value.email.trim();
  if (!email) {
    errorMessage.value = $t('form.enterEmail');
    return;
  }
  if (!isValidEmail(email)) {
    errorMessage.value = $t('form.invalidEmail');
    return;
  }
  const purpose = mode.value;
  sendingCode.value = true;
  clearMessages();
  try {
    if (purpose === 'register') {
      registrationCodeRequested.value = true;
      await sendRegistrationCode(email);
    } else {
      await forgotPassword({ email });
    }
    if (purpose !== mode.value || email !== formData.value.email.trim()) return;
    formData.value.code = '';
    countdown.value = 60;
    startCountdown();
    nextTick(() => codeInput.value?.focus({ preventScroll: true }));
  } catch (error: unknown) {
    if (purpose !== mode.value || email !== formData.value.email.trim()) return;
    errorMessage.value = (error as Error).message;
  } finally {
    sendingCode.value = false;
  }
};

const handleSubmit = async () => {
  if (!canSubmit.value || !showEmailForm.value) return;
  const { nickname, password, website, code } = formData.value;
  const email = formData.value.email.trim();

  if (mode.value === 'register') {
    if (!nickname.trim()) {
      errorMessage.value = $t('form.enterNickname');
      return;
    }
    if (nickname.trim().length < 2) {
      errorMessage.value = $t('form.nicknameTooShort');
      return;
    }
    if (nickname.trim().length > 32) {
      errorMessage.value = $t('form.nicknameTooLong');
      return;
    }

    if (website && !/^https?:\/\/.+/.test(website.trim())) {
      errorMessage.value = $t('auth.invalidWebsitePrefix');
      return;
    }
  }

  if (!email) {
    errorMessage.value = $t('form.enterEmail');
    return;
  }
  if (mode.value !== 'login' && !isValidEmail(email)) {
    errorMessage.value = $t('form.invalidEmail');
    return;
  }

  if (needsCode.value && !/^\d{6}$/.test(code)) {
    errorMessage.value = $t('form.enterCaptcha');
    return;
  }

  if (!password.trim()) {
    errorMessage.value = $t('form.enterPassword');
    return;
  }
  if (mode.value !== 'login') {
    if (password.length < 6) {
      errorMessage.value = $t('form.passwordTooShort');
      return;
    }
    if (password.length > 32) {
      errorMessage.value = $t('form.passwordTooLong');
      return;
    }
    if (password !== confirmPassword.value) {
      errorMessage.value = $t('form.passwordMismatch');
      return;
    }
  }

  loading.value = true;
  clearMessages();

  try {
    if (mode.value === 'login') {
      const result = await loginUser({ email, password });
      if ('challenge' in result) {
        formData.value.password = '';
        challenge.value = result.challenge;
        return;
      }
      loginSuccess();
    } else if (mode.value === 'register') {
      await registerUser({
        email,
        nickname,
        password,
        website,
        code: needsCode.value ? code : undefined,
      });
      emit('loginSuccess');
      closeModal();
    } else {
      await resetPassword({ email, code, password });
      successMessage.value = $t('auth.resetSuccess');
      setTimeout(() => {
        mode.value = 'login';
        clearMessages();
      }, 2000);
    }
  } catch (error: unknown) {
    errorMessage.value = (error as Error).message;
  } finally {
    loading.value = false;
  }
};
</script>

<template>
  <FeaturesModalsTwoFactorDialog
    v-if="modelValue && challenge"
    :challenge="challenge"
    @close="challenge = ''"
    @verified="loginSuccess"
  />
  <Teleport to="body">
    <Transition name="modal">
      <div v-if="modelValue && !challenge" class="modal-overlay" @click.self="closeModal">
        <div :key="mode" class="modal-container" :class="{ registering: mode === 'register' }">
          <!-- 关闭按钮 -->
          <button class="close-btn" @click="closeModal">
            <i class="ri-close-line" />
          </button>

          <!-- 标题 -->
          <div class="modal-header">
            <i
              :class="
                mode === 'login'
                  ? 'ri-user-line'
                  : mode === 'register'
                    ? 'ri-user-add-line'
                    : 'ri-lock-password-line'
              "
            />
            <h2>
              {{
                mode === 'login'
                  ? $t('auth.welcomeBack')
                  : mode === 'register'
                    ? $t('auth.createAccount')
                    : $t('auth.findPassword')
              }}
            </h2>
            <p v-if="mode === 'forgot'">{{ $t('auth.resetHint') }}</p>
          </div>

          <!-- 表单 -->
          <form v-if="showEmailForm" class="login-form" novalidate @submit.prevent="handleSubmit">
            <!-- 昵称和网站地址 -->
            <div v-if="mode === 'register'" class="form-row">
              <div class="form-group">
                <label for="auth-nickname"
                  ><i class="ri-user-line" />{{ $t('auth.nickname') }}</label
                >
                <input
                  id="auth-nickname"
                  v-model="formData.nickname"
                  type="text"
                  :placeholder="$t('form.enterNickname')"
                  :disabled="loading"
                  required
                />
              </div>
              <div class="form-group">
                <label for="auth-website"
                  ><i class="ri-global-line" /> {{ $t('auth.websiteOptional') }}</label
                >
                <input
                  id="auth-website"
                  v-model="formData.website"
                  type="url"
                  placeholder="https://example.com"
                  :disabled="loading"
                />
              </div>
            </div>

            <div class="form-group">
              <label for="auth-email"><i class="ri-mail-line" />{{ $t('auth.email') }}</label>
              <div :class="{ 'email-input-group': needsCode }">
                <input
                  id="auth-email"
                  v-model="formData.email"
                  type="email"
                  :placeholder="
                    mode === 'forgot' ? $t('form.enterRegEmail') : $t('form.enterEmail')
                  "
                  :disabled="loading || sendingCode"
                  required
                  autocomplete="email"
                />
                <button
                  v-if="needsCode"
                  type="button"
                  class="send-code-btn"
                  :aria-expanded="showCodeInput"
                  :aria-controls="showCodeInput ? 'auth-code' : undefined"
                  :disabled="sendingCode || countdown > 0 || loading"
                  @click="sendCode"
                >
                  <i v-if="sendingCode" class="ri-loader-4-line spin" />
                  {{
                    sendingCode
                      ? $t('auth.sendCodeShort')
                      : countdown > 0
                        ? `${countdown}s`
                        : $t('auth.sendCode')
                  }}
                </button>
              </div>
            </div>

            <Transition name="code-field">
              <div v-if="showCodeInput" class="code-field">
                <div>
                  <div class="form-group">
                    <label for="auth-code" aria-live="polite">
                      <i class="ri-shield-check-line" />
                      {{ countdown > 0 ? $t('auth.codeSent') : $t('auth.captcha') }}
                    </label>
                    <input
                      id="auth-code"
                      ref="codeInput"
                      v-model.trim="formData.code"
                      type="text"
                      inputmode="numeric"
                      autocomplete="one-time-code"
                      maxlength="6"
                      :placeholder="$t('form.captchaPlaceholder')"
                      :disabled="loading || sendingCode"
                      required
                    />
                  </div>
                </div>
              </div>
            </Transition>

            <div :class="{ 'form-row': mode === 'register' }">
              <!-- 密码 -->
              <div class="form-group">
                <label for="auth-password"
                  ><i class="ri-lock-line" />
                  {{ mode === 'forgot' ? $t('auth.newPassword') : $t('auth.password') }}</label
                >
                <div class="password-input">
                  <input
                    id="auth-password"
                    v-model="formData.password"
                    :type="showPassword ? 'text' : 'password'"
                    :placeholder="
                      mode === 'login' ? $t('form.enterPassword') : $t('form.enterPasswordMin')
                    "
                    :disabled="loading"
                  />
                  <button
                    type="button"
                    class="toggle-password"
                    @click="showPassword = !showPassword"
                  >
                    <i :class="showPassword ? 'ri-eye-off-line' : 'ri-eye-line'" />
                  </button>
                </div>
              </div>

              <!-- 确认密码 -->
              <div v-if="mode !== 'login'" class="form-group">
                <label for="auth-confirm"
                  ><i class="ri-lock-line" />{{ $t('auth.confirmPassword') }}</label
                >
                <div class="password-input">
                  <input
                    id="auth-confirm"
                    v-model="confirmPassword"
                    :type="showConfirmPassword ? 'text' : 'password'"
                    :placeholder="$t('form.reEnterPassword')"
                    :disabled="loading"
                  />
                  <button
                    type="button"
                    class="toggle-password"
                    @click="showConfirmPassword = !showConfirmPassword"
                  >
                    <i :class="showConfirmPassword ? 'ri-eye-off-line' : 'ri-eye-line'" />
                  </button>
                </div>
              </div>
            </div>

            <!-- 忘记密码链接 -->
            <div v-if="mode === 'login'" class="forgot-link">
              <a @click.prevent="mode = 'forgot'">{{ $t('auth.forgotPassword') }}</a>
            </div>

            <!-- 提示信息 -->
            <Transition name="fade">
              <div v-if="errorMessage" class="message error">
                <i class="ri-error-warning-line" />{{ errorMessage }}
              </div>
              <div v-else-if="successMessage" class="message success">
                <i class="ri-checkbox-circle-line" />{{ successMessage }}
              </div>
            </Transition>

            <!-- 提交按钮 -->
            <button type="submit" class="submit-btn" :disabled="!canSubmit">
              <i v-if="loading" class="ri-loader-4-line spin" />
              {{
                loading
                  ? $t('common.processing')
                  : mode === 'login'
                    ? $t('auth.login')
                    : mode === 'register'
                      ? $t('auth.register')
                      : $t('auth.resetPassword')
              }}
            </button>
          </form>

          <div v-if="showProviders" class="social-login">
            <div class="divider">
              <span>{{
                mode === 'register' ? $t('auth.socialRegistration') : $t('auth.otherMethods')
              }}</span>
            </div>
            <div v-for="(row, index) in providerRows" :key="index" class="social-buttons">
              <button
                v-for="provider in row"
                :key="provider.id"
                class="social-btn"
                :class="provider.id"
                :title="provider.name"
                :aria-describedby="
                  provider.id === 'feishu' && feishuHint ? 'feishu-hint' : undefined
                "
                :aria-label="
                  provider.id === 'feishu' && row.length === 1 ? undefined : provider.name
                "
                :disabled="oauthLoading !== null || loading || sendingCode"
                @click="provider.id === 'wechat' ? showWechatQR() : handleOAuthClick(provider.id)"
              >
                <i v-if="oauthLoading === provider.id" class="ri-loader-4-line spin" />
                <UiProviderIcon v-else :icon="provider.icon" :logo="provider.logo" />
                <span v-if="provider.id === 'feishu' && row.length === 1">{{
                  $t(mode === 'register' ? 'auth.feishuRegister' : 'auth.feishuLogin')
                }}</span>
              </button>
            </div>
            <p v-if="feishuHint" id="feishu-hint" class="feishu-hint">{{ feishuHint }}</p>
          </div>

          <!-- 底部链接 -->
          <div v-if="mode !== 'login' || registrationOpen" class="modal-footer">
            <span>{{
              mode === 'login'
                ? $t('auth.noAccount')
                : mode === 'register'
                  ? $t('auth.hasAccount')
                  : $t('auth.rememberPassword')
            }}</span>
            <a @click.prevent="mode = mode === 'login' ? 'register' : 'login'">
              {{
                mode === 'login'
                  ? $t('auth.registerNow')
                  : mode === 'register'
                    ? $t('auth.loginNow')
                    : $t('auth.backToLogin')
              }}
            </a>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>

  <!-- 微信扫码登录弹窗 -->
  <Teleport to="body">
    <Transition name="fade">
      <div v-if="wechatQR.visible" class="modal-overlay" @click.self="backToLoginForm">
        <div class="modal-container wechat-modal">
          <button class="close-btn" @click="backToLoginForm">
            <i class="ri-close-line" />
          </button>
          <div class="wechat-qr-section">
            <h3 class="qr-title">{{ $t('auth.wechatQR') }}</h3>
            <div v-if="wechatQR.status === 'loading'" class="qr-loading">
              <i class="ri-loader-4-line spin" />
              <p>{{ $t('common.generatingQRCode') }}</p>
            </div>
            <div v-else-if="wechatQR.status === 'scanning'" class="qr-content">
              <img :src="wechatQR.imageUrl" :alt="$t('auth.wechatQR')" class="qr-image" />
              <p class="qr-tip">{{ $t('auth.scanWechat') }}</p>
            </div>
            <div v-else-if="wechatQR.status === 'expired'" class="qr-content">
              <div class="qr-expired">
                <i class="ri-time-line" />
                <p>{{ wechatQR.error }}</p>
              </div>
              <button class="qr-refresh-btn" @click="refreshWechatQR">
                <i class="ri-refresh-line" /> {{ $t('auth.refreshQR') }}
              </button>
            </div>
            <div v-else class="qr-content">
              <div class="qr-expired">
                <i class="ri-error-warning-line" />
                <p>{{ wechatQR.error }}</p>
              </div>
              <button class="qr-refresh-btn" @click="refreshWechatQR">
                <i class="ri-refresh-line" /> {{ $t('auth.retry') }}
              </button>
            </div>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style lang="scss" scoped>
.modal-overlay {
  position: fixed;
  top: 0;
  left: 0;
  right: 0;
  bottom: 0;
  backdrop-filter: blur(4px);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 9999;
  padding: 1rem;
}

.modal-container {
  background-color: var(--flec-heavy-bg);
  border-radius: 1rem;
  box-shadow: 0 20px 60px rgba(0, 0, 0, 0.3);
  width: 100%;
  max-width: min(580px, 92vw);
  max-height: calc(100dvh - 2rem);
  overflow-y: auto;
  padding: 2rem;
  position: relative;
  animation: slideUp 0.3s ease;
}

.registering {
  --field-spacing: 0.875rem;

  .modal-header {
    display: flex;
    justify-content: center;
    align-items: center;
    gap: 0.5rem;
    margin-bottom: 1rem;

    h2,
    i {
      margin: 0;
      font-size: 1.5rem;
    }
  }
}

.social-login {
  margin-top: 1rem;

  .feishu-hint {
    margin-top: 0.5rem;
    text-align: center;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    font-size: 0.8125rem;
    color: var(--theme-meta-color);
  }

  .divider {
    display: flex;
    align-items: center;
    color: var(--font-color);
    font-size: 0.875rem;

    &::before,
    &::after {
      content: '';
      flex: 1;
      height: 1px;
      background-color: var(--theme-meta-color);
    }

    span {
      padding: 0 1rem;
    }
  }

  .social-buttons {
    display: grid;
    grid-auto-flow: column;
    grid-auto-columns: minmax(0, 1fr);
    margin-top: 0.5rem;
    gap: 0.5rem;

    .social-btn {
      display: flex;
      align-items: center;
      justify-content: center;
      height: 2.625rem;
      border-radius: 0.5rem;
      border: 1px solid var(--flec-border);
      background: var(--flec-card-bg);
      font-size: 1.5rem;

      &:hover:not(:disabled),
      &:focus-visible {
        border-color: var(--theme-color);
      }

      &.gitee {
        color: #c71d23;
      }

      &.feishu:only-child {
        color: var(--font-color);
        gap: 0.5rem;
        font-size: 1.375rem;

        span {
          font-size: 0.9375rem;
          font-weight: 500;
        }
      }

      &.github {
        color: var(--flec-github-icon, #202328);
      }

      &.google {
        color: var(--flec-google-icon, #5383ec);
      }

      &.qq {
        color: var(--flec-qq-icon, #12b7f5);
      }

      &.microsoft {
        color: var(--flec-microsoft-icon, #00a4ef);
      }

      &.oidc {
        color: var(--flec-oidc-icon, var(--theme-color));
      }

      &.wechat {
        color: var(--flec-wechat-icon, #07c160);
      }
    }
  }
}

.wechat-modal {
  max-width: min(400px, 92vw);
  padding: 2rem;
}

.wechat-qr-section {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 1rem;

  .qr-title {
    font-size: 1.25rem;
    font-weight: 600;
    color: var(--font-color);
    margin: 0 0 0.5rem;
  }

  .qr-loading {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.75rem;
    padding: 2rem 0;
    color: var(--theme-meta-color);

    i {
      font-size: 2rem;
      color: var(--theme-color);
    }

    p {
      font-size: 0.9rem;
    }
  }

  .qr-content {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.75rem;

    .qr-image {
      width: 200px;
      height: 200px;
      border-radius: 0.5rem;
      border: 1px solid var(--flec-border);
    }

    .qr-tip {
      font-size: 0.9rem;
      color: var(--theme-meta-color);
    }

    .qr-expired {
      display: flex;
      flex-direction: column;
      align-items: center;
      gap: 0.5rem;
      padding: 1.5rem 0;
      color: var(--theme-meta-color);

      i {
        font-size: 3rem;
        opacity: 0.5;
      }

      p {
        font-size: 0.9rem;
      }
    }

    .qr-refresh-btn {
      padding: 0.5rem 1.5rem;
      background: var(--theme-color);
      color: var(--font-light-color);
      border: none;
      border-radius: 0.5rem;
      font-size: 0.9rem;
      cursor: pointer;
      transition: opacity 0.3s;

      &:hover {
        opacity: 0.85;
      }

      i {
        margin-right: 0.25rem;
      }
    }
  }
}

:global([data-theme='light']) {
  --flec-github-icon: #202328;
  --flec-google-icon: #5383ec;
  --flec-qq-icon: #12b7f5;
  --flec-oidc-icon: #6366f1;
  --flec-wechat-icon: #07c160;
}

:global([data-theme='dark']) {
  --flec-github-icon: #f0f0f0;
  --flec-google-icon: #8fb4ff;
  --flec-qq-icon: #5cd9ff;
  --flec-microsoft-icon: #41bce9;
  --flec-oidc-icon: #a5b4fc;
  --flec-wechat-icon: #07c160;
}

.close-btn {
  position: absolute;
  top: 1rem;
  right: 1rem;
  width: 2rem;
  height: 2rem;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  background-color: transparent;
  color: var(--font-color);
  cursor: pointer;
  transition: all 0.3s ease;
  font-size: 1.25rem;

  &:hover {
    background-color: var(--flec-heavy-bg);
    transform: rotate(90deg);
  }
}

.modal-header {
  text-align: center;
  margin-bottom: 2rem;

  i {
    font-size: 3rem;
    color: var(--theme-color);
    margin-bottom: 0.5rem;
  }

  h2 {
    font-size: 1.75rem;
    font-weight: 600;
    color: var(--font-color);
  }

  p {
    color: var(--theme-meta-color);
    font-size: 0.95rem;
    margin: 0;
  }
}

.login-form {
  .form-row {
    display: flex;
    gap: 1rem;
    margin-bottom: var(--field-spacing, 1.5rem);

    .form-group {
      flex: 1;
      min-width: 0;
      margin-bottom: 0;
    }
  }

  .form-group {
    margin-bottom: var(--field-spacing, 1.5rem);

    label {
      display: flex;
      align-items: center;
      gap: 0.5rem;
      font-size: 0.9rem;
      font-weight: 500;
      color: var(--font-color);
      margin-bottom: 0.5rem;

      i {
        font-size: 1rem;
      }
    }

    input {
      width: 100%;
      padding: 0.75rem 1rem;
      border: 2px solid var(--flec-border);
      border-radius: 0.5rem;
      font-size: 1rem;
      color: var(--font-color);
      background-color: var(--flec-heavy-bg);
      transition: all 0.3s ease;

      &:focus {
        outline: none;
        border-color: var(--theme-color);
        box-shadow: 0 0 0 3px color-mix(in srgb, var(--theme-color) 10%, transparent);
      }

      &:disabled {
        opacity: 0.6;
        cursor: not-allowed;
      }
    }
  }

  .password-input {
    position: relative;

    input {
      padding-right: 3rem;
    }

    .toggle-password {
      position: absolute;
      right: 0.75rem;
      top: 50%;
      transform: translateY(-50%);
      background: transparent;
      border: none;
      color: var(--theme-meta-color);
      cursor: pointer;
      padding: 0.5rem;
      display: flex;
      align-items: center;
      justify-content: center;
      transition: color 0.3s ease;

      &:hover {
        color: var(--theme-color);
      }

      i {
        font-size: 1.25rem;
      }
    }
  }

  .forgot-link {
    text-align: right;
    margin: -0.5rem 0 0.5rem;

    a {
      color: var(--theme-color);
      font-size: 0.9rem;
      cursor: pointer;

      &:hover {
        text-decoration: underline;
      }
    }
  }

  .email-input-group {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;

    input {
      flex: 1;
      min-width: 0;
    }

    .send-code-btn {
      flex-shrink: 0;
      padding: 0.75rem 1rem;
      background: var(--theme-color);
      color: var(--font-light-color);
      border: none;
      border-radius: 0.5rem;
      font-size: 0.9rem;
      white-space: nowrap;
      cursor: pointer;

      &:hover:not(:disabled) {
        opacity: 0.85;
      }

      &:disabled {
        opacity: 0.6;
        cursor: not-allowed;
      }
    }
  }

  .message {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.75rem 1rem;
    border-radius: 0.5rem;
    font-size: 0.9rem;
    margin-bottom: 1rem;

    &.error {
      background: #fef2f2;
      color: #dc2626;
    }

    &.success {
      background: #f0fdf4;
      color: #16a34a;
    }
  }

  .submit-btn {
    width: 100%;
    padding: 0.875rem;
    background: var(--theme-color);
    color: var(--font-light-color);
    border: none;
    border-radius: 0.5rem;
    font-size: 1rem;
    font-weight: 600;
    cursor: pointer;
    transition: all 0.3s;

    &:hover:not(:disabled) {
      transform: translateY(-2px);
      opacity: 0.9;
    }

    &:disabled {
      opacity: 0.6;
      cursor: not-allowed;
    }

    i {
      margin-right: 0.5rem;
    }
  }
}

.modal-footer {
  margin-top: 0.5rem;
  text-align: center;
  font-size: 0.9rem;
  color: var(--font-color);

  a {
    color: var(--theme-color);
    cursor: pointer;

    &:hover {
      text-decoration: underline;
    }
  }
}

// 动画
@keyframes slideUp {
  from {
    opacity: 0;
    transform: translateY(20px);
  }

  to {
    opacity: 1;
    transform: translateY(0);
  }
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

.spin {
  animation: spin 1s linear infinite;
}

// 展开时用实际内容高度推动下方表单，避免固定高度裁切不同语言的标签。
.code-field {
  display: grid;
  grid-template-rows: 1fr;

  > div {
    min-height: 0;
  }
}

.code-field-enter-active,
.code-field-leave-active {
  overflow: hidden;
  transition:
    grid-template-rows 0.22s ease-out,
    opacity 0.18s ease-out;
}

.code-field-enter-from,
.code-field-leave-to {
  grid-template-rows: 0fr;
  opacity: 0;
}

@media (prefers-reduced-motion: reduce) {
  .code-field-enter-active,
  .code-field-leave-active {
    transition: none;
  }
}

// 过渡动画
.modal-enter-active,
.modal-leave-active {
  transition: opacity 0.3s ease;

  .modal-container {
    transition: all 0.3s ease;
  }
}

.modal-enter-from,
.modal-leave-to {
  opacity: 0;

  .modal-container {
    transform: scale(0.9) translateY(20px);
  }
}

.fade-enter-active,
.fade-leave-active {
  transition: all 0.3s;
}

.fade-enter-from,
.fade-leave-to {
  opacity: 0;
  transform: translateY(-10px);
}

// 响应式设计
@media screen and (max-width: 768px) {
  .modal-overlay {
    padding: 0.5rem;
    align-items: flex-start;
  }

  .modal-container {
    padding: 1.5rem 1.2rem;
    max-width: min(352px, 88vw);
    max-height: calc(100dvh - 1.5rem);
    overflow-y: auto;
    margin-top: 0.5rem;

    // 优化滚动体验
    -webkit-overflow-scrolling: touch;

    &::-webkit-scrollbar {
      width: 4px;
    }

    &::-webkit-scrollbar-track {
      background: transparent;
    }

    &::-webkit-scrollbar-thumb {
      background: var(--flec-border, #e5e7eb);
      border-radius: 2px;
    }
  }

  .close-btn {
    width: 1.75rem;
    height: 1.75rem;
    font-size: 1.1rem;
  }

  .modal-header {
    margin-bottom: 1.25rem;

    i {
      font-size: 2.25rem;
      margin-bottom: 0.25rem;
    }

    h2 {
      font-size: 1.35rem;
      margin-bottom: 0.25rem;
    }

    p {
      font-size: 0.85rem;
    }
  }

  .registering .modal-header {
    h2,
    i {
      font-size: 1.25rem;
    }
  }

  .social-login .social-buttons .social-btn {
    height: 2.5rem;
    font-size: 1.25rem;
  }

  .login-form {
    .form-row {
      flex-direction: column;
      gap: 0;
      margin-bottom: 0;

      .form-group {
        margin-bottom: var(--field-spacing, 1rem);
      }
    }

    .form-group {
      margin-bottom: var(--field-spacing, 1rem);

      label {
        font-size: 0.8125rem;
        line-height: 1.4;
        margin-bottom: 0.4rem;
        gap: 0.35rem;

        i {
          font-size: 0.9rem;
        }
      }

      input {
        height: 2.25rem;
        padding: 0 0.625rem;
        font-size: 0.875rem;
      }
    }

    .password-input {
      input {
        padding-right: 2.5rem;
      }

      .toggle-password {
        right: 0.5rem;
        padding: 0.4rem;

        i {
          font-size: 1.1rem;
        }
      }
    }

    .forgot-link {
      margin: -0.25rem 0 0.5rem;

      a {
        font-size: 0.85rem;
      }
    }

    .email-input-group {
      gap: 0.4rem;

      .send-code-btn {
        height: 2.25rem;
        padding: 0 0.625rem;
        font-size: 0.8125rem;
      }
    }

    .message {
      padding: 0.65rem 0.85rem;
      font-size: 0.85rem;
      margin-bottom: 0.75rem;
    }

    .submit-btn {
      height: 2.5rem;
      padding: 0;
      font-size: 0.9rem;
    }
  }

  .modal-footer {
    margin-top: 0.5rem;
    font-size: 0.85rem;
  }
}
</style>
