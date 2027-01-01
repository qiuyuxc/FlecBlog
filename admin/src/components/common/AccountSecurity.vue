<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import {
  bindOAuth,
  changeTwoFactor,
  getAdminProviders,
  setupTwoFactor,
  unbindOAuth,
} from '@/api/user';
import { fetchUserInfo, getUserInfo, setAccessToken, setUserInfo } from '@/utils/auth';
import { t } from '@/utils/i18n';
import { oauthProviders } from '@/utils/oauth';
import type { TwoFactorSetup } from '@/types/user';

const emit = defineEmits<{ close: [] }>();
const visible = ref(true);
const busy = ref(false);
const user = computed(getUserInfo);
const enabledProviders = ref<string[]>([]);
const providers = computed(() => oauthProviders.filter(p => enabledProviders.value.includes(p.id)));
const step = ref<'account' | 'password' | 'pair' | 'disable' | 'recovery'>('account');
const password = ref('');
const setup = ref<TwoFactorSetup>();
const code = ref('');
const codes = ref<string[]>([]);
const error = ref('');

onMounted(async () => {
  try {
    enabledProviders.value = await getAdminProviders();
  } catch {
    error.value = t('setting.oauthLoadFailed');
  }
});

async function changeBinding(provider: string, name: string) {
  if (busy.value) return;
  const linked = user.value?.linked_oauths.includes(provider);
  if (linked) {
    const confirmed = await ElMessageBox.confirm(
      t('security.unbindConfirm', { name }),
      t('security.unbind'),
      {
        confirmButtonText: t('security.unbind'),
        cancelButtonText: t('common.cancel'),
        type: 'warning',
      }
    ).catch(() => false);
    if (!confirmed) return;
  }
  busy.value = true;
  error.value = '';
  try {
    if (linked) {
      await unbindOAuth(provider);
      await fetchUserInfo();
      ElMessage.success(t('security.unbound'));
    } else {
      const { url } = await bindOAuth(provider);
      window.location.assign(url);
    }
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    busy.value = false;
  }
}

function back() {
  password.value = '';
  code.value = '';
  setup.value = undefined;
  error.value = '';
  step.value = 'account';
}

function begin() {
  if (user.value?.two_factor_enabled) {
    step.value = 'disable';
    return;
  }
  step.value = 'password';
  if (!user.value?.has_password) submit();
}

async function submit() {
  if (busy.value) return;
  busy.value = true;
  error.value = '';
  try {
    if (step.value === 'password') {
      setup.value = await setupTwoFactor(password.value);
      password.value = '';
      step.value = 'pair';
      return;
    }
    const result = await changeTwoFactor(code.value, setup.value?.setup_token);
    setAccessToken(result.access_token);
    setUserInfo(result.user);
    back();
    if (result.recovery_codes?.length) {
      codes.value = result.recovery_codes;
      step.value = 'recovery';
    } else {
      ElMessage.success(t('security.disabled'));
    }
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <el-dialog
    v-model="visible"
    :title="step === 'account' ? t('security.title') : t('security.twoFactor')"
    width="min(460px, 93vw)"
    append-to-body
    :show-close="!busy && step !== 'recovery'"
    :close-on-click-modal="false"
    :close-on-press-escape="!busy && step !== 'recovery'"
    @closed="emit('close')"
  >
    <template v-if="step === 'account'">
      <div class="security-row">
        <div>
          <strong>{{ t('security.twoFactor') }}</strong>
          <p>{{ user?.two_factor_enabled ? t('security.enabled') : t('security.description') }}</p>
        </div>
        <el-button
          :type="user?.two_factor_enabled ? 'default' : 'primary'"
          :disabled="busy"
          @click="begin"
        >
          {{ user?.two_factor_enabled ? t('security.disable') : t('security.enable') }}
        </el-button>
      </div>
      <template v-if="providers.length">
        <el-divider content-position="left">{{ t('setting.oauth.adminProviders') }}</el-divider>
        <div v-for="provider in providers" :key="provider.id" class="security-row">
          <span><i :class="provider.icon" /> {{ provider.name }}</span>
          <el-button :disabled="busy" @click="changeBinding(provider.id, provider.name)">
            {{
              user?.linked_oauths.includes(provider.id) ? t('security.unbind') : t('security.bind')
            }}
          </el-button>
        </div>
      </template>
    </template>
    <template v-else-if="step === 'recovery'">
      <strong>{{ t('security.recovery') }}</strong>
      <p>{{ t('security.recoveryHint') }}</p>
      <div class="recovery-codes">
        <code v-for="value in codes" :key="value">{{ value }}</code>
      </div>
    </template>
    <form v-else id="verify-factor" @submit.prevent="submit">
      <template v-if="step === 'password'">
        <p>{{ t('security.description') }}</p>
        <el-input
          v-if="user?.has_password"
          v-model="password"
          type="password"
          show-password
          autocomplete="current-password"
          :placeholder="t('login.passwordPlaceholder')"
        />
      </template>
      <template v-else>
        <div v-if="setup" class="pair">
          <p>{{ t('security.scan') }}</p>
          <img :src="setup.qr_code" :alt="t('security.twoFactor')" />
          <code>{{ setup.secret }}</code>
        </div>
        <p v-else>{{ t('security.disableHint') }}</p>
        <el-input
          v-model.trim="code"
          autocomplete="one-time-code"
          :maxlength="setup ? 6 : 32"
          :placeholder="setup ? t('security.totp') : t('security.code')"
        />
      </template>
    </form>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <template v-if="step !== 'account'" #footer>
      <el-button v-if="step === 'recovery'" type="primary" @click="visible = false">{{
        t('security.saved')
      }}</el-button>
      <template v-else>
        <el-button :disabled="busy" @click="back">{{ t('common.cancel') }}</el-button>
        <el-button
          :type="step === 'disable' ? 'danger' : 'primary'"
          :loading="busy"
          :disabled="step === 'password' ? user?.has_password && !password : !code"
          native-type="submit"
          form="verify-factor"
          >{{
            step === 'disable'
              ? t('security.disable')
              : step === 'pair'
                ? t('security.enable')
                : t('common.confirm')
          }}</el-button
        >
      </template>
    </template>
  </el-dialog>
</template>

<style scoped lang="scss">
.security-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 18px;
  padding: 7px 0;

  i {
    font-size: 18px;
    margin-right: 6px;
    vertical-align: middle;
  }
}
p {
  color: var(--el-text-color-secondary);
  line-height: 1.6;
  margin: 6px 0 12px;
}
.error {
  color: var(--el-color-danger);
}
.pair {
  text-align: center;
  img {
    display: block;
    width: 184px;
    margin: 0 auto;
    padding: 12px;
    background: white;
  }
  code {
    display: block;
    margin: 10px 0 18px;
    word-break: break-all;
    user-select: all;
  }
}
.recovery-codes {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(158px, 1fr));
  gap: 9px;
  padding: 14px;
  border-radius: 8px;
  background: var(--el-fill-color-light);
  text-align: center;
  font-size: 13px;
  user-select: all;
}
</style>
