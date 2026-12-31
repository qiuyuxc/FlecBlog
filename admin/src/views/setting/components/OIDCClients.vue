<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import { t } from '@/utils/i18n';
import request from '@/utils/request';

interface Client {
  client_id: string;
  name: string;
  redirect_uri: string;
  is_public: boolean;
}
interface Credentials {
  client_id: string;
  client_secret?: string;
}

const endpoint = '/admin/oidc/clients';
const clients = ref<Client[]>([]);
const show = ref(false);
const saving = ref(false);
const editing = ref<Client>();
const name = ref('');
const redirect = ref('');
const isPublic = ref(false);
const credentials = ref<Credentials>();
const dialogTitle = computed(() => {
  if (!editing.value) return t('oidc.create');
  return credentials.value ? t('oidc.rotate') : t('oidc.edit');
});

async function load() {
  try {
    clients.value = await request.get(endpoint);
  } catch (error) {
    ElMessage.error((error as Error).message);
  }
}

function openForm(client?: Client) {
  editing.value = client;
  name.value = client?.name ?? '';
  redirect.value = client?.redirect_uri ?? '';
  isPublic.value = client?.is_public ?? false;
  show.value = true;
}

async function save() {
  if (saving.value || !name.value || !redirect.value) return;
  saving.value = true;
  try {
    const data = { name: name.value, redirect_uri: redirect.value };
    if (editing.value) {
      await request.put(`${endpoint}/${editing.value.client_id}`, data);
      show.value = false;
      ElMessage.success(t('setting.saveSuccess'));
    } else {
      credentials.value = await request.post(endpoint, { ...data, is_public: isPublic.value });
    }
    await load();
  } catch (error) {
    ElMessage.error((error as Error).message);
  } finally {
    saving.value = false;
  }
}

async function rotate(client: Client) {
  try {
    await ElMessageBox.confirm(t('oidc.rotateConfirm', { name: client.name }), t('oidc.rotate'), {
      type: 'warning',
      confirmButtonText: t('oidc.rotate'),
    });
    saving.value = true;
    credentials.value = await request.post(`${endpoint}/${client.client_id}/rotate-secret`);
    editing.value = client;
    show.value = true;
  } catch (error) {
    if (error instanceof Error) ElMessage.error(error.message);
  } finally {
    saving.value = false;
  }
}

async function revoke(client: Client) {
  try {
    await ElMessageBox.confirm(t('oidc.revokeConfirm', { name: client.name }), t('oidc.revoke'), {
      type: 'warning',
    });
    await request.delete(`${endpoint}/${client.client_id}`);
    await load();
  } catch (error) {
    if (error instanceof Error) ElMessage.error(error.message);
  }
}

onMounted(load);
</script>

<template>
  <el-form-item :label="t('oidc.clients')">
    <el-button type="primary" plain :disabled="saving" @click="openForm()">{{
      t('oidc.create')
    }}</el-button>
    <el-table :data="clients" style="margin-top: 12px" border>
      <el-table-column :label="t('oidc.name')" min-width="140">
        <template #default="{ row }">
          {{ row.name }} <el-tag v-if="row.is_public" size="small">PKCE</el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="client_id" label="Client ID" min-width="210" />
      <el-table-column prop="redirect_uri" :label="t('oidc.redirect')" min-width="200" />
      <el-table-column :label="t('page.actions')" width="224" align="center" fixed="right">
        <template #default="{ row }">
          <el-button type="primary" link :disabled="saving" @click="openForm(row)">{{
            t('page.edit')
          }}</el-button>
          <el-button
            v-if="!row.is_public"
            type="warning"
            link
            :disabled="saving"
            @click="rotate(row)"
            >{{ t('oidc.rotate') }}</el-button
          >
          <el-button type="danger" link :disabled="saving" @click="revoke(row)">{{
            t('oidc.revoke')
          }}</el-button>
        </template>
      </el-table-column>
    </el-table>
  </el-form-item>
  <el-dialog
    v-model="show"
    append-to-body
    width="min(92vw, 570px)"
    :title="dialogTitle"
    :close-on-click-modal="false"
    :show-close="!saving"
    :close-on-press-escape="!saving"
    destroy-on-close
    @closed="credentials = undefined"
  >
    <el-form label-position="top" @submit.prevent>
      <template v-if="credentials">
        <el-alert
          v-if="credentials.client_secret"
          :title="t('oidc.secretOnce')"
          type="warning"
          :closable="false"
        />
        <el-form-item label="Client ID"
          ><el-input :model-value="credentials.client_id" readonly
        /></el-form-item>
        <el-form-item v-if="credentials.client_secret" label="Client Secret"
          ><el-input :model-value="credentials.client_secret" readonly
        /></el-form-item>
      </template>
      <template v-else>
        <el-form-item v-if="editing" label="Client ID">
          <el-input :model-value="editing.client_id" readonly />
        </el-form-item>
        <el-form-item :label="t('oidc.name')" required
          ><el-input v-model.trim="name" maxlength="100"
        /></el-form-item>
        <el-form-item :label="t('oidc.redirect')" required
          ><el-input
            v-model.trim="redirect"
            maxlength="2048"
            placeholder="https://app.example.com/callback"
        /></el-form-item>
        <el-checkbox v-if="!editing" v-model="isPublic">{{ t('oidc.browserApp') }}</el-checkbox>
        <el-alert
          v-else-if="redirect !== editing.redirect_uri"
          :title="t('oidc.redirectChange')"
          type="warning"
          :closable="false"
        />
      </template>
    </el-form>
    <template #footer>
      <el-button v-if="credentials" type="primary" @click="show = false">{{
        t('common.confirm')
      }}</el-button>
      <el-button
        v-else
        type="primary"
        :loading="saving"
        :disabled="!name || !redirect"
        @click="save"
        >{{ editing ? t('page.save') : t('oidc.create') }}</el-button
      >
    </template>
  </el-dialog>
</template>
