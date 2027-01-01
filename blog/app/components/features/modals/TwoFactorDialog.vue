<script setup lang="ts">
import { setupTwoFactor, enableTwoFactor, disableTwoFactor } from '~/composables/api/user';
import type { TwoFactorSetup } from '~~/types/auth';

const props = defineProps<{ challenge?: string }>();
const emit = defineEmits<{ close: []; verified: [] }>();
const { userInfo } = useUser();
const { finishLogin } = useAuthActions();
const toast = useToast();
const { copy, copied } = useClipboard({ legacy: true });
const setup = ref<TwoFactorSetup>();
const showingKey = ref(true);
const recovery = ref<string[]>([]);
const password = ref('');
const code = ref('');
const loading = ref(false);
const error = ref('');
const pairing = !props.challenge && !userInfo.value?.two_factor_enabled;
const confirmText = computed(() => {
  if (props.challenge) return $t('security.verify');
  if (recovery.value.length) return $t('security.saved');
  if (!pairing) return $t('security.disable');
  if (!setup.value) return $t('security.retry');
  return showingKey.value ? $t('security.added') : $t('security.enable');
});

function returnToKey() {
  code.value = '';
  password.value = '';
  error.value = '';
  showingKey.value = true;
}

async function submit() {
  if (loading.value) return;
  if (recovery.value.length) {
    emit('close');
    return;
  }
  loading.value = true;
  error.value = '';
  try {
    if (pairing && !setup.value) {
      const enrollment = await setupTwoFactor();
      if (!enrollment?.secret || !enrollment.setup_token)
        throw new Error($t('error.twoFactorSetupExpired'));
      setup.value = enrollment;
      return;
    }
    if (pairing && showingKey.value) {
      showingKey.value = false;
      return;
    }
    if (setup.value?.password_required && !password.value) {
      error.value = $t('security.loginPassword');
      return;
    }
    if (pairing && !/^\d{6}$/.test(code.value)) {
      error.value = $t('security.firstCode');
      return;
    }
    if (!code.value) {
      error.value = $t('security.codeHint');
      return;
    }
    if (props.challenge) {
      await finishLogin(props.challenge, code.value);
      emit('verified');
      return;
    }
    const result = setup.value
      ? await enableTwoFactor(code.value, setup.value.setup_token, password.value)
      : await disableTwoFactor(code.value);
    setAccessToken(result.access_token);
    userInfo.value = result.user;
    setup.value = undefined;
    password.value = '';
    code.value = '';
    if (result.recovery_codes?.length) {
      recovery.value = result.recovery_codes;
    } else {
      toast.success($t('security.disabled'));
      emit('close');
    }
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    loading.value = false;
  }
}

onMounted(() => {
  if (pairing) void submit();
});
</script>

<template>
  <UiBaseDialog
    :model-value="true"
    :title="$t('security.twoFactor')"
    :confirm-text="confirmText"
    :loading="loading"
    :close-on-click-outside="!recovery.length"
    @update:model-value="emit('close')"
    @confirm="submit"
  >
    <form class="factor" @submit.prevent="submit">
      <template v-if="recovery.length">
        <strong>{{ $t('security.recovery') }}</strong>
        <p>{{ $t('security.recoveryHint') }}</p>
        <div class="codes">
          <code v-for="value in recovery" :key="value">{{ value }}</code>
        </div>
      </template>
      <div v-else-if="pairing && showingKey" class="pair">
        <template v-if="setup">
          <p>{{ $t('security.scan') }}</p>
          <img :src="setup.qr_code" :alt="$t('security.twoFactor')" />
          <span>{{ $t('security.manualKey') }}</span>
          <code>{{ setup.secret }}</code>
          <button type="button" @click="copy(setup.secret)">
            {{ copied ? $t('security.copied') : $t('security.copyKey') }}
          </button>
        </template>
        <p v-else-if="loading">{{ $t('common.loadingEllipsis') }}</p>
      </div>
      <template v-else>
        <template v-if="setup">
          <p>{{ $t('security.firstCode') }}</p>
          <input
            v-if="setup.password_required"
            v-model="password"
            type="password"
            :placeholder="$t('security.loginPassword')"
            autocomplete="current-password"
            :disabled="loading"
          />
        </template>
        <p v-else>{{ challenge ? $t('security.codeHint') : $t('security.disableHint') }}</p>
        <input
          v-model.trim="code"
          type="text"
          :placeholder="setup ? $t('security.totp') : $t('security.code')"
          :aria-label="setup ? $t('security.totp') : $t('security.code')"
          :inputmode="setup ? 'numeric' : 'text'"
          :maxlength="setup ? 6 : 32"
          :disabled="loading"
          autocomplete="one-time-code"
          @keydown.enter.prevent="submit"
        />
        <button v-if="setup" type="button" :disabled="loading" @click="returnToKey">
          {{ $t('security.showKey') }}
        </button>
      </template>
      <p v-if="error" role="alert">{{ error }}</p>
    </form>
  </UiBaseDialog>
</template>

<style scoped lang="scss">
.factor {
  display: grid;
  gap: 14px;
  color: var(--font-color);
  line-height: 1.6;
  font-size: 14px;

  .pair {
    display: grid;
    gap: 8px;
    text-align: center;
  }

  button {
    background: transparent;
    color: var(--theme-color);
    border: 0;
    cursor: pointer;
  }

  input {
    min-width: 0;
    padding: 10px 12px;
    border-radius: 8px;
    border: 1px solid var(--flec-border);
    color: inherit;
    background: var(--flec-heavy-bg);
    font-size: 16px;

    &:focus {
      border-color: var(--theme-color);
    }
  }

  img {
    width: 184px;
    margin: 0 auto;
    padding: 12px;
    background: white;
  }
  code {
    text-align: center;
    overflow-wrap: anywhere;
    user-select: all;
  }
  [role='alert'] {
    color: #d74444;
  }
}

.codes {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(158px, 1fr));
  gap: 8px;
  padding: 12px;
  border-radius: 8px;
  background: var(--flec-heavy-bg);
  font-size: 13px;
  user-select: all;
}
</style>
