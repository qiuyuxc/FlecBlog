<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { useClipboard } from '@vueuse/core';
import { ElMessage, ElMessageBox } from 'element-plus';
import {
  bindOAuth,
  disableTwoFactor,
  enableTwoFactor,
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
const step = ref<'account' | 'pair' | 'confirm' | 'disable' | 'recovery'>('account');
const { copy, copied } = useClipboard({ legacy: true });
const password = ref('');
const setup = ref<TwoFactorSetup>();
const code = ref('');
const codes = ref<string[]>([]);
const error = ref('');
const canConfirm = computed(() => {
  if (step.value === 'disable') return !!code.value;
  return (
    !!setup.value &&
    /^\d{6}$/.test(code.value) &&
    (!setup.value.password_required || !!password.value)
  );
});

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

async function begin() {
  if (busy.value) return;
  error.value = '';
  if (user.value?.two_factor_enabled) {
    step.value = 'disable';
    return;
  }
  busy.value = true;
  try {
    const pairing = await setupTwoFactor();
    if (!pairing?.secret || !pairing.setup_token) throw new Error(t('error.twoFactorSetupExpired'));
    setup.value = pairing;
    step.value = 'pair';
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    busy.value = false;
  }
}

function returnToKey() {
  code.value = '';
  password.value = '';
  error.value = '';
  step.value = 'pair';
}

async function submit() {
  if (busy.value || !canConfirm.value) return;
  const enrollment = setup.value;
  if (!enrollment && step.value !== 'disable') return;
  busy.value = true;
  error.value = '';
  try {
    const result = enrollment
      ? await enableTwoFactor(code.value, enrollment.setup_token, password.value)
      : await disableTwoFactor(code.value);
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
    <div v-else-if="step === 'pair' && setup" class="pair">
      <p>{{ t('security.scan') }}</p>
      <img :src="setup.qr_code" :alt="t('security.twoFactor')" />
      <div>{{ t('security.manualKey') }}</div>
      <code>{{ setup.secret }}</code>
      <el-button link type="primary" @click="copy(setup.secret)">{{
        copied ? t('security.copied') : t('security.copyKey')
      }}</el-button>
    </div>
    <form
      v-else-if="step === 'confirm' || step === 'disable'"
      id="verify-factor"
      @submit.prevent="submit"
    >
      <template v-if="step === 'confirm'">
        <p>{{ t('security.firstCode') }}</p>
        <el-input
          v-if="setup?.password_required"
          v-model="password"
          class="current-password"
          type="password"
          show-password
          autocomplete="current-password"
          :placeholder="t('security.loginPassword')"
        />
      </template>
      <p v-else>{{ t('security.disableHint') }}</p>
      <el-input
        v-model.trim="code"
        autocomplete="one-time-code"
        :inputmode="step === 'confirm' ? 'numeric' : 'text'"
        :maxlength="step === 'confirm' ? 6 : 32"
        :placeholder="step === 'confirm' ? t('security.totp') : t('security.code')"
      />
    </form>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <template v-if="step !== 'account'" #footer>
      <el-button v-if="step === 'recovery'" type="primary" @click="visible = false">{{
        t('security.saved')
      }}</el-button>
      <template v-else>
        <el-button v-if="step === 'confirm'" :disabled="busy" @click="returnToKey">{{
          t('security.showKey')
        }}</el-button>
        <el-button v-else :disabled="busy" @click="back">{{ t('common.cancel') }}</el-button>
        <el-button
          v-if="step === 'pair'"
          type="primary"
          :disabled="!setup"
          @click="step = 'confirm'"
          >{{ t('security.added') }}</el-button
        >
        <el-button
          v-else
          :type="step === 'disable' ? 'danger' : 'primary'"
          :loading="busy"
          :disabled="!canConfirm"
          native-type="submit"
          form="verify-factor"
          >{{ step === 'disable' ? t('security.disable') : t('security.enable') }}</el-button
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
.current-password {
  margin-bottom: 12px;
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
    margin: 6px 0;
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
