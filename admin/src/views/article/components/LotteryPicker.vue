<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { ElMessage } from 'element-plus';
import { listLotteries, lotteryBlock, type Lottery } from '@/api/lottery';
import { t } from '@/utils/i18n';

const emit = defineEmits<{ insert: [block: string]; close: [] }>();
const rows = ref<Lottery[]>([]);
const loading = ref(false);
const selected = ref<number>();
let requestId = 0;

async function search(keyword = '') {
  const current = ++requestId;
  loading.value = true;
  try {
    const result = await listLotteries(1, 50, { keyword, published_only: true });
    if (current === requestId) rows.value = result.list;
  } catch (error) {
    ElMessage.error((error as Error).message);
  } finally {
    if (current === requestId) loading.value = false;
  }
}

function insert() {
  if (!selected.value) return;
  emit('insert', lotteryBlock(selected.value));
  emit('close');
}

onMounted(() => search());
</script>

<template>
  <el-dialog
    :model-value="true"
    :title="t('lottery.insert')"
    width="min(92vw, 440px)"
    append-to-body
    @close="emit('close')"
  >
    <el-select
      v-model="selected"
      filterable
      remote
      :remote-method="search"
      :loading="loading"
      :placeholder="t('lottery.pick')"
    >
      <el-option
        v-for="row in rows"
        :key="row.id"
        :value="row.id"
        :label="`#${row.id} · ${row.title}`"
      >
        #{{ row.id }} · {{ row.title }} · {{ t(row.drawn_at ? 'lottery.drawn' : 'lottery.open') }}
      </el-option>
    </el-select>
    <template #footer>
      <RouterLink to="/lotteries" target="_blank" class="manage"
        >{{ t('nav.lotteries') }} ↗</RouterLink
      >
      <el-button @click="emit('close')">{{ t('common.cancel') }}</el-button>
      <el-button :disabled="!selected" type="primary" @click="insert">{{
        t('editor.common.insert')
      }}</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.manage {
  float: left;
  color: var(--el-color-primary);
  line-height: 32px;
}
</style>
