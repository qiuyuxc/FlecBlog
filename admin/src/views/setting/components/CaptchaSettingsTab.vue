<script setup lang="ts">
import { t } from '@/utils/i18n';

defineProps<{ loading: boolean }>();
const form = defineModel<Record<string, string>>('form', { required: true });
const fields: Record<
  string,
  { key: string; label: string; secret?: boolean; placeholder?: string }[]
> = {
  aliyun: [
    { key: 'aliyun.prefix', label: t('captcha.prefix') },
    { key: 'aliyun.scene_id', label: 'Scene ID' },
    { key: 'aliyun.access_key_id', label: 'AccessKey ID' },
    { key: 'aliyun.access_key_secret', label: 'AccessKey Secret', secret: true },
  ],
  cap: [
    {
      key: 'cap.endpoint',
      label: t('captcha.endpoint'),
      placeholder: 'https://cap.example.com/<site-key>/',
    },
    { key: 'cap.secret', label: 'Secret Key', secret: true },
  ],
  geetest: [
    { key: 'geetest.captcha_id', label: 'Captcha ID' },
    { key: 'geetest.captcha_key', label: 'Captcha Key', secret: true },
  ],
};
</script>

<template>
  <el-form :model="form" :disabled="loading" class="setting-form" label-width="160px">
    <el-divider content-position="left">{{ t('captcha.title') }}</el-divider>
    <el-form-item :label="t('captcha.provider')">
      <el-select v-model="form.provider" style="max-width: 300px">
        <el-option value="off" :label="t('captcha.off')" />
        <el-option value="aliyun" :label="t('captcha.aliyun')" />
        <el-option value="cap" label="Cap" />
        <el-option value="geetest" :label="t('captcha.geetest')" />
      </el-select>
      <div class="hint">{{ t('captcha.hint') }}</div>
    </el-form-item>
    <el-form-item v-if="form.provider === 'aliyun'" :label="t('captcha.region')">
      <el-select v-model="form['aliyun.region']" style="max-width: 300px">
        <el-option value="cn" label="cn-shanghai" />
        <el-option value="sgp" label="ap-southeast-1" />
      </el-select>
    </el-form-item>
    <el-form-item
      v-for="field in fields[form.provider || 'off']"
      :key="field.key"
      :label="field.label"
      required
    >
      <el-input
        v-model.trim="form[field.key]"
        :type="field.secret ? 'password' : 'text'"
        :show-password="field.secret"
        :placeholder="field.placeholder"
        autocomplete="off"
      />
    </el-form-item>
    <el-form-item v-if="form.provider === 'cap'" :label="t('captcha.widgetUrl')">
      <el-input
        v-model.trim="form['cap.widget_url']"
        type="url"
        placeholder="https://cdn.example.com/npm/cap-widget@0.1.71"
        autocomplete="off"
        clearable
      />
      <div class="hint">{{ t('captcha.widgetUrlHint') }}</div>
    </el-form-item>
  </el-form>
</template>

<style scoped>
.hint {
  width: 100%;
  color: var(--el-text-color-secondary);
  font-size: 13px;
}
</style>
