<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import CommonList from '@/components/common/CommonList.vue';
import { deleteMedal, listMedals, saveMedal, type Medal } from '@/api/medal';
import { t } from '@/utils/i18n';

const units = [
  { label: 'medal.days', value: 1440 },
  { label: 'medal.hours', value: 60 },
  { label: 'medal.minutes', value: 1 },
];
const medals = ref<Medal[]>([]);
const loading = ref(false);
const saving = ref(false);
const visible = ref(false);
const editingId = ref<number>();
const form = ref({ name: '', icon: '', duration: 0, unit: 1, is_enabled: true });
const minutes = computed(() => form.value.duration * form.value.unit);
const duplicate = computed(() =>
  medals.value.some(m => m.id !== editingId.value && m.minutes === minutes.value)
);

function unitFor(value: number) {
  return units.find(unit => value > 0 && value % unit.value === 0) ?? units[2]!;
}

function threshold(value: number) {
  if (!value) return t('medal.registered');
  const unit = unitFor(value);
  return `${value / unit.value} ${t(unit.label)}`;
}

async function load() {
  if (loading.value) return;
  loading.value = true;
  try {
    medals.value = await listMedals();
  } catch (error) {
    ElMessage.error((error as Error).message);
  } finally {
    loading.value = false;
  }
}

function edit(row?: Medal) {
  const value = row?.minutes ?? 1440;
  const unit = unitFor(value).value;
  editingId.value = row?.id;
  form.value = {
    name: row?.name ?? '',
    icon: row?.icon ?? '🏅',
    duration: value / unit,
    unit,
    is_enabled: row?.is_enabled ?? true,
  };
  visible.value = true;
}

async function save() {
  if (saving.value || duplicate.value || !Number.isInteger(minutes.value)) return;
  const { name, icon, is_enabled } = form.value;
  if (!name.trim() || !icon.trim()) return;
  saving.value = true;
  try {
    await saveMedal({ name, icon, minutes: minutes.value, is_enabled }, editingId.value);
    visible.value = false;
    await load();
  } catch (error) {
    ElMessage.error((error as Error).message);
  } finally {
    saving.value = false;
  }
}

async function remove(row: Medal) {
  try {
    await ElMessageBox.confirm(t('medal.remove', { name: row.name }), t('page.delete'), {
      type: 'warning',
    });
    await deleteMedal(row.id);
    await load();
  } catch (error) {
    if (error instanceof Error) ElMessage.error(error.message);
  }
}

onMounted(load);
</script>

<template>
  <CommonList
    :title="t('nav.medals')"
    :data="medals"
    :loading="loading"
    :create-text="t('medal.create')"
    :show-filter="false"
    :show-pagination="false"
    @refresh="load"
    @create="edit()"
  >
    <template #extra>
      <p class="medal-hint">{{ t('medal.hint') }}</p>
    </template>
    <el-table-column :label="t('medal.name')" min-width="175">
      <template #default="{ row }">
        <span class="symbol">{{ row.icon }}</span
        >{{ row.name }}
      </template>
    </el-table-column>
    <el-table-column :label="t('medal.threshold')" min-width="155">
      <template #default="{ row }">{{ threshold(row.minutes) }}</template>
    </el-table-column>
    <el-table-column :label="t('comment.status')" min-width="115" align="center">
      <template #default="{ row }">
        <el-tag :type="row.is_enabled ? 'success' : 'info'">
          {{ t(row.is_enabled ? 'medal.enabled' : 'medal.disabled') }}
        </el-tag>
      </template>
    </el-table-column>
    <el-table-column :label="t('page.actions')" width="155" align="center" fixed="right">
      <template #default="{ row }">
        <el-button link type="primary" @click="edit(row)">{{ t('page.edit') }}</el-button>
        <el-button link type="danger" @click="remove(row)">{{ t('page.delete') }}</el-button>
      </template>
    </el-table-column>
  </CommonList>
  <el-dialog
    v-model="visible"
    :title="t(editingId ? 'medal.edit' : 'medal.create')"
    width="min(92vw, 460px)"
    :close-on-click-modal="false"
  >
    <el-form :disabled="saving" label-position="top" @submit.prevent="save">
      <el-form-item :label="t('medal.name')" required>
        <el-input v-model.trim="form.name" maxlength="24" show-word-limit />
      </el-form-item>
      <el-form-item :label="t('medal.icon')" required>
        <el-input v-model.trim="form.icon" maxlength="12" />
      </el-form-item>
      <el-form-item
        :label="t('medal.threshold')"
        :error="duplicate ? t('medal.duplicate') : ''"
        required
      >
        <el-input-number
          v-model="form.duration"
          :min="0"
          :max="52560000 / form.unit"
          :precision="0"
        />
        <el-select v-model="form.unit" class="unit" :aria-label="t('medal.threshold')">
          <el-option
            v-for="unit in units"
            :key="unit.value"
            :label="t(unit.label)"
            :value="unit.value"
          />
        </el-select>
        <div class="form-hint">{{ t('medal.zero') }}</div>
      </el-form-item>
      <el-switch v-model="form.is_enabled" :active-text="t('medal.enabled')" />
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="visible = false">{{ t('common.cancel') }}</el-button>
      <el-button
        type="primary"
        :loading="saving"
        :disabled="duplicate || !form.name || !form.icon || !Number.isInteger(minutes)"
        @click="save"
        >{{ t('page.save') }}</el-button
      >
    </template>
  </el-dialog>
</template>

<style scoped>
.symbol {
  margin-right: 10px;
  font-size: 20px;
  vertical-align: middle;
}
.medal-hint,
.form-hint {
  color: var(--el-text-color-secondary);
  font-size: 13px;
  line-height: 1.6;
}
.medal-hint {
  margin: 0 0 16px;
}
.form-hint {
  margin-top: 5px;
  width: 100%;
}
.unit {
  width: 108px;
  margin-left: 8px;
}
</style>
