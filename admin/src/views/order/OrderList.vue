<script setup lang="ts">
import { ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { ElMessage } from 'element-plus';
import CommonList from '@/components/common/CommonList.vue';
import { listOrders, type DonationOrders } from '@/api/order';
import { formatDateTime } from '@/utils/date';
import { t } from '@/utils/i18n';

const route = useRoute();
const page = ref(1);
const size = ref(20);
const keyword = ref('');
const status = ref('');
const loading = ref(false);
const orders = ref<DonationOrders>({ list: [], total: 0, paid_count: 0, paid_cents: 0 });
const money = (cents: number) => `¥${(cents / 100).toFixed(2)}`;
let requestId = 0;

function channel(type: string) {
  if (!type) return t('setting.epay.cashier');
  return ['alipay', 'wxpay', 'qqpay'].includes(type) ? t(`setting.epay.${type}`) : type;
}

async function load() {
  const current = ++requestId;
  loading.value = true;
  try {
    const result = await listOrders({
      page: page.value,
      page_size: size.value,
      keyword: keyword.value.trim(),
      status: status.value,
    });
    if (current === requestId) orders.value = result;
  } catch (error) {
    if (current === requestId) ElMessage.error((error as Error).message);
  } finally {
    if (current === requestId) loading.value = false;
  }
}

function search() {
  page.value = 1;
  load();
}

watch(
  () => route.query.keyword,
  value => {
    keyword.value = typeof value === 'string' ? value : '';
    status.value = '';
    search();
  },
  { immediate: true }
);
</script>

<template>
  <CommonList
    v-model:page="page"
    v-model:page-size="size"
    :title="t('nav.orders')"
    :data="orders.list"
    :loading="loading"
    :total="orders.total"
    :show-filter="false"
    :show-create="false"
    @refresh="load"
    @update:page="load"
    @update:page-size="search"
  >
    <template #extra>
      <form class="order-filter" @submit.prevent="search">
        <el-input
          v-model="keyword"
          :placeholder="t('order.search')"
          maxlength="120"
          clearable
          @clear="search"
        >
          <template #append>
            <el-button native-type="submit" :aria-label="t('order.search')">
              <i class="ri-search-line" />
            </el-button>
          </template>
        </el-input>
        <el-select v-model="status" :aria-label="t('comment.status')" @change="search">
          <el-option :label="t('order.all')" value="" />
          <el-option :label="t('order.paid')" value="paid" />
          <el-option :label="t('order.pending')" value="pending" />
        </el-select>
        <div class="summary" aria-live="polite">
          {{ t('order.received', { count: orders.paid_count }) }}
          <strong>{{ money(orders.paid_cents) }}</strong>
        </div>
      </form>
    </template>
    <el-table-column :label="t('order.amount')" width="110" align="right">
      <template #default="{ row }">
        <strong :class="{ paid: row.paid_at }">{{ money(row.amount_cents) }}</strong>
      </template>
    </el-table-column>
    <el-table-column :label="t('comment.status')" min-width="110" align="center">
      <template #default="{ row }">
        <el-tag :type="row.paid_at ? 'success' : 'info'">
          {{ t(row.paid_at ? 'order.paid' : 'order.pending') }}
        </el-tag>
      </template>
    </el-table-column>
    <el-table-column :label="t('order.donor')" min-width="145" show-overflow-tooltip>
      <template #default="{ row }">
        {{ row.nickname || t('order.anonymous') }}
        <small v-if="row.user_id">#{{ row.user_id }}</small>
      </template>
    </el-table-column>
    <el-table-column
      prop="article_title"
      :label="t('order.article')"
      min-width="185"
      show-overflow-tooltip
    />
    <el-table-column :label="t('setting.epay.channel')" min-width="115">
      <template #default="{ row }">{{ channel(row.pay_type) }}</template>
    </el-table-column>
    <el-table-column :label="t('order.paidAt')" width="180">
      <template #default="{ row }">{{ formatDateTime(row.paid_at) }}</template>
    </el-table-column>
    <el-table-column :label="t('order.createdAt')" width="180">
      <template #default="{ row }">{{ formatDateTime(row.created_at) }}</template>
    </el-table-column>
    <el-table-column prop="order_no" :label="t('order.number')" width="310" />
    <el-table-column prop="trade_no" :label="t('order.trade')" min-width="220" />
  </CommonList>
</template>

<style scoped lang="scss">
.order-filter {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
  margin-bottom: 16px;

  .el-input {
    width: min(100%, 365px);
  }

  .el-select {
    width: 140px;
  }
}

.summary {
  margin-left: auto;
  font-size: 14px;
  color: var(--el-text-color-regular);

  strong {
    margin-left: 6px;
    font-size: 20px;
  }
}

.summary strong,
.paid {
  font-variant-numeric: tabular-nums;
  color: var(--el-color-success);
}

small {
  color: var(--el-text-color-secondary);
}
</style>
