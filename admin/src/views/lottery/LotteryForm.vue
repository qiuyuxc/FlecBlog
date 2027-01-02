<script setup lang="ts">
import { computed, reactive, ref } from 'vue';
import { ElMessage } from 'element-plus';
import { saveLottery, type Lottery } from '@/api/lottery';
import { formatForBackend, parseBackendDate } from '@/utils/date';
import { getTimezone } from '@/utils/timezone';
import { t } from '@/utils/i18n';

const props = defineProps<{ lottery?: Lottery }>();
const emit = defineEmits<{ close: []; saved: [] }>();
const saving = ref(false);
const form = reactive({
  title: props.lottery?.title ?? '',
  prize: props.lottery?.prize ?? '',
  description: props.lottery?.description ?? '',
  winner_count: props.lottery?.winner_count ?? 1,
  draw_at: parseBackendDate(props.lottery?.draw_at),
  is_publish: props.lottery?.is_publish ?? true,
});
const ready = computed(() => !!(form.title.trim() && form.prize.trim() && form.winner_count));

async function save() {
  if (!ready.value || saving.value) return;
  saving.value = true;
  try {
    await saveLottery(
      { ...form, draw_at: formatForBackend(form.draw_at) || null },
      props.lottery?.id
    );
    emit('saved');
  } catch (error) {
    ElMessage.error((error as Error).message);
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <el-dialog
    :model-value="true"
    :title="t(lottery ? 'lottery.edit' : 'lottery.create')"
    width="min(94vw, 560px)"
    :close-on-click-modal="false"
    @close="emit('close')"
  >
    <el-form label-position="top" :disabled="saving" @submit.prevent="save">
      <el-form-item :label="t('lottery.title')" required>
        <el-input v-model.trim="form.title" maxlength="100" />
      </el-form-item>
      <el-form-item :label="t('lottery.prize')" required>
        <el-input v-model.trim="form.prize" maxlength="160" />
      </el-form-item>
      <el-form-item :label="t('lottery.winnerCount')" required>
        <el-input-number v-model="form.winner_count" :min="1" :max="100" :precision="0" />
      </el-form-item>
      <el-form-item :label="t('lottery.description')">
        <el-input
          v-model="form.description"
          type="textarea"
          :rows="4"
          :placeholder="t('lottery.hint')"
          maxlength="4000"
          show-word-limit
        />
      </el-form-item>
      <el-form-item :label="`${t('lottery.drawAt')} (${getTimezone()})`">
        <el-date-picker
          v-model="form.draw_at"
          type="datetime"
          clearable
          :placeholder="t('lottery.manual')"
        />
        <div class="hint">{{ t('lottery.timeHint') }}</div>
      </el-form-item>
      <el-switch
        v-model="form.is_publish"
        :active-text="t('announcement.publish')"
        :inactive-text="t('moment.draft')"
      />
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="emit('close')">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="saving" :disabled="!ready" @click="save">{{
        t('page.save')
      }}</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.hint {
  width: 100%;
  margin-top: 6px;
  color: var(--el-text-color-secondary);
  line-height: 1.6;
  font-size: 13px;
}
</style>
