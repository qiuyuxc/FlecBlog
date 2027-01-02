<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { useClipboard } from '@vueuse/core';
import { ElMessage, ElMessageBox } from 'element-plus';
import CommonList from '@/components/common/CommonList.vue';
import { getPublicSettingGroup } from '@/api/sysconfig';
import {
  deleteLottery,
  drawLottery,
  listEntries,
  listLotteries,
  lotteryBlock,
  type Lottery,
  type LotteryEntry,
} from '@/api/lottery';
import { formatDateTime } from '@/utils/date';
import { t } from '@/utils/i18n';
import LotteryForm from './LotteryForm.vue';

const page = ref(1);
const size = ref(20);
const rows = ref<Lottery[]>([]);
const total = ref(0);
const loading = ref(false);
const changing = ref(false);
const selected = ref<Lottery>();
const editing = ref(false);
const blogUrl = ref('');
const { copy } = useClipboard({ legacy: true });
const entriesVisible = ref(false);
const entries = ref<LotteryEntry[]>([]);
const entryTotal = ref(0);
const entryPage = ref(1);
const entriesLoading = ref(false);
let listRequest = 0;
let entryRequest = 0;

async function load() {
  const current = ++listRequest;
  loading.value = true;
  try {
    const result = await listLotteries(page.value, size.value);
    if (current !== listRequest) return;
    rows.value = result.list;
    total.value = result.total;
  } catch (error) {
    if (current === listRequest) ElMessage.error((error as Error).message);
  } finally {
    if (current === listRequest) loading.value = false;
  }
}

function edit(row?: Lottery) {
  selected.value = row;
  editing.value = true;
}

function saved() {
  editing.value = false;
  if (!selected.value) page.value = 1;
  load();
}

async function showEntries(row: Lottery, targetPage = 1) {
  const current = ++entryRequest;
  selected.value = row;
  entryPage.value = targetPage;
  entriesVisible.value = true;
  entriesLoading.value = true;
  entries.value = [];
  try {
    const result = await listEntries(row.id, targetPage);
    if (current !== entryRequest) return;
    entries.value = result.list;
    entryTotal.value = result.total;
  } catch (error) {
    ElMessage.error((error as Error).message);
  } finally {
    if (current === entryRequest) entriesLoading.value = false;
  }
}

async function draw(row: Lottery) {
  if (changing.value) return;
  changing.value = true;
  try {
    await ElMessageBox.confirm(
      t('lottery.confirmDraw', { title: row.title, count: row.winner_count }),
      t('lottery.draw'),
      { type: 'warning' }
    );
    await drawLottery(row.id);
    await load();
    await showEntries(rows.value.find(item => item.id === row.id) ?? row);
  } catch (error) {
    if (error instanceof Error) ElMessage.error(error.message);
  } finally {
    changing.value = false;
  }
}

async function remove(row: Lottery) {
  if (changing.value) return;
  changing.value = true;
  try {
    await ElMessageBox.confirm(t('lottery.remove', { title: row.title }), t('page.delete'), {
      type: 'warning',
    });
    await deleteLottery(row.id);
    if (rows.value.length === 1 && page.value > 1) page.value--;
    await load();
  } catch (error) {
    if (error instanceof Error) ElMessage.error(error.message);
  } finally {
    changing.value = false;
  }
}

async function copyText(value: string) {
  try {
    await copy(value);
    ElMessage.success(t('file.copied'));
  } catch {
    ElMessage.error(t('file.copyFailed'));
  }
}

onMounted(async () => {
  load();
  const settings = await getPublicSettingGroup('basic').catch(() => null);
  blogUrl.value = settings?.blog_url?.replace(/\/+$/, '') || '';
});
</script>

<template>
  <CommonList
    v-model:page="page"
    v-model:page-size="size"
    :title="t('nav.lotteries')"
    :data="rows"
    :total="total"
    :loading="loading"
    :create-text="t('lottery.create')"
    :show-filter="false"
    @create="edit()"
    @refresh="load"
    @update:page="load"
    @update:page-size="load"
  >
    <el-table-column :label="t('lottery.title')" min-width="200">
      <template #default="{ row }">
        <el-link
          v-if="row.is_publish && blogUrl"
          :href="`${blogUrl}/lotteries/${row.id}`"
          target="_blank"
          rel="noopener noreferrer"
          type="primary"
          >{{ row.title }} <i class="ri-external-link-line"
        /></el-link>
        <span v-else>{{ row.title }}</span>
      </template>
    </el-table-column>
    <el-table-column :label="t('lottery.prize')" min-width="165" show-overflow-tooltip>
      <template #default="{ row }">{{ row.prize }} × {{ row.winner_count }}</template>
    </el-table-column>
    <el-table-column :label="t('lottery.entries')" min-width="112" align="center">
      <template #default="{ row }">
        <el-button link type="primary" @click="showEntries(row)">
          {{ row.entry_count }} <i class="ri-arrow-right-s-line" />
        </el-button>
      </template>
    </el-table-column>
    <el-table-column :label="t('comment.status')" min-width="120" align="center">
      <template #default="{ row }">
        <el-tag v-if="row.drawn_at" type="success">{{ t('lottery.drawn') }}</el-tag>
        <el-tag v-else-if="row.is_publish">{{ t('lottery.open') }}</el-tag>
        <el-tag v-else type="info">{{ t('moment.draft') }}</el-tag>
      </template>
    </el-table-column>
    <el-table-column :label="t('lottery.drawAt')" min-width="180">
      <template #default="{ row }">
        {{
          row.drawn_at || row.draw_at
            ? formatDateTime(row.drawn_at || row.draw_at)
            : t('lottery.manual')
        }}
      </template>
    </el-table-column>
    <el-table-column :label="t('page.actions')" fixed="right" width="180" align="center">
      <template #default="{ row }">
        <el-button v-if="!row.drawn_at" type="primary" link @click="edit(row)">{{
          t('page.edit')
        }}</el-button>
        <el-button v-if="row.drawn_at" type="primary" link @click="showEntries(row)">{{
          t('lottery.results')
        }}</el-button>
        <el-button
          v-else-if="row.is_publish"
          type="success"
          link
          :disabled="changing || !row.entry_count"
          @click="draw(row)"
          >{{ t('lottery.draw') }}</el-button
        >
        <el-dropdown trigger="click" class="more-actions">
          <el-button link :aria-label="t('page.actions')"><i class="ri-more-fill" /></el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item
                v-if="row.is_publish"
                @click="copyText(`${blogUrl}/lotteries/${row.id}`)"
              >
                {{ t('lottery.copyLink') }}
              </el-dropdown-item>
              <el-dropdown-item @click="copyText(lotteryBlock(row.id))">{{
                t('lottery.copyBlock')
              }}</el-dropdown-item>
              <el-dropdown-item divided @click="remove(row)">{{
                t('page.delete')
              }}</el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </template>
    </el-table-column>
  </CommonList>
  <LotteryForm v-if="editing" :lottery="selected" @close="editing = false" @saved="saved" />
  <el-dialog v-model="entriesVisible" :title="selected?.title" width="min(94vw, 640px)">
    <el-table v-loading="entriesLoading" :data="entries" max-height="52vh">
      <el-table-column label="ID" prop="user_id" width="80" />
      <el-table-column :label="t('lottery.member')" min-width="120">
        <template #default="{ row }">{{ row.nickname || '—' }}</template>
      </el-table-column>
      <el-table-column :label="t('lottery.joinedAt')" min-width="160">
        <template #default="{ row }">{{ formatDateTime(row.joined_at) }}</template>
      </el-table-column>
      <el-table-column :label="t('comment.status')" width="115" align="center">
        <template #default="{ row }">
          <el-tag v-if="row.is_winner" type="success">{{ t('lottery.won') }}</el-tag>
          <span v-else>{{ t(selected?.drawn_at ? 'lottery.missed' : 'lottery.joined') }}</span>
        </template>
      </el-table-column>
    </el-table>
    <el-pagination
      v-if="selected && entryTotal > 20"
      :current-page="entryPage"
      :page-size="20"
      :total="entryTotal"
      layout="total, prev, pager, next"
      @current-change="showEntries(selected, $event)"
    />
  </el-dialog>
</template>

<style scoped>
.more-actions {
  margin-left: 10px;
  vertical-align: middle;
}
.el-pagination {
  margin-top: 16px;
}
</style>
