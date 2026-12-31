<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import { t } from '@/utils/i18n';
import request from '@/utils/request';

interface Client {
  client_id: string;
  name: string;
  redirect_uri: string;
}
interface Credentials {
  client_id: string;
  client_secret: string;
}

const endpoint = '/admin/oidc/clients';
const clients = ref<Client[]>([]);
const show = ref(false);
const saving = ref(false);
const name = ref('');
const redirect = ref('');
const credentials = ref<Credentials>();

async function load() {
  try {
    clients.value = await request.get(endpoint);
  } catch (error) {
    ElMessage.error((error as Error).message);
  }
}

async function create() {
  saving.value = true;
  try {
    credentials.value = await request.post(endpoint, {
      name: name.value,
      redirect_uri: redirect.value,
    });
    await load();
  } catch (error) {
    ElMessage.error((error as Error).message);
  } finally {
    saving.value = false;
  }
}

function reset() {
  name.value = '';
  redirect.value = '';
  credentials.value = undefined;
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
    <el-button type="primary" plain @click="show = true">{{ t('oidc.create') }}</el-button>
    <el-table :data="clients" style="margin-top: 12px" border>
      <el-table-column prop="name" :label="t('oidc.name')" min-width="140" />
      <el-table-column prop="client_id" label="Client ID" min-width="210" />
      <el-table-column prop="redirect_uri" :label="t('oidc.redirect')" min-width="200" />
      <el-table-column width="100" align="center" fixed="right">
        <template #default="{ row }">
          <el-button type="danger" link @click="revoke(row)">{{ t('oidc.revoke') }}</el-button>
        </template>
      </el-table-column>
    </el-table>
  </el-form-item>
  <el-dialog
    v-model="show"
    append-to-body
    width="min(92vw, 570px)"
    :title="t('oidc.create')"
    :close-on-click-modal="false"
    :show-close="!saving"
    :close-on-press-escape="!saving"
    @closed="reset"
  >
    <el-form label-position="top" @submit.prevent>
      <template v-if="credentials">
        <el-alert :title="t('oidc.secretOnce')" type="warning" :closable="false" />
        <el-form-item label="Client ID"
          ><el-input :model-value="credentials.client_id" readonly
        /></el-form-item>
        <el-form-item label="Client Secret"
          ><el-input :model-value="credentials.client_secret" readonly
        /></el-form-item>
      </template>
      <template v-else>
        <el-form-item :label="t('oidc.name')" required
          ><el-input v-model.trim="name" maxlength="100"
        /></el-form-item>
        <el-form-item :label="t('oidc.redirect')" required
          ><el-input
            v-model.trim="redirect"
            maxlength="2048"
            placeholder="https://app.example.com/callback"
        /></el-form-item>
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
        @click="create"
        >{{ t('oidc.create') }}</el-button
      >
    </template>
  </el-dialog>
</template>
