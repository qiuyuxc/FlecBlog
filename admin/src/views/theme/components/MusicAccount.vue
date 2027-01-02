<script setup lang="ts">
import { computed, onBeforeUnmount, onDeactivated, onMounted, ref, watch } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import {
  checkMusicQR,
  createMusicQR,
  getMusicStatus,
  revokeMusic,
  type MusicProvider,
  type MusicQR,
  type MusicStatus,
} from '@/api/music';
import { t } from '@/utils/i18n';

const props = defineProps<{ provider: MusicProvider; showLogin: boolean }>();
const app = t(`music.${props.provider}`);
const title = t('music.title', { app });
const loginLabel = t('music.login', { app });
const status = ref<MusicStatus>();
const busy = ref(false);
const visible = ref(false);
const qr = ref<MusicQR>();
const state = ref<'waiting' | 'scanned' | 'expired' | 'error'>('waiting');
const error = ref('');
let timer: ReturnType<typeof setTimeout> | undefined;
let expiresAt = 0;

const description = computed(() => {
  const account = status.value;
  if (!account) return '';
  if (account.unavailable) return t('music.unavailable');
  if (!props.showLogin) return account.nickname;
  if (!account.enabled) {
    return t('music.configure', {
      endpoint: props.provider === 'kugou' ? 'KUGOU_API_URL' : 'NETEASE_API_URL',
    });
  }
  if (!account.connected) return t('music.preview');
  return t(account.vip ? 'music.vip' : 'music.standard', {
    name: account.nickname || title,
  });
});

async function refresh() {
  error.value = '';
  try {
    status.value = await getMusicStatus(props.provider);
  } catch (e) {
    error.value = (e as Error).message;
  }
}

function cancel() {
  clearTimeout(timer);
  visible.value = false;
  const pending = qr.value;
  qr.value = undefined;
  if (pending) void revokeMusic(props.provider, pending.id).catch(() => {});
}

async function poll(id: string) {
  if (!visible.value || qr.value?.id !== id) return;
  if (Date.now() >= expiresAt) {
    state.value = 'expired';
    return;
  }
  try {
    const result = await checkMusicQR(props.provider, id);
    if (qr.value?.id !== id) return;
    if (result.state === 'connected') {
      qr.value = undefined;
      visible.value = false;
      ElMessage.success(t('music.authorized'));
      await refresh();
      return;
    }
    state.value = result.state;
    if (result.state !== 'expired') timer = setTimeout(() => poll(id), 3000);
  } catch (e) {
    if (qr.value?.id !== id) return;
    state.value = 'error';
    error.value = (e as Error).message;
  }
}

async function begin() {
  busy.value = true;
  error.value = '';
  visible.value = true;
  state.value = 'waiting';
  try {
    const result = await createMusicQR(props.provider);
    if (!visible.value) {
      await revokeMusic(props.provider, result.id);
      return;
    }
    qr.value = result;
    expiresAt = Date.now() + result.expires_in * 1000;
    timer = setTimeout(() => poll(result.id), 3000);
  } catch (e) {
    state.value = 'error';
    error.value = (e as Error).message;
  } finally {
    busy.value = false;
  }
}

async function revoke() {
  const confirmed = await ElMessageBox.confirm(
    t('music.revokeConfirm', { app }),
    t('music.revoke'),
    {
      type: 'warning',
      confirmButtonText: t('music.revoke'),
      cancelButtonText: t('common.cancel'),
    }
  ).catch(() => false);
  if (!confirmed) return;
  busy.value = true;
  try {
    const result = await revokeMusic(props.provider);
    if (props.provider === 'kugou') ElMessage.success(t('music.kugouRevoked'));
    else if (result.logged_out) ElMessage.success(t('music.revoked', { app }));
    else ElMessage.warning(t('music.revokedLocal'));
    await refresh();
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    busy.value = false;
  }
}

onMounted(refresh);
watch(
  () => props.showLogin,
  active => {
    if (!active) cancel();
  }
);
onBeforeUnmount(cancel);
onDeactivated(cancel);
</script>

<template>
  <div v-if="showLogin || status?.connected" class="music-account">
    <div>
      <strong>{{ title }}</strong>
      <div>{{ description }}</div>
      <div v-if="error && !visible" role="alert">{{ error }}</div>
    </div>
    <el-button v-if="status?.connected" type="danger" plain :loading="busy" @click="revoke">
      {{ t('music.revoke') }}
    </el-button>
    <el-button
      v-else-if="status?.enabled"
      type="primary"
      plain
      :aria-label="loginLabel"
      :loading="busy"
      @click="begin"
    >
      {{ t('music.scanLogin') }}
    </el-button>
    <el-button v-else-if="error" @click="refresh">{{ t('music.retry') }}</el-button>
  </div>
  <el-dialog
    v-model="visible"
    append-to-body
    :title="loginLabel"
    width="min(380px, 92vw)"
    @close="cancel"
  >
    <div class="music-qr">
      <el-skeleton v-if="busy" :rows="4" animated />
      <template v-else-if="state === 'error' || state === 'expired'">
        <p role="alert">{{ state === 'error' ? error : t('music.expired') }}</p>
        <el-button @click="begin">{{ t('music.retry') }}</el-button>
      </template>
      <template v-else-if="qr">
        <img :src="qr.qr_code" :alt="loginLabel" />
        <p aria-live="polite">{{ t(`music.${state}`, { app }) }}</p>
      </template>
    </div>
  </el-dialog>
</template>

<style scoped lang="scss">
.music-account {
  display: flex;
  align-items: center;
  justify-content: space-between;
  width: 100%;
  margin-top: 12px;
  gap: 10px;
  font-size: 13px;
  line-height: 1.65;
  color: var(--el-text-color-secondary);
  > div {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .el-button {
    flex-shrink: 0;
  }
  strong {
    color: var(--el-text-color-primary);
  }
}
.music-qr {
  text-align: center;
  img {
    width: 200px;
    max-width: 100%;
    image-rendering: pixelated;
  }
}
[role='alert'] {
  color: var(--el-color-danger);
}
</style>
