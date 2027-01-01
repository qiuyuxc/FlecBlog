<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import CommonList from '@/components/common/CommonList.vue';
import {
  deleteAnnouncement,
  listAnnouncements,
  saveAnnouncement,
  type Announcement,
  type AnnouncementInput,
} from '@/api/announcement';
import { formatDateTime } from '@/utils/date';
import { t } from '@/utils/i18n';

defineOptions({ name: 'Announcements' });

const rows = ref<Announcement[]>([]);
const total = ref(0);
const page = ref(1);
const size = ref(20);
const loading = ref(false);
const saving = ref(false);
const visible = ref(false);
const editingId = ref<number>();
const form = ref<AnnouncementInput>({ title: '', content: '', is_publish: true });

async function load() {
  loading.value = true;
  try {
    const result = await listAnnouncements(page.value, size.value);
    rows.value = result.list;
    total.value = result.total;
  } catch (error) {
    ElMessage.error((error as Error).message);
  } finally {
    loading.value = false;
  }
}

function edit(row?: Announcement) {
  editingId.value = row?.id;
  form.value = {
    title: row?.title ?? '',
    content: row?.content ?? '',
    is_publish: row?.is_publish ?? true,
  };
  visible.value = true;
}

async function save() {
  if (saving.value || !form.value.content.trim()) return;
  saving.value = true;
  try {
    await saveAnnouncement(form.value, editingId.value);
    visible.value = false;
    page.value = 1;
    await load();
  } catch (error) {
    ElMessage.error((error as Error).message);
  } finally {
    saving.value = false;
  }
}

async function remove(id: number) {
  try {
    await ElMessageBox.confirm(t('announcement.deleteConfirm'), t('page.delete'), {
      type: 'warning',
    });
    await deleteAnnouncement(id);
    if (rows.value.length === 1 && page.value > 1) page.value--;
    await load();
  } catch (error) {
    if (error instanceof Error) ElMessage.error(error.message);
  }
}

onMounted(load);
</script>

<template>
  <CommonList
    v-model:page="page"
    v-model:page-size="size"
    :title="t('nav.announcements')"
    :create-text="t('announcement.create')"
    :data="rows"
    :total="total"
    :loading="loading"
    :show-filter="false"
    @create="edit()"
    @refresh="load"
    @update:page="load"
    @update:page-size="load"
  >
    <el-table-column
      prop="title"
      :label="t('article.title')"
      min-width="155"
      show-overflow-tooltip
    />
    <el-table-column
      prop="content"
      :label="t('moment.contentColumn')"
      min-width="250"
      show-overflow-tooltip
    />
    <el-table-column :label="t('comment.status')" width="115" align="center">
      <template #default="{ row }">
        <el-tag :type="row.is_publish ? 'success' : 'info'">
          {{ row.is_publish ? t('moment.published') : t('moment.draft') }}
        </el-tag>
      </template>
    </el-table-column>
    <el-table-column :label="t('announcement.publishedAt')" width="180" align="center">
      <template #default="{ row }">{{
        row.published_at ? formatDateTime(row.published_at) : '—'
      }}</template>
    </el-table-column>
    <el-table-column :label="t('page.actions')" width="145" align="center" fixed="right">
      <template #default="{ row }">
        <el-button type="primary" link @click="edit(row)">{{ t('page.edit') }}</el-button>
        <el-button type="danger" link @click="remove(row.id)">{{ t('page.delete') }}</el-button>
      </template>
    </el-table-column>
  </CommonList>
  <el-dialog
    v-model="visible"
    :title="editingId ? t('announcement.edit') : t('announcement.create')"
    width="min(92vw, 600px)"
    :close-on-click-modal="false"
  >
    <el-form label-position="top" :disabled="saving">
      <el-form-item :label="t('article.title')">
        <el-input v-model="form.title" maxlength="120" clearable />
      </el-form-item>
      <el-form-item :label="t('moment.contentColumn')" required>
        <el-input
          v-model="form.content"
          type="textarea"
          :rows="8"
          maxlength="20000"
          show-word-limit
          :placeholder="t('announcement.hint')"
        />
      </el-form-item>
      <el-switch
        v-model="form.is_publish"
        :active-text="t('announcement.publish')"
        :inactive-text="t('moment.draft')"
      />
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="visible = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :disabled="!form.content.trim()" :loading="saving" @click="save">
        {{ t('page.save') }}
      </el-button>
    </template>
  </el-dialog>
</template>
