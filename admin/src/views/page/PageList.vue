<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import CommonList from '@/components/common/CommonList.vue';
import {
  deletePage,
  getPage,
  listPages,
  savePage,
  setPageEnabled,
  type PageInput,
  type PageRow,
} from '@/api/page';
import { getPublicSettingGroup } from '@/api/sysconfig';
import { formatDateTime } from '@/utils/date';
import { t } from '@/utils/i18n';

defineOptions({ name: 'Pages' });

const page = ref(1);
const size = ref(20);
const total = ref(0);
const rows = ref<PageRow[]>([]);
const loading = ref(false);
const saving = ref(false);
const blogUrl = ref('');
const visible = ref(false);
const editingId = ref<number>();
const emptyForm = (): PageInput => ({ title: '', path: '', html: '', enabled: false });
const form = ref(emptyForm());
const file = ref<HTMLInputElement>();

async function load() {
  loading.value = true;
  try {
    const result = await listPages(page.value, size.value);
    total.value = result.total;
    rows.value = result.list;
  } catch (error) {
    ElMessage.error((error as Error).message);
  } finally {
    loading.value = false;
  }
}

async function edit(id?: number) {
  try {
    const { title, path, html, enabled } = id ? await getPage(id) : emptyForm();
    form.value = { title, path, html, enabled };
    editingId.value = id;
    visible.value = true;
  } catch (error) {
    ElMessage.error((error as Error).message);
  }
}

async function importHTML() {
  const source = file.value?.files?.[0];
  if (!source) return;
  try {
    form.value.html = await source.text();
    if (!form.value.title) form.value.title = source.name.replace(/\.html?$/i, '');
  } catch (error) {
    ElMessage.error((error as Error).message);
  } finally {
    if (file.value) file.value.value = '';
  }
}

async function save() {
  saving.value = true;
  try {
    await savePage(form.value, editingId.value);
    visible.value = false;
    if (!editingId.value) page.value = 1;
    await load();
  } catch (error) {
    ElMessage.error((error as Error).message);
  } finally {
    saving.value = false;
  }
}

async function toggle(row: PageRow) {
  saving.value = true;
  try {
    await setPageEnabled(row.id, !row.enabled);
    await load();
  } catch (error) {
    ElMessage.error((error as Error).message);
  } finally {
    saving.value = false;
  }
}

async function remove(row: PageRow) {
  try {
    await ElMessageBox.confirm(t('page.confirmDelete', { title: row.title }), t('page.delete'), {
      type: 'warning',
    });
    await deletePage(row.id);
    if (rows.value.length === 1 && page.value > 1) page.value--;
    await load();
  } catch (error) {
    if (error instanceof Error) ElMessage.error(error.message);
  }
}

onMounted(() => {
  load();
  getPublicSettingGroup('basic')
    .then(settings => {
      blogUrl.value = settings.blog_url?.replace(/\/+$/, '') || '';
    })
    .catch(() => {});
});
</script>

<template>
  <CommonList
    v-model:page="page"
    v-model:page-size="size"
    :total="total"
    :loading="loading"
    :title="t('nav.pages')"
    :data="rows"
    :show-filter="false"
    @create="edit()"
    @refresh="load"
    @update:page="load"
    @update:page-size="load"
  >
    <el-table-column prop="title" :label="t('page.title')" min-width="160" show-overflow-tooltip />
    <el-table-column prop="path" :label="t('page.path')" min-width="180" show-overflow-tooltip>
      <template #default="{ row }">
        <el-link
          v-if="row.enabled && blogUrl"
          type="primary"
          :href="blogUrl + row.path"
          target="_blank"
          rel="noopener"
          >{{ row.path }}</el-link
        >
        <span v-else>{{ row.path }}</span>
      </template>
    </el-table-column>
    <el-table-column prop="visitors" :label="t('page.visitors')" width="110" align="center" />
    <el-table-column :label="t('page.enabled')" width="105" align="center">
      <template #default="{ row }">
        <el-switch :model-value="row.enabled" :disabled="saving" @change="toggle(row)" />
      </template>
    </el-table-column>
    <el-table-column :label="t('page.updated')" width="180">
      <template #default="{ row }">{{ formatDateTime(row.updated_at) }}</template>
    </el-table-column>
    <el-table-column :label="t('page.actions')" width="140" align="center" fixed="right">
      <template #default="{ row }">
        <el-button link type="primary" @click="edit(row.id)">{{ t('page.edit') }}</el-button>
        <el-button link type="danger" @click="remove(row)">{{ t('page.delete') }}</el-button>
      </template>
    </el-table-column>
  </CommonList>
  <el-dialog
    v-model="visible"
    :title="editingId ? t('page.edit') : t('page.create')"
    width="min(92vw, 820px)"
    :close-on-click-modal="false"
  >
    <el-form label-position="top" :disabled="saving">
      <el-form-item :label="t('page.title')" required
        ><el-input v-model.trim="form.title" maxlength="120"
      /></el-form-item>
      <el-form-item :label="t('page.path')" required
        ><el-input v-model.trim="form.path" maxlength="240" placeholder="/events/lottery"
      /></el-form-item>
      <el-form-item required>
        <template #label>
          HTML
          <el-button link type="primary" @click="file?.click()">{{ t('page.import') }}</el-button>
          <input ref="file" hidden type="file" accept=".html,.htm,text/html" @change="importHTML" />
        </template>
        <el-input v-model="form.html" type="textarea" :rows="14" spellcheck="false" />
      </el-form-item>
      <el-switch v-model="form.enabled" :active-text="t('page.enabled')" />
    </el-form>
    <template #footer>
      <el-button @click="visible = false">{{ t('common.cancel') }}</el-button>
      <el-button
        type="primary"
        :loading="saving"
        :disabled="!form.title || !form.path || !form.html.trim()"
        @click="save"
        >{{ t('page.save') }}</el-button
      >
    </template>
  </el-dialog>
</template>

<style scoped>
:deep(textarea) {
  font-family: monospace;
}
</style>
