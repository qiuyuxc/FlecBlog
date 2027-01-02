<template>
  <el-form :model="form" label-width="140px" class="setting-form">
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': isFieldModified('admin_providers') }">{{
          t('setting.oauth.adminProviders')
        }}</span>
      </template>
      <el-select
        v-model="adminProviders"
        multiple
        clearable
        :disabled="loading"
        :placeholder="t('setting.oauth.passwordOnly')"
      >
        <el-option
          v-for="provider in oauthProviders"
          :key="provider.id"
          :label="provider.name"
          :value="provider.id"
        >
          <i :class="provider.icon" /> {{ provider.name }}
        </el-option>
      </el-select>
      <div class="hint">{{ t('setting.oauth.adminHint') }}</div>
    </el-form-item>
    <el-segmented v-model="category" :options="categories" />
  </el-form>

  <el-form
    v-show="category === 'enterprise'"
    :model="form"
    label-width="140px"
    class="setting-form"
  >
    <el-divider content-position="left">{{ t('setting.oauth.divFeishu') }}</el-divider>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': isFieldModified('feishu.enabled') }">{{
          t('setting.oauth.enableFeishu')
        }}</span>
      </template>
      <el-switch
        v-model="form['feishu.enabled']"
        active-value="true"
        inactive-value="false"
        :disabled="loading"
        :aria-label="t('setting.oauth.enableFeishu')"
        @change="fillCallback"
      />
      <div class="hint">{{ t('setting.oauth.feishuHint') }}</div>
    </el-form-item>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': isFieldModified('feishu.frontend_enabled') }">{{
          t('setting.oauth.feishuFrontend')
        }}</span>
      </template>
      <el-switch
        v-model="form['feishu.frontend_enabled']"
        active-value="true"
        inactive-value="false"
        :disabled="loading || !feishuEnabled"
        :aria-label="t('setting.oauth.feishuFrontend')"
      />
      <div class="hint">{{ t('setting.oauth.feishuFrontendHint') }}</div>
    </el-form-item>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': isFieldModified('feishu.frontend_hint') }">{{
          t('setting.oauth.feishuLoginHint')
        }}</span>
      </template>
      <el-input
        v-model="form['feishu.frontend_hint']"
        type="textarea"
        :autosize="{ minRows: 2, maxRows: 4 }"
        :disabled="loading"
        :placeholder="t('setting.oauth.feishuLoginHintPlaceholder')"
      />
    </el-form-item>
    <el-form-item v-for="field in feishuFields" :key="field.key" :required="feishuEnabled">
      <template #label>
        <span :class="{ 'field-modified': isFieldModified(field.key) }">{{ field.label }}</span>
      </template>
      <el-input
        v-model.trim="form[field.key]"
        :type="field.key === 'feishu.app_secret' ? 'password' : 'text'"
        :show-password="field.key === 'feishu.app_secret'"
        :disabled="loading"
        :placeholder="field.placeholder"
        autocomplete="off"
      />
      <div v-if="field.key === 'feishu.redirect_url'" class="hint">
        {{ t('setting.oauth.callbackHint') }}
      </div>
    </el-form-item>
  </el-form>

  <el-form v-show="category === 'general'" :model="form" label-width="140px" class="setting-form">
    <template v-for="provider in providers" :key="provider.id">
      <el-divider content-position="left">{{ t(`setting.oauth.div${provider.key}`) }}</el-divider>
      <el-form-item>
        <template #label>
          <span :class="{ 'field-modified': isFieldModified(`${provider.id}.enabled`) }">{{
            t(`setting.oauth.enable${provider.key}`)
          }}</span>
        </template>
        <el-switch
          v-model="form[`${provider.id}.enabled`]"
          active-value="true"
          inactive-value="false"
          :disabled="loading"
        />
      </el-form-item>
      <el-form-item>
        <template #label>
          <span :class="{ 'field-modified': isFieldModified(`${provider.id}.client_id`) }"
            >Client ID</span
          >
        </template>
        <el-input
          v-model="form[`${provider.id}.client_id`]"
          :placeholder="`${provider.name} Client ID`"
          :disabled="loading"
        />
      </el-form-item>
      <el-form-item>
        <template #label>
          <span :class="{ 'field-modified': isFieldModified(`${provider.id}.client_secret`) }"
            >Client Secret</span
          >
        </template>
        <el-input
          v-model="form[`${provider.id}.client_secret`]"
          type="password"
          show-password
          :placeholder="`${provider.name} Client Secret`"
          :disabled="loading"
          autocomplete="off"
        />
      </el-form-item>
      <el-form-item>
        <template #label>
          <span :class="{ 'field-modified': isFieldModified(`${provider.id}.redirect_url`) }">{{
            t('setting.oauth.redirectUrl')
          }}</span>
        </template>
        <el-input
          v-model="form[`${provider.id}.redirect_url`]"
          :placeholder="t('setting.oauth.redirectUrlPlaceholder', { provider: provider.id })"
          :disabled="loading"
        />
      </el-form-item>
    </template>

    <el-divider content-position="left">{{ t('setting.oauth.divQq') }}</el-divider>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': isFieldModified('qq.enabled') }">{{
          t('setting.oauth.enableQq')
        }}</span>
      </template>
      <el-switch
        v-model="form['qq.enabled']"
        active-value="true"
        inactive-value="false"
        :disabled="loading"
      />
    </el-form-item>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': isFieldModified('qq.client_id') }">AppID</span>
      </template>
      <el-input
        v-model="form['qq.client_id']"
        :placeholder="t('setting.oauth.qqAppIdPlaceholder')"
        :disabled="loading"
      />
    </el-form-item>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': isFieldModified('qq.client_secret') }">AppKey</span>
      </template>
      <el-input
        v-model="form['qq.client_secret']"
        type="password"
        show-password
        :placeholder="t('setting.oauth.qqAppKeyPlaceholder')"
        :disabled="loading"
        autocomplete="off"
      />
    </el-form-item>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': isFieldModified('qq.redirect_url') }">{{
          t('setting.oauth.redirectUrl')
        }}</span>
      </template>
      <el-input
        v-model="form['qq.redirect_url']"
        :placeholder="t('setting.oauth.redirectUrlPlaceholder', { provider: 'qq' })"
        :disabled="loading"
      />
    </el-form-item>

    <el-divider content-position="left">{{ t('setting.oauth.divMicrosoft') }}</el-divider>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': isFieldModified('microsoft.enabled') }">{{
          t('setting.oauth.enableMicrosoft')
        }}</span>
      </template>
      <el-switch
        v-model="form['microsoft.enabled']"
        active-value="true"
        inactive-value="false"
        :disabled="loading"
      />
    </el-form-item>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': isFieldModified('microsoft.client_id') }">Client ID</span>
      </template>
      <el-input
        v-model="form['microsoft.client_id']"
        placeholder="Microsoft Application (client) ID"
        :disabled="loading"
      />
    </el-form-item>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': isFieldModified('microsoft.client_secret') }"
          >Client Secret</span
        >
      </template>
      <el-input
        v-model="form['microsoft.client_secret']"
        type="password"
        show-password
        placeholder="Microsoft Client Secret"
        :disabled="loading"
        autocomplete="off"
      />
    </el-form-item>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': isFieldModified('microsoft.redirect_url') }">{{
          t('setting.oauth.redirectUrl')
        }}</span>
      </template>
      <el-input
        v-model="form['microsoft.redirect_url']"
        :placeholder="t('setting.oauth.redirectUrlPlaceholder', { provider: 'microsoft' })"
        :disabled="loading"
      />
    </el-form-item>

    <el-divider content-position="left">{{ t('setting.oauth.divWechat') }}</el-divider>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': isFieldModified('wechat.enabled') }">{{
          t('setting.oauth.enableWechat')
        }}</span>
      </template>
      <el-switch
        v-model="form['wechat.enabled']"
        active-value="true"
        inactive-value="false"
        :disabled="loading"
      />
    </el-form-item>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': isFieldModified('wechat.appid') }">AppID</span>
      </template>
      <el-input
        v-model="form['wechat.appid']"
        :placeholder="t('setting.oauth.wechatAppIdPlaceholder')"
        :disabled="loading"
      />
    </el-form-item>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': isFieldModified('wechat.secret') }">AppSecret</span>
      </template>
      <el-input
        v-model="form['wechat.secret']"
        type="password"
        show-password
        :placeholder="t('setting.oauth.wechatAppSecretPlaceholder')"
        :disabled="loading"
        autocomplete="off"
      />
    </el-form-item>

    <el-divider content-position="left">{{ t('setting.oauth.divOidc') }}</el-divider>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': isFieldModified('oidc.enabled') }">{{
          t('setting.oauth.enableOidc')
        }}</span>
      </template>
      <el-switch
        v-model="form['oidc.enabled']"
        active-value="true"
        inactive-value="false"
        :disabled="loading"
      />
    </el-form-item>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': isFieldModified('oidc.icon') }">{{
          t('setting.oauth.icon')
        }}</span>
      </template>
      <ImageUploader
        ref="iconUploaderRef"
        v-model="form['oidc.icon']"
        upload-type="blog_icon"
        width="64px"
        height="64px"
        :disabled="loading"
      />
      <el-input
        v-if="!form['oidc.icon'].startsWith('blob:')"
        v-model.trim="form['oidc.icon']"
        :placeholder="t('setting.oauth.iconUrl')"
        :disabled="loading"
        clearable
      />
    </el-form-item>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': isFieldModified('oidc.issuer_url') }">Issuer URL</span>
      </template>
      <el-input
        v-model="form['oidc.issuer_url']"
        placeholder="https://your-casdoor.example.com/.well-known/openid-configuration"
        :disabled="loading"
      />
    </el-form-item>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': isFieldModified('oidc.client_id') }">Client ID</span>
      </template>
      <el-input v-model="form['oidc.client_id']" placeholder="OIDC Client ID" :disabled="loading" />
    </el-form-item>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': isFieldModified('oidc.client_secret') }"
          >Client Secret</span
        >
      </template>
      <el-input
        v-model="form['oidc.client_secret']"
        type="password"
        show-password
        placeholder="OIDC Client Secret"
        :disabled="loading"
        autocomplete="off"
      />
    </el-form-item>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': isFieldModified('oidc.redirect_url') }">{{
          t('setting.oauth.redirectUrl')
        }}</span>
      </template>
      <el-input
        v-model="form['oidc.redirect_url']"
        :placeholder="t('setting.oauth.redirectUrlPlaceholder', { provider: 'oidc' })"
        :disabled="loading"
      />
    </el-form-item>
    <el-divider content-position="left">{{ t('oidc.provider') }}</el-divider>
    <el-form-item :label="t('oidc.enable')">
      <el-switch
        v-model="form['oidc_provider.enabled']"
        active-value="true"
        inactive-value="false"
        :disabled="loading"
      />
    </el-form-item>
    <el-form-item label="Issuer">
      <el-input :model-value="blogUrl.replace(/\/+$/, '')" readonly />
    </el-form-item>
    <el-form-item :label="t('oidc.discovery')">
      <el-input
        :model-value="`${blogUrl.replace(/\/+$/, '')}/.well-known/openid-configuration`"
        readonly
      />
    </el-form-item>
    <OIDCClients v-if="isSuperAdmin()" />
  </el-form>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import ImageUploader from '@/components/common/ImageUploader.vue';
import { t } from '@/utils/i18n';
import type { OAuthForm } from '@/types/setting';
import { isSuperAdmin } from '@/utils/auth';
import { oauthProviders } from '@/utils/oauth';
import request from '@/utils/request';
import OIDCClients from './OIDCClients.vue';

const providers = [
  { id: 'github', name: 'GitHub', key: 'Github' },
  { id: 'gitee', name: 'Gitee', key: 'Gitee' },
  { id: 'google', name: 'Google', key: 'Google' },
] as const;
const iconUploaderRef = ref<InstanceType<typeof ImageUploader>>();
const form = defineModel<OAuthForm>('form', { required: true });
const category = ref('enterprise');
const categories = [
  { label: t('setting.oauth.enterprise'), value: 'enterprise' },
  { label: t('setting.oauth.general'), value: 'general' },
];
const adminProviders = computed({
  get: () => form.value.admin_providers.split(',').filter(Boolean),
  set: (names: string[]) => {
    form.value.admin_providers = names.join(',');
  },
});
const feishuEnabled = computed(() => form.value['feishu.enabled'] === 'true');
const callback = new URL(request.getUri({ url: '/auth/feishu/callback' }), window.location.origin)
  .href;
const feishuFields = [
  { key: 'feishu.app_id', label: 'App ID', placeholder: 'cli_…' },
  { key: 'feishu.app_secret', label: 'App Secret', placeholder: 'App Secret' },
  { key: 'feishu.tenant_key', label: 'Tenant Key', placeholder: t('setting.oauth.tenantKey') },
  { key: 'feishu.redirect_url', label: t('setting.oauth.redirectUrl'), placeholder: callback },
] as const;

function fillCallback() {
  if (feishuEnabled.value && !form.value['feishu.redirect_url']) {
    form.value['feishu.redirect_url'] = callback;
  }
}

function validationError() {
  if (!feishuEnabled.value) return;
  const address = form.value['feishu.redirect_url'];
  if (
    feishuFields.some(field => !form.value[field.key]) ||
    !/^https?:\/\/[^?#\s]+\/auth\/feishu\/callback$/.test(address)
  ) {
    category.value = 'enterprise';
    return t('setting.oauth.invalidFeishu');
  }
}

defineExpose({ iconUploaderRef, validationError });

defineProps<{
  blogUrl: string;
  loading?: boolean;
  isFieldModified: (key: string) => boolean;
}>();
</script>

<style lang="scss" scoped>
.hint {
  width: 100%;
  margin-top: 5px;
  color: var(--el-text-color-secondary);
  line-height: 1.6;
  font-size: 13px;
}

.el-segmented {
  margin-bottom: 6px;
  max-width: 100%;
}

// 移动端适配
@media (max-width: 768px) {
  .setting-form {
    min-width: 0 !important;
  }

  .setting-form :deep(.el-form-item) {
    display: block;
    margin-bottom: 14px;
  }

  .setting-form :deep(.el-form-item__label) {
    width: auto !important;
    height: auto;
    line-height: 1.6;
    margin-bottom: 5px;
    font-size: 13px;
  }

  .setting-form :deep(.el-form-item__content) {
    margin-left: 0 !important;
  }

  .setting-form :deep(.el-divider__text) {
    padding: 0 8px;
  }
}
</style>
