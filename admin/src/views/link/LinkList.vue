<script setup lang="ts">
import { ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { ElMessage, ElMessageBox } from 'element-plus';
import { useClipboard, useDocumentVisibility } from '@vueuse/core';
import CommonList from '@/components/common/CommonList.vue';
import {
  deleteLink,
  listLinks,
  saveLink,
  setLinkEnabled,
  type LinkInput,
  type LinkRow,
} from '@/api/link';
import { getPublicSettingGroup } from '@/api/sysconfig';
import { t } from '@/utils/i18n';

defineOptions({ name: 'Links' });

const page = ref(1);
const size = ref(20);
const total = ref(0);
const rows = ref<LinkRow[]>([]);
const loading = ref(false);
const saving = ref(false);
const blogUrl = ref('');
const visible = ref(false);
const editingId = ref<number>();
const emptyForm = (): LinkInput => ({ title: '', path: '', target_url: '', enabled: true });
const form = ref(emptyForm());
const { copy } = useClipboard({ legacy: true });
const route = useRoute();
const visibility = useDocumentVisibility();
let requestId = 0;

async function load() {
  const id = ++requestId;
  loading.value = true;
  try {
    const result = await listLinks(page.value, size.value);
    if (id !== requestId) return;
    total.value = result.total;
    rows.value = result.list;
  } catch (error) {
    ElMessage.error((error as Error).message);
  } finally {
    if (id === requestId) loading.value = false;
  }
}

function edit(row?: LinkRow) {
  editingId.value = row?.id;
  const { title, path, target_url, enabled } = row ?? emptyForm();
  form.value = { title, path, target_url, enabled };
  visible.value = true;
}

async function update(change: () => Promise<unknown>) {
  saving.value = true;
  try {
    await change();
    await load();
  } catch (error) {
    if (error instanceof Error) ElMessage.error(error.message);
  } finally {
    saving.value = false;
  }
}

function save() {
  if (saving.value || !form.value.path || !form.value.target_url) return;
  update(async () => {
    await saveLink(form.value, editingId.value);
    visible.value = false;
    if (!editingId.value) page.value = 1;
  });
}

function remove(row: LinkRow) {
  update(async () => {
    await ElMessageBox.confirm(t('link.confirmDelete', { path: row.path }), t('page.delete'), {
      type: 'warning',
    });
    await deleteLink(row.id);
    if (rows.value.length === 1 && page.value > 1) page.value--;
  });
}

async function copyLink(path: string) {
  try {
    await copy(blogUrl.value + path);
    ElMessage.success(t('file.copied'));
  } catch {
    ElMessage.error(t('file.copyFailed'));
  }
}

// 从其他后台页或新打开的链接返回时，更新跳转次数。
watch(
  [() => route.name, visibility],
  async ([name, state]) => {
    if (name !== 'Links' || state !== 'visible' || visible.value || saving.value) return;
    load();
    const settings = await getPublicSettingGroup('basic').catch(() => null);
    if (settings) blogUrl.value = settings.blog_url?.replace(/\/+$/, '') || '';
  },
  { immediate: true }
);
</script>

<template>
  <CommonList
    v-model:page="page"
    v-model:page-size="size"
    :total="total"
    :loading="loading"
    :title="t('nav.links')"
    :data="rows"
    :show-filter="false"
    :create-text="t('link.create')"
    @create="edit()"
    @refresh="load"
    @update:page="load"
    @update:page-size="load"
  >
    <el-table-column prop="path" :label="t('page.path')" min-width="185" show-overflow-tooltip>
      <template #default="{ row }">
        <el-link
          v-if="row.enabled && blogUrl"
          type="primary"
          :href="blogUrl + row.path"
          target="_blank"
          rel="noopener noreferrer"
          >{{ row.path }}</el-link
        >
        <span v-else>{{ row.path }}</span>
        <div v-if="row.title" class="link-name">{{ row.title }}</div>
      </template>
    </el-table-column>
    <el-table-column prop="redirect_count" :label="t('link.count')" width="110" align="center" />
    <el-table-column
      prop="target_url"
      :label="t('link.target')"
      min-width="220"
      show-overflow-tooltip
    />
    <el-table-column :label="t('page.enabled')" width="90" align="center">
      <template #default="{ row }">
        <el-switch
          :model-value="row.enabled"
          :disabled="saving"
          @change="update(() => setLinkEnabled(row.id, !row.enabled))"
        />
      </template>
    </el-table-column>
    <el-table-column :label="t('page.actions')" width="185" align="center">
      <template #default="{ row }">
        <el-button link type="primary" :disabled="!blogUrl" @click="copyLink(row.path)">
          {{ t('file.copyLink') }}
        </el-button>
        <el-button link type="primary" :disabled="saving" @click="edit(row)">{{
          t('page.edit')
        }}</el-button>
        <el-button link type="danger" :disabled="saving" @click="remove(row)">{{
          t('page.delete')
        }}</el-button>
      </template>
    </el-table-column>
  </CommonList>

  <el-dialog
    v-model="visible"
    :title="editingId ? t('link.edit') : t('link.create')"
    width="min(92vw, 540px)"
    :close-on-click-modal="false"
    :close-on-press-escape="!saving"
    :show-close="!saving"
  >
    <el-form label-position="top" :disabled="saving" @submit.prevent="save">
      <el-form-item :label="t('link.name')">
        <el-input v-model.trim="form.title" maxlength="120" />
      </el-form-item>
      <el-form-item :label="t('page.path')" required>
        <el-input v-model.trim="form.path" maxlength="240" placeholder="/promo" />
        <div v-if="blogUrl && form.path" class="preview">
          {{ blogUrl }}/{{ form.path.replace(/^\/+|\/+$/g, '') }}
        </div>
      </el-form-item>
      <el-form-item :label="t('link.target')" required>
        <el-input
          v-model.trim="form.target_url"
          maxlength="4096"
          :placeholder="t('link.placeholder')"
        />
      </el-form-item>
      <el-switch v-model="form.enabled" :active-text="t('page.enabled')" />
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="visible = false">{{ t('common.cancel') }}</el-button>
      <el-button
        type="primary"
        :loading="saving"
        :disabled="!form.path || !form.target_url"
        @click="save"
      >
        {{ t('page.save') }}
      </el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.link-name,
.preview {
  color: var(--el-text-color-secondary);
  font-size: 12px;
}
.preview {
  margin-top: 4px;
  line-height: 1.5;
  overflow-wrap: anywhere;
}
</style>
