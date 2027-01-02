<script setup lang="ts">
import { t } from '@/utils/i18n';

const props = defineProps<{ disabled: boolean; original: Record<string, string> }>();
const form = defineModel<Record<string, string>>('form', { required: true });
const changed = (key: string) => form.value[key] !== props.original[key];
</script>

<template>
  <el-form class="epay-form" label-position="top" :disabled="disabled" @submit.prevent>
    <el-form-item>
      <template #label>
        <span :class="{ 'field-modified': changed('enabled') }">{{
          t('setting.epay.enabled')
        }}</span>
      </template>
      <el-switch
        v-model="form.enabled"
        active-value="true"
        inactive-value="false"
        :aria-label="t('setting.epay.enabled')"
      />
      <span class="hint">{{ t('setting.epay.hint') }}</span>
    </el-form-item>
    <p v-if="!disabled" class="hint receipts">
      {{ t('order.hint') }}
      <RouterLink to="/orders">{{ t('nav.orders') }} <i class="ri-arrow-right-line" /></RouterLink>
    </p>
    <template v-if="form.enabled === 'true'">
      <el-form-item required>
        <template #label>
          <span :class="{ 'field-modified': changed('gateway') }">{{
            t('setting.epay.gateway')
          }}</span>
        </template>
        <el-input v-model.trim="form.gateway" placeholder="https://pay.example.com/submit.php" />
      </el-form-item>
      <el-form-item required>
        <template #label>
          <span :class="{ 'field-modified': changed('pid') }">{{ t('setting.epay.pid') }}</span>
        </template>
        <el-input v-model.trim="form.pid" placeholder="PID" maxlength="64" />
      </el-form-item>
      <el-form-item :required="form.key_set !== 'true'">
        <template #label>
          <span :class="{ 'field-modified': changed('merchant_key') }">{{
            t('setting.epay.key')
          }}</span>
        </template>
        <el-input
          v-model.trim="form.merchant_key"
          type="password"
          autocomplete="new-password"
          show-password
          :placeholder="form.key_set === 'true' ? t('setting.epay.keepKey') : 'KEY'"
        />
      </el-form-item>
      <el-form-item>
        <template #label>
          <span :class="{ 'field-modified': changed('pay_type') }">{{
            t('setting.epay.channel')
          }}</span>
        </template>
        <el-select v-model="form.pay_type" :placeholder="t('setting.epay.cashier')">
          <el-option
            v-for="type in ['', 'alipay', 'wxpay', 'qqpay']"
            :key="type"
            :label="t(`setting.epay.${type || 'cashier'}`)"
            :value="type"
          />
        </el-select>
      </el-form-item>
    </template>
  </el-form>
</template>

<style scoped>
.epay-form {
  max-width: 95%;
  margin: 0 auto;
}

.epay-form :deep(.el-form-item__content) {
  gap: 6px 12px;
}

.hint {
  flex: 1;
  color: var(--el-text-color-secondary);
  font-size: 13px;
  line-height: 1.6;
}

.receipts {
  margin: 0 0 18px;
}

.receipts a {
  color: var(--el-color-primary);
  white-space: nowrap;
}
</style>
