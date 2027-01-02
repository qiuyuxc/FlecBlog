<template>
  <div class="system-settings">
    <el-card shadow="never">
      <!-- 工具栏 -->
      <div class="toolbar">
        <h2>{{ t('setting.title') }}</h2>
        <div class="actions">
          <el-button
            type="primary"
            :loading="saving"
            :disabled="loading || !canEditSettings"
            @click="handleSave"
          >
            {{ t('setting.saveConfig') }}
          </el-button>
          <el-button :disabled="loading || saving" @click="loadAllConfigs">{{
            t('common.reset')
          }}</el-button>
        </div>
      </div>

      <!-- 标签页 -->
      <el-tabs v-model="activeTab" class="setting-tabs">
        <!-- 基本配置标签页 -->
        <el-tab-pane :label="t('setting.tabBasic')" name="basic">
          <BasicSettingsTab
            ref="basicTabRef"
            v-model:form="basicForm"
            :is-field-modified="basicIsFieldModified"
            :loading="loading || !canEditSettings"
          />
        </el-tab-pane>

        <!-- 通知配置标签页 -->
        <el-tab-pane :label="t('setting.tabNotification')" name="notification">
          <NotificationSettingsTab
            v-model:form="notificationForm"
            :is-field-modified="notificationIsFieldModified"
            :loading="loading || !canEditSettings"
          />
        </el-tab-pane>

        <el-tab-pane v-if="canEditSettings" :label="t('setting.indexing.title')" name="indexing">
          <IndexingSettingsTab
            v-if="indexingForm"
            ref="indexingTabRef"
            v-model:form="indexingForm"
            :blog-url="basicForm.blog_url"
            :original="originalIndexingForm"
            :original-blog-url="originalBasicForm.blog_url"
            :loading="loading || saving"
          />
          <el-alert
            v-else-if="!loading"
            type="error"
            :closable="false"
            :title="t('setting.indexing.loadFailed')"
          />
        </el-tab-pane>

        <!-- 上传配置标签页 -->
        <el-tab-pane :label="t('setting.tabUpload')" name="upload">
          <UploadSettingsTab
            v-model:form="uploadForm"
            :panel-enabled="panelEnabled"
            :is-field-modified="uploadIsFieldModified"
            :loading="loading || !canEditSettings"
          />
        </el-tab-pane>

        <!-- AI 配置标签页 -->
        <el-tab-pane :label="t('setting.tabAi')" name="ai">
          <AISettingsTab
            v-model:form="aiForm"
            :is-field-modified="aiIsFieldModified"
            :loading="loading || !canEditSettings"
          />
        </el-tab-pane>

        <!-- OAuth 配置标签页 -->
        <el-tab-pane v-if="canEditSettings" :label="t('setting.tabOauth')" name="oauth">
          <OAuthSettingsTab
            ref="oauthTabRef"
            v-model:form="oauthForm"
            :blog-url="basicForm.blog_url"
            :is-field-modified="oauthIsFieldModified"
            :loading="loading || !canEditSettings"
          />
        </el-tab-pane>

        <el-tab-pane v-if="canEditSettings" :label="t('captcha.title')" name="captcha">
          <CaptchaSettingsTab v-model:form="captchaForm" :loading="loading || !captchaLoaded" />
        </el-tab-pane>

        <el-tab-pane v-if="canEditSettings" :label="t('setting.epay.title')" name="epay">
          <EPaySettingsTab
            v-if="epayForm"
            v-model:form="epayForm"
            :disabled="loading || saving"
            :original="originalEPayForm"
          />
          <el-alert
            v-else-if="!loading"
            type="error"
            :closable="false"
            :title="t('setting.epay.loadFailed')"
          />
        </el-tab-pane>

        <!-- 后台配置标签页 -->
        <el-tab-pane :label="t('setting.tabAdmin')" name="admin">
          <AdminSettingsTab
            ref="adminTabRef"
            v-model:form="adminForm"
            :is-field-modified="adminIsFieldModified"
            :loading="loading || !canEditSettings"
          />
        </el-tab-pane>

        <!-- 导入导出标签页 -->
        <el-tab-pane :label="t('setting.tabImportExport')" name="import-export">
          <ImportExportTab :readonly="!canEditSettings" @import-success="handleImportSuccess" />
        </el-tab-pane>
      </el-tabs>
    </el-card>
  </div>
</template>

<script setup lang="ts">
defineOptions({ name: 'Settings' });

import { computed, ref, onMounted, onBeforeUnmount, watch } from 'vue';
import { useRoute } from 'vue-router';
import { ElMessage } from 'element-plus';
import { getSettingGroup, updateSettingGroup } from '@/api/sysconfig';
import { useTabs } from '@/composables/useTabs';
import { isSuperAdmin } from '@/utils/auth';
import { t } from '@/utils/i18n';
import { setTimezone } from '@/utils/timezone';
import { applyMeta } from '@/utils/meta';
import BasicSettingsTab from './components/BasicSettingsTab.vue';
import NotificationSettingsTab from './components/NotificationSettingsTab.vue';
import IndexingSettingsTab from './components/IndexingSettingsTab.vue';
import EPaySettingsTab from './components/EPaySettingsTab.vue';
import UploadSettingsTab from './components/UploadSettingsTab.vue';
import AISettingsTab from './components/AISettingsTab.vue';
import OAuthSettingsTab from './components/OAuthSettingsTab.vue';
import CaptchaSettingsTab from './components/CaptchaSettingsTab.vue';
import AdminSettingsTab from './components/AdminSettingsTab.vue';
import ImportExportTab from './components/ImportExportTab.vue';
import type {
  AdminForm,
  AIForm,
  BasicForm,
  NotificationForm,
  OAuthForm,
  UploadForm,
} from '@/types/setting';
import type { SettingGroupType } from '@/types/sysconfig';

// 页面状态
const activeTab = ref('basic');
const route = useRoute();
const { setTabDirty } = useTabs();
const loading = ref(false);
const saving = ref(false);
const canEditSettings = computed(() => isSuperAdmin());

// 标签页引用（用于图片上传）
const basicTabRef = ref<InstanceType<typeof BasicSettingsTab>>();
const oauthTabRef = ref<InstanceType<typeof OAuthSettingsTab>>();
const adminTabRef = ref<InstanceType<typeof AdminSettingsTab>>();
const indexingTabRef = ref<InstanceType<typeof IndexingSettingsTab>>();

// 原始配置快照（用于比较修改）
const originalBasicForm = ref<Record<string, string>>({});
const originalNotificationForm = ref<Record<string, string>>({});
const originalUploadForm = ref<Record<string, string | number | boolean>>({});
const originalAiForm = ref<Record<string, string>>({});
const originalOAuthForm = ref<Record<string, string>>({});
const originalAdminForm = ref<Record<string, string>>({});

const indexingForm = ref<Record<string, string>>();
const originalIndexingForm = ref<Record<string, string>>({});
const epayForm = ref<Record<string, string>>();
const originalEPayForm = ref<Record<string, string>>({});

async function loadEPayConfig() {
  if (!canEditSettings.value) return;
  epayForm.value = undefined;
  try {
    const data = await getSettingGroup('epay');
    if (!('enabled' in data)) return;
    epayForm.value = { ...data, merchant_key: '' };
    originalEPayForm.value = { ...epayForm.value };
  } catch (error) {
    ElMessage.error((error as Error).message);
  }
}

async function loadIndexingConfigs() {
  if (!canEditSettings.value) return;
  indexingForm.value = undefined;
  try {
    const data = await getSettingGroup('indexing');
    if ('indexnow.enabled' in data && 'baidu.enabled' in data) {
      indexingForm.value = data;
      originalIndexingForm.value = { ...data };
    }
  } catch (error) {
    ElMessage.error((error as Error).message);
  }
}

const captchaForm = ref<Record<string, string>>({});
const originalCaptchaForm = ref<Record<string, string>>({});
const captchaLoaded = ref(false);

async function loadCaptchaConfigs() {
  if (!canEditSettings.value) return;
  captchaLoaded.value = false;
  try {
    captchaForm.value = await getSettingGroup('captcha');
    originalCaptchaForm.value = { ...captchaForm.value };
    captchaLoaded.value = true;
  } catch (error) {
    ElMessage.error((error as Error).message);
  }
}

// 基本配置表单
const basicForm = ref<BasicForm>({
  author: '',
  author_email: '',
  author_desc: '',
  home_url: '',
  author_avatar: '',
  icp: '',
  police_record: '',
  admin_url: '',
  blog_url: '',
  title: '',
  subtitle: '',
  description: '',
  keywords: '',
  favicon: '',
  established: '',
  custom_head: '',
  custom_body: '',
  emojis: '',
  meting_api: '',
  cravatar_url: '',
  ip_api_url: '',
  cover_maker_api: '',
  worker_proxy: '',
  site_language: 'zh',
  site_timezone: 'Asia/Shanghai',
  comment_require_login: 'true',
  show_visit_stats: 'true',
  allow_email_registration: 'true',
  require_email_verification: 'true',
  allow_oauth_registration: 'true',
  uptime_kuma_url: '',
});

// 通知配置表单
const notificationForm = ref<NotificationForm>({
  email_host: '',
  email_port: '465',
  email_secure: 'ssl',
  email_username: '',
  email_from: '',
  email_password: '',
  feishu_webhook_url: '',
  feishu_secret: '',
  telegram_bot_token: '',
  telegram_chat_id: '',
});

// 上传配置表单
const panelEnabled = ref(false);
const uploadForm = ref<UploadForm>({
  storage_type: 'local',
  max_file_size: 10,
  trash_retention_days: 7,
  path_pattern: '{timestamp}_{random}{ext}',
  access_key: '',
  secret_key: '',
  region: '',
  bucket: '',
  endpoint: '',
  domain: '',
  use_ssl: true,
});

// AI 配置表单
const aiForm = ref<AIForm>({
  base_url: '',
  api_key: '',
  model: '',
  summary_prompt: '',
  ai_summary_prompt: '',
  title_prompt: '',
  mcp_secret: '',
});

// OAuth 配置表单
const oauthDefaults: OAuthForm = {
  admin_providers: 'feishu',
  'feishu.enabled': 'false',
  'feishu.frontend_enabled': 'false',
  'feishu.frontend_hint': '',
  'feishu.app_id': '',
  'feishu.app_secret': '',
  'feishu.tenant_key': '',
  'feishu.redirect_url': '',
  'github.enabled': 'false',
  'github.client_id': '',
  'github.client_secret': '',
  'github.redirect_url': '',
  'gitee.enabled': 'false',
  'gitee.client_id': '',
  'gitee.client_secret': '',
  'gitee.redirect_url': '',
  'google.enabled': 'false',
  'google.client_id': '',
  'google.client_secret': '',
  'google.redirect_url': '',
  'qq.enabled': 'false',
  'qq.client_id': '',
  'qq.client_secret': '',
  'qq.redirect_url': '',
  'microsoft.enabled': 'false',
  'microsoft.client_id': '',
  'microsoft.client_secret': '',
  'microsoft.redirect_url': '',
  'oidc.enabled': 'false',
  'oidc_provider.enabled': 'false',
  'oidc.icon': '',
  'oidc.issuer_url': '',
  'oidc.client_id': '',
  'oidc.client_secret': '',
  'oidc.redirect_url': '',
  'wechat.enabled': 'false',
  'wechat.appid': '',
  'wechat.secret': '',
};
const oauthForm = ref<OAuthForm>({ ...oauthDefaults });

// 后台配置表单
const adminForm = ref<AdminForm>({
  admin_title: '',
  admin_favicon: '',
});

// 通用配置加载函数
const loadConfigs = async (group: SettingGroupType) => {
  const data = await getSettingGroup(group);
  const configs: Record<string, string> = {};

  // 适配新的扁平化数据格式
  Object.entries(data).forEach(([key, value]) => {
    // 将键名中的分组前缀去掉，例如将 'basic.author' 转换为 'author'
    const shortKey = key.replace(`${group}.`, '');
    configs[shortKey] = value;
  });

  return configs;
};

// 加载基本配置
const loadBasicConfigs = async () => {
  try {
    const configs = await loadConfigs('basic');
    const data = {
      author: configs.author || '',
      author_email: configs.author_email || '',
      author_desc: configs.author_desc || '',
      home_url: configs.home_url || '',
      author_avatar: configs.author_avatar || '',
      icp: configs.icp || '',
      police_record: configs.police_record || '',
      admin_url: configs.admin_url || '',
      blog_url: configs.blog_url || '',
      title: configs.title || '',
      subtitle: configs.subtitle || '',
      description: configs.description || '',
      keywords: configs.keywords || '',
      favicon: configs.favicon || '',
      established: configs.established || '',
      custom_head: configs.custom_head || '',
      custom_body: configs.custom_body || '',
      emojis: configs.emojis || '',
      meting_api: configs.meting_api || '',
      cravatar_url: configs.cravatar_url || '',
      ip_api_url: configs.ip_api_url || '',
      cover_maker_api: configs.cover_maker_api || '',
      worker_proxy: configs.worker_proxy || '',
      site_language: configs.site_language || 'zh',
      site_timezone: configs.site_timezone || 'Asia/Shanghai',
      comment_require_login: configs.comment_require_login || 'true',
      show_visit_stats: configs.show_visit_stats || 'true',
      allow_email_registration: configs.allow_email_registration || 'true',
      require_email_verification: configs.require_email_verification || 'true',
      allow_oauth_registration: configs.allow_oauth_registration || 'true',
      uptime_kuma_url: configs.uptime_kuma_url || '',
    };
    Object.assign(basicForm.value, data);
    originalBasicForm.value = { ...data };
  } catch {
    ElMessage.error(t('setting.basicLoadFailed'));
  }
};

// 加载通知配置
const loadNotificationConfigs = async () => {
  try {
    const configs = await loadConfigs('notification');
    const data = {
      email_host: configs.email_host || '',
      email_port: configs.email_port || '465',
      email_secure: configs.email_secure || 'ssl',
      email_username: configs.email_username || '',
      email_from: configs.email_from || '',
      email_password: configs.email_password || '',
      feishu_webhook_url: configs.feishu_webhook_url || '',
      feishu_secret: configs.feishu_secret || '',
      telegram_bot_token: configs.telegram_bot_token || '',
      telegram_chat_id: configs.telegram_chat_id || '',
    };
    Object.assign(notificationForm.value, data);
    originalNotificationForm.value = { ...data };
  } catch {
    ElMessage.error(t('setting.notificationLoadFailed'));
  }
};

// 加载上传配置
const loadUploadConfigs = async () => {
  try {
    const configs = await loadConfigs('upload');
    panelEnabled.value = configs.panel_enabled !== 'false';
    const data = {
      storage_type: configs.storage_type || 'local',
      max_file_size: Number(configs.max_file_size || 10),
      trash_retention_days: Number(configs.trash_retention_days || 7),
      path_pattern: configs.path_pattern || '{timestamp}_{random}{ext}',
      access_key: configs.access_key || '',
      secret_key: configs.secret_key || '',
      region: configs.region || '',
      bucket: configs.bucket || '',
      endpoint: configs.endpoint || '',
      domain: configs.domain || '',
      use_ssl: (configs.use_ssl || 'true') === 'true',
    };
    Object.assign(uploadForm.value, data);
    originalUploadForm.value = { ...data };
  } catch {
    ElMessage.error(t('setting.uploadLoadFailed'));
  }
};

// 加载 AI 配置
const loadAIConfigs = async () => {
  try {
    const configs = await loadConfigs('ai');
    const data = {
      base_url: configs.base_url || '',
      api_key: configs.api_key || '',
      model: configs.model || '',
      summary_prompt: configs.summary_prompt || '',
      ai_summary_prompt: configs.ai_summary_prompt || '',
      title_prompt: configs.title_prompt || '',
      mcp_secret: configs.mcp_secret || '',
    };
    Object.assign(aiForm.value, data);
    originalAiForm.value = { ...data };
  } catch {
    ElMessage.error(t('setting.aiLoadFailed'));
  }
};

// 加载 OAuth 配置
const loadOAuthConfigs = async () => {
  try {
    const configs = await loadConfigs('oauth');
    const data = { ...oauthDefaults };
    for (const key of Object.keys(data) as (keyof OAuthForm)[]) {
      data[key] = configs[key] ?? oauthDefaults[key];
    }
    Object.assign(oauthForm.value, data);
    originalOAuthForm.value = { ...data };
  } catch {
    ElMessage.error(t('setting.oauthLoadFailed'));
  }
};

// 加载后台配置
const loadAdminConfigs = async () => {
  try {
    const configs = await loadConfigs('admin');
    const data = {
      admin_title: configs.admin_title || '',
      admin_favicon: configs.admin_favicon || '',
    };
    Object.assign(adminForm.value, data);
    originalAdminForm.value = { ...data };
  } catch {
    ElMessage.error(t('setting.adminLoadFailed'));
  }
};

// 加载所有配置
const loadAllConfigs = async () => {
  loading.value = true;
  try {
    await Promise.all([
      loadBasicConfigs(),
      loadNotificationConfigs(),
      loadIndexingConfigs(),
      loadEPayConfig(),
      loadUploadConfigs(),
      loadAIConfigs(),
      loadOAuthConfigs(),
      loadCaptchaConfigs(),
      loadAdminConfigs(),
    ]);
  } finally {
    loading.value = false;
  }
};

const makeIsFieldModified = (form: Record<string, unknown>, original: Record<string, unknown>) => {
  return (key: string): boolean => {
    if (loading.value) return false;
    const current = form[key];
    const orig = original[key];
    if (current === orig) return false;
    if (current === undefined && orig === undefined) return false;
    if (current === null && orig === null) return false;
    return JSON.stringify(current) !== JSON.stringify(orig);
  };
};

const basicIsFieldModified = computed(() =>
  makeIsFieldModified(basicForm.value, originalBasicForm.value)
);
const notificationIsFieldModified = computed(() =>
  makeIsFieldModified(notificationForm.value, originalNotificationForm.value)
);
const uploadIsFieldModified = computed(() =>
  makeIsFieldModified(uploadForm.value, originalUploadForm.value)
);
const aiIsFieldModified = computed(() => makeIsFieldModified(aiForm.value, originalAiForm.value));
const oauthIsFieldModified = computed(() =>
  makeIsFieldModified(oauthForm.value, originalOAuthForm.value)
);
const adminIsFieldModified = computed(() =>
  makeIsFieldModified(adminForm.value, originalAdminForm.value)
);

// 统一保存配置
const handleSave = async () => {
  if (!canEditSettings.value) {
    ElMessage.warning(t('setting.superAdminOnly'));
    return;
  }
  const days = uploadForm.value.trash_retention_days;
  if (!Number.isInteger(days) || days < 1 || days > 3650) {
    ElMessage.warning(t('setting.upload.invalidRetention'));
    return;
  }
  const indexingError = indexingTabRef.value?.validationError();
  if (indexingError) {
    activeTab.value = 'indexing';
    ElMessage.warning(indexingError);
    return;
  }
  const oauthError = oauthTabRef.value?.validationError();
  if (oauthError) {
    activeTab.value = 'oauth';
    ElMessage.warning(oauthError);
    return;
  }
  const payment = epayForm.value;
  if (
    payment?.enabled === 'true' &&
    (!payment.gateway || !payment.pid || (!payment.merchant_key && payment.key_set !== 'true'))
  ) {
    activeTab.value = 'epay';
    ElMessage.warning(t('setting.epay.invalid'));
    return;
  }

  saving.value = true;
  try {
    const uploadPromises: Promise<void>[] = [];

    // 收集所有待上传的图片（并行上传）
    const basicUploaders = basicTabRef.value;
    if (basicUploaders) {
      if (basicUploaders.authorAvatarUploaderRef?.getPendingCount()) {
        uploadPromises.push(
          basicUploaders.authorAvatarUploaderRef.uploadPendingFile().then(url => {
            if (url) basicForm.value.author_avatar = url;
          })
        );
      }
      if (basicUploaders.faviconUploaderRef?.getPendingCount()) {
        uploadPromises.push(
          basicUploaders.faviconUploaderRef.uploadPendingFile().then(url => {
            if (url) basicForm.value.favicon = url;
          })
        );
      }
    }

    const iconUploader = oauthTabRef.value?.iconUploaderRef;
    if (iconUploader?.getPendingCount()) {
      uploadPromises.push(
        iconUploader.uploadPendingFile().then(url => {
          if (url) oauthForm.value['oidc.icon'] = url;
        })
      );
    }

    const adminUploader = adminTabRef.value?.faviconUploaderRef;
    if (adminUploader?.getPendingCount()) {
      uploadPromises.push(
        adminUploader.uploadPendingFile().then(url => {
          if (url) adminForm.value.admin_favicon = url;
        })
      );
    }

    // 等待所有上传完成（使用 allSettled 确保即使部分失败也继续）
    if (uploadPromises.length > 0) {
      const results = await Promise.allSettled(uploadPromises);
      const failedUploads = results.filter(r => r.status === 'rejected');
      if (failedUploads.length > 0) {
        saving.value = false;
        ElMessage.error(t('setting.uploadFailedCount', { count: failedUploads.length }));
        return;
      }
    }

    // 基本配置
    const basicPayload: Record<string, string> = {
      author: basicForm.value.author,
      author_email: basicForm.value.author_email,
      author_desc: basicForm.value.author_desc,
      home_url: basicForm.value.home_url,
      author_avatar: basicForm.value.author_avatar,
      icp: basicForm.value.icp,
      police_record: basicForm.value.police_record,
      admin_url: basicForm.value.admin_url,
      blog_url: basicForm.value.blog_url,
      title: basicForm.value.title,
      subtitle: basicForm.value.subtitle,
      description: basicForm.value.description,
      keywords: basicForm.value.keywords,
      favicon: basicForm.value.favicon,
      established: basicForm.value.established,
      custom_head: basicForm.value.custom_head,
      custom_body: basicForm.value.custom_body,
      emojis: basicForm.value.emojis,
      meting_api: basicForm.value.meting_api,
      cravatar_url: basicForm.value.cravatar_url,
      ip_api_url: basicForm.value.ip_api_url,
      cover_maker_api: basicForm.value.cover_maker_api,
      worker_proxy: basicForm.value.worker_proxy,
      site_language: basicForm.value.site_language,
      site_timezone: basicForm.value.site_timezone,
      comment_require_login: basicForm.value.comment_require_login,
      show_visit_stats: basicForm.value.show_visit_stats,
      allow_email_registration: basicForm.value.allow_email_registration,
      require_email_verification: basicForm.value.require_email_verification,
      allow_oauth_registration: basicForm.value.allow_oauth_registration,
      uptime_kuma_url: basicForm.value.uptime_kuma_url.trim(),
    };

    // 通知配置
    const notificationPayload: Record<string, string> = {
      email_host: notificationForm.value.email_host,
      email_port: String(notificationForm.value.email_port),
      email_secure: notificationForm.value.email_secure,
      email_username: notificationForm.value.email_username,
      email_from: notificationForm.value.email_from,
      email_password: notificationForm.value.email_password,
      feishu_webhook_url: notificationForm.value.feishu_webhook_url,
      feishu_secret: notificationForm.value.feishu_secret,
      telegram_bot_token: notificationForm.value.telegram_bot_token,
      telegram_chat_id: notificationForm.value.telegram_chat_id,
    };

    // 上传配置
    const uploadPayload: Record<string, string> = {
      storage_type: uploadForm.value.storage_type,
      max_file_size: String(uploadForm.value.max_file_size),
      trash_retention_days: String(uploadForm.value.trash_retention_days),
      path_pattern: uploadForm.value.path_pattern,
      access_key: uploadForm.value.access_key,
      secret_key: uploadForm.value.secret_key,
      region: uploadForm.value.region,
      bucket: uploadForm.value.bucket,
      endpoint: uploadForm.value.endpoint,
      domain: uploadForm.value.domain,
      use_ssl: uploadForm.value.use_ssl ? 'true' : 'false',
    };

    // AI 配置
    const aiPayload: Record<string, string> = {
      base_url: aiForm.value.base_url,
      api_key: aiForm.value.api_key,
      model: aiForm.value.model,
      summary_prompt: aiForm.value.summary_prompt,
      ai_summary_prompt: aiForm.value.ai_summary_prompt,
      title_prompt: aiForm.value.title_prompt,
    };

    // OAuth 配置
    const oauthPayload = { ...oauthForm.value };

    // 后台配置
    const adminPayload: Record<string, string> = {
      admin_title: adminForm.value.admin_title,
      admin_favicon: adminForm.value.admin_favicon,
    };

    // 只提交变更的分组，单独配置推送时无需重写邮件、登录等凭据。
    const groups: [SettingGroupType, Record<string, string>, Record<string, unknown>][] = [
      ['basic', basicPayload, originalBasicForm.value],
      ['notification', notificationPayload, originalNotificationForm.value],
      ['upload', uploadPayload, originalUploadForm.value],
      ['ai', aiPayload, originalAiForm.value],
      ['oauth', oauthPayload, originalOAuthForm.value],
      ['admin', adminPayload, originalAdminForm.value],
    ];
    if (captchaLoaded.value) {
      groups.push(['captcha', { ...captchaForm.value }, originalCaptchaForm.value]);
    }
    await Promise.all(
      groups
        .filter(([, data, original]) =>
          Object.keys(data).some(key => key in original && data[key] !== String(original[key]))
        )
        .map(([group, data]) => updateSettingGroup(group, data))
    );
    // 服务端按已保存的博客地址校验推送配置。
    if (indexingForm.value && isFormDirty(indexingForm.value, originalIndexingForm.value)) {
      await updateSettingGroup('indexing', { ...indexingForm.value });
      originalIndexingForm.value = { ...indexingForm.value };
    }
    if (payment && isFormDirty(payment, originalEPayForm.value)) {
      const changes = Object.fromEntries(
        Object.entries(payment).filter(
          ([key, value]) => key !== 'key_set' && value !== originalEPayForm.value[key]
        )
      );
      await updateSettingGroup('epay', changes);
      if (payment.merchant_key) payment.key_set = 'true';
      payment.merchant_key = '';
      originalEPayForm.value = { ...payment };
    }

    // 更新原始值快照
    originalBasicForm.value = { ...basicForm.value };
    originalNotificationForm.value = { ...notificationForm.value };
    originalUploadForm.value = { ...uploadForm.value };
    originalAiForm.value = { ...aiForm.value };
    originalOAuthForm.value = { ...oauthForm.value };
    originalCaptchaForm.value = { ...captchaForm.value };
    originalAdminForm.value = { ...adminForm.value };

    const meta = {
      title: adminForm.value.admin_title.trim(),
      favicon: adminForm.value.admin_favicon.trim(),
    };
    applyMeta(meta);

    setTimezone(basicForm.value.site_timezone);
    ElMessage.success(t('setting.saveSuccess'));
  } catch (e) {
    if (e instanceof Error) ElMessage.error(e.message);
    else ElMessage.error(t('setting.saveFailed'));
  } finally {
    saving.value = false;
  }
};

const validTabs = new Set<SettingGroupType | 'import-export'>([
  'basic',
  'notification',
  'indexing',
  'epay',
  'upload',
  'ai',
  'oauth',
  'captcha',
  'admin',
  'import-export',
]);

watch(
  () => route.query.tab,
  tab => {
    if ((tab === 'indexing' || tab === 'oauth' || tab === 'epay') && !canEditSettings.value) return;
    if (typeof tab === 'string' && validTabs.has(tab as SettingGroupType | 'import-export')) {
      activeTab.value = tab;
    }
  },
  { immediate: true }
);

// 导入成功回调
const handleImportSuccess = () => {
  // 可以在这里添加导入成功后的逻辑
};

// 未保存修改检测
const isFormDirty = (form: object, original: object): boolean => {
  const current = form as Record<string, unknown>;
  const snapshot = original as Record<string, unknown>;
  return Object.keys(current).some(
    key => JSON.stringify(current[key]) !== JSON.stringify(snapshot[key])
  );
};

const hasUnsavedChanges = computed(() => {
  if (loading.value) return false;
  return (
    isFormDirty(basicForm.value, originalBasicForm.value) ||
    isFormDirty(notificationForm.value, originalNotificationForm.value) ||
    (indexingForm.value && isFormDirty(indexingForm.value, originalIndexingForm.value)) ||
    (epayForm.value && isFormDirty(epayForm.value, originalEPayForm.value)) ||
    isFormDirty(uploadForm.value, originalUploadForm.value) ||
    isFormDirty(aiForm.value, originalAiForm.value) ||
    isFormDirty(oauthForm.value, originalOAuthForm.value) ||
    isFormDirty(captchaForm.value, originalCaptchaForm.value) ||
    isFormDirty(adminForm.value, originalAdminForm.value)
  );
});

watch(hasUnsavedChanges, dirty => setTabDirty('/settings', dirty));

onBeforeUnmount(() => setTabDirty('/settings', false));

onMounted(() => {
  loadAllConfigs();
});
</script>

<style lang="scss" scoped>
.system-settings {
  height: 100%;

  :deep(.el-card) {
    height: 100%;
    display: flex;
    flex-direction: column;

    .el-card__body {
      flex: 1;
      display: flex;
      flex-direction: column;
      overflow: hidden;
    }
  }
}

.toolbar {
  margin-bottom: 12px;
  display: flex;
  justify-content: space-between;
  align-items: center;

  h2 {
    margin: 0;
    font-size: 20px;
    font-weight: 500;
  }

  .actions {
    display: flex;
    gap: 12px;

    .el-button {
      margin: 0;
    }
  }
}

.setting-tabs {
  flex: 1;
  display: flex;
  flex-direction: column;
  overflow: hidden;

  :deep(.el-tabs__header) {
    margin: 0 0 12px 0;
    flex-shrink: 0;
  }

  :deep(.el-tabs__nav-wrap) {
    justify-content: center;

    &::after {
      display: none;
    }
  }

  :deep(.el-tabs__nav) {
    float: none;
  }

  :deep(.el-tabs__content) {
    flex: 1;
    overflow: hidden;
  }

  :deep(.el-tab-pane) {
    height: 100%;
    overflow-y: auto;
    padding: 0 16px;

    .setting-form {
      max-width: 95%;
      margin: 0 auto;
    }
  }

  :deep(.field-modified) {
    color: var(--el-color-warning);
    font-weight: 600;
  }
}

// 移动端适配
@media (max-width: 768px) {
  .toolbar {
    flex-direction: column;
    align-items: flex-start;
    gap: 12px;

    h2 {
      font-size: 18px;
    }

    .actions {
      width: 100%;

      .el-button {
        flex: 1;
      }
    }
  }

  .setting-tabs {
    :deep(.el-tabs__nav-wrap) {
      justify-content: flex-start;
    }

    :deep(.el-tabs__nav-scroll) {
      overflow-x: auto;
      -webkit-overflow-scrolling: touch;
      scrollbar-width: none;

      &::-webkit-scrollbar {
        display: none;
      }
    }

    :deep(.el-tabs__nav-wrap.is-scrollable) {
      padding: 0;
    }

    :deep(.el-tab-pane) {
      padding: 0 8px;
      overflow-x: auto;
      -webkit-overflow-scrolling: touch;
      scrollbar-width: none;

      &::-webkit-scrollbar {
        display: none;
      }

      .setting-form {
        max-width: none;
        min-width: 800px;
      }
    }
  }

  :deep(.el-form-item__label) {
    width: 120px !important;
    flex-shrink: 0;
  }
}
</style>
