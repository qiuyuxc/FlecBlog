<script setup lang="ts">
import { computed } from 'vue';
import { t } from '@/utils/i18n';

const props = defineProps<{
  blogUrl: string;
  originalBlogUrl?: string;
  original: Record<string, string>;
  loading: boolean;
}>();
const form = defineModel<Record<string, string>>('form', { required: true });
const indexNowKey = /^[a-zA-Z0-9-]{8,128}$/;
const changed = (field: string) => form.value[field] !== props.original[field];

function isPublicHost(host: string) {
  // URL 已将简写 IPv4、IPv6 和国际化域名转换为标准形式。
  if (host.startsWith('[')) return /^\[[23][0-9a-f]{3}:/.test(host);
  if (/^\d+\.\d+\.\d+\.\d+$/.test(host)) {
    const [first = 0, second = 0] = host.split('.').map(Number);
    return !(
      [0, 10, 127].includes(first) ||
      first >= 224 ||
      (first === 100 && second >= 64 && second <= 127) ||
      (first === 169 && second === 254) ||
      (first === 172 && second >= 16 && second <= 31) ||
      (first === 192 && second === 168) ||
      (first === 198 && (second === 18 || second === 19))
    );
  }
  return (
    host !== 'blog.your-domain.com' &&
    host.length <= 253 &&
    /^([a-z0-9-]{1,63}\.)+[a-z][a-z0-9-]{1,62}$/.test(host) &&
    !/(^|\.)(localhost|localdomain|local|lan|internal|home\.arpa)$/.test(host)
  );
}

function publicBlogUrl(value: string) {
  const raw = value.trim();
  if (!/^https?:\/\/[^/?#@\\\s]+(?:\/[^?#\\\s]*)?$/i.test(raw)) return '';
  try {
    const url = new URL(raw);
    url.hostname = url.hostname.replace(/\.$/, '');
    if (url.username || url.password || url.port === '0' || !isPublicHost(url.hostname)) return '';
    return url.href.replace(/\/+$/, '');
  } catch {
    return '';
  }
}

const defaultSite = computed(() => publicBlogUrl(props.blogUrl));
const site = computed(() =>
  form.value.site_url ? publicBlogUrl(form.value.site_url) : defaultSite.value
);
const invalidSite = computed(
  () =>
    !site.value &&
    (Boolean(form.value.site_url) ||
      form.value['indexnow.enabled'] === 'true' ||
      form.value['baidu.enabled'] === 'true')
);

const keyFile = computed(() => {
  const key = form.value['indexnow.key'] || '';
  if (!site.value || !indexNowKey.test(key) || changed('site_url')) return '';
  if (!form.value.site_url && props.blogUrl !== props.originalBlogUrl) return '';
  if (changed('indexnow.enabled') || changed('indexnow.key')) return '';
  return `${site.value}/${key}.txt`;
});

function enableIndexNow() {
  if (form.value['indexnow.enabled'] !== 'true' || form.value['indexnow.key']) return;
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  form.value['indexnow.key'] = Array.from(bytes, byte => byte.toString(16).padStart(2, '0')).join(
    ''
  );
}

function validationError() {
  const indexNow = form.value['indexnow.enabled'] === 'true';
  const baidu = form.value['baidu.enabled'] === 'true';
  if (invalidSite.value) return t('setting.indexing.invalidSite');
  if (indexNow && !indexNowKey.test(form.value['indexnow.key'] || '')) {
    return t('setting.indexing.invalidKey');
  }
  if (baidu && !/^[a-zA-Z0-9_-]{1,128}$/.test(form.value['baidu.token'] || '')) {
    return t('setting.indexing.invalidToken');
  }
}

defineExpose({ validationError });
</script>

<template>
  <el-form :model="form" :disabled="loading" class="indexing-form" label-width="140px">
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': changed('site_url') }">{{
          t('setting.basic.blogUrl')
        }}</span>
      </template>
      <el-input
        v-model.trim="form.site_url"
        type="url"
        :placeholder="defaultSite || t('setting.basic.blogUrlPlaceholder')"
        clearable
      />
      <div class="hint" :class="{ 'invalid-site': invalidSite }">
        {{ invalidSite ? t('setting.indexing.invalidSite') : t('setting.indexing.siteHint') }}
      </div>
      <div class="hint">{{ t('setting.indexing.summary') }}</div>
    </el-form-item>

    <el-divider content-position="left">{{ t('setting.indexing.bing') }}</el-divider>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': changed('indexnow.enabled') }">{{
          t('setting.indexing.enable')
        }}</span>
      </template>
      <el-switch
        v-model="form['indexnow.enabled']"
        active-value="true"
        inactive-value="false"
        :aria-label="t('setting.indexing.bing')"
        @change="enableIndexNow"
      />
      <span class="hint">{{ t('setting.indexing.bingHint') }}</span>
    </el-form-item>
    <el-form-item v-if="form['indexnow.enabled'] === 'true'" required>
      <template #label>
        <span :class="{ 'field-modified': changed('indexnow.key') }">{{
          t('setting.indexing.siteKey')
        }}</span>
      </template>
      <el-input
        v-model.trim="form['indexnow.key']"
        type="password"
        show-password
        autocomplete="new-password"
      />
      <div class="hint">
        {{ t('setting.indexing.keyHint') }}
        <el-link
          v-if="keyFile"
          :href="keyFile"
          target="_blank"
          rel="noopener noreferrer"
          type="primary"
        >
          {{ t('setting.indexing.verify') }}
        </el-link>
      </div>
    </el-form-item>

    <el-divider content-position="left">{{ t('setting.indexing.baidu') }}</el-divider>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': changed('baidu.enabled') }">{{
          t('setting.indexing.enable')
        }}</span>
      </template>
      <el-switch
        v-model="form['baidu.enabled']"
        active-value="true"
        inactive-value="false"
        :aria-label="t('setting.indexing.baidu')"
      />
      <span class="hint">{{ t('setting.indexing.baiduHint') }}</span>
    </el-form-item>
    <el-form-item v-if="form['baidu.enabled'] === 'true'" required>
      <template #label>
        <span :class="{ 'field-modified': changed('baidu.token') }">Token</span>
      </template>
      <el-input
        v-model.trim="form['baidu.token']"
        type="password"
        show-password
        autocomplete="new-password"
      />
      <el-link
        href="https://ziyuan.baidu.com/linksubmit/index"
        target="_blank"
        rel="noopener noreferrer"
        type="primary"
      >
        {{ t('setting.indexing.getToken') }}
      </el-link>
    </el-form-item>
  </el-form>
</template>

<style scoped>
.indexing-form {
  max-width: 95%;
  margin: 0 auto;
}

.indexing-form :deep(.el-form-item__content) {
  column-gap: 12px;
  row-gap: 6px;
}

.hint {
  color: var(--el-text-color-secondary);
  font-size: 13px;
  line-height: 1.6;
}

.hint.invalid-site {
  color: var(--el-color-danger);
}

.hint .el-link {
  font-size: inherit;
  vertical-align: baseline;
}

@media (max-width: 768px) {
  .indexing-form {
    max-width: none;
  }

  .indexing-form :deep(.el-form-item) {
    display: block;
    margin-bottom: 14px;
  }

  .indexing-form :deep(.el-form-item__label) {
    justify-content: flex-start;
    height: auto;
    line-height: 24px;
    margin-bottom: 4px;
  }

  .indexing-form :deep(.el-form-item__content) {
    flex-wrap: wrap;
    line-height: 24px;
  }

  .indexing-form :deep(.el-switch + .hint) {
    flex: 1;
  }
}
</style>
