<script setup lang="ts">
import { useTimeoutFn } from '@vueuse/core';
import { get } from '~/composables/api/http';
import type { ApiResponse } from '~~/types/request';

definePageMeta({
  showSidebar: false,
  middleware: to => {
    // 回跳参数仅提供订单号，到账结果始终向本站查询。
    if (!Object.keys(to.query).length) return;
    const order = to.query.out_trade_no;
    const hash = typeof order === 'string' && /^[a-z0-9]{32}$/.test(order) ? `#${order}` : '';
    return navigateTo({ path: to.path, hash }, { replace: true, redirectCode: 303 });
  },
});
useSeoMeta({ title: $t('donation.epay'), robots: 'noindex, nofollow', referrer: 'no-referrer' });

interface Order {
  paid: boolean;
  amount: number;
  slug?: string;
}

const route = useRoute();
const order = ref<Order>();
const busy = ref(false);
const failed = ref(false);
const orderID = ref('');
const controller = new AbortController();
let checks = 0;
const { start, stop } = useTimeoutFn(checkOrder, 3000, { immediate: false });

async function checkOrder() {
  if (!orderID.value || busy.value) return;
  stop();
  busy.value = true;
  failed.value = false;
  try {
    const { data } = await get<ApiResponse<Order>>(`/donations/epay/orders/${orderID.value}`, {
      signal: controller.signal,
    });
    if (!data) throw new Error();
    order.value = data;
    checks++;
    if (!data.paid && checks < 10 && !controller.signal.aborted) start();
  } catch {
    failed.value = true;
  } finally {
    busy.value = false;
  }
}

onMounted(() => {
  const id = route.hash.slice(1);
  if (!/^[a-z0-9]{32}$/.test(id)) {
    failed.value = true;
    return;
  }
  orderID.value = id;
  void checkOrder();
});
onBeforeUnmount(() => controller.abort());
</script>

<template>
  <section class="receipt" aria-live="polite">
    <i :class="order?.paid ? 'ri-heart-3-fill' : 'ri-bank-card-line'" aria-hidden="true" />
    <h1>{{ $t(order?.paid ? 'donation.thanks' : 'donation.epay') }}</h1>
    <p v-if="order?.paid">{{ $t('donation.epayPaid', { amount: order.amount }) }}</p>
    <p v-else-if="failed" role="alert">{{ $t('donation.epayUnknown') }}</p>
    <p v-else>{{ $t('donation.epayPending') }}</p>
    <button v-if="!order?.paid && orderID" :disabled="busy" @click="checkOrder">
      {{ $t('donation.epayRefresh') }}
    </button>
    <NuxtLink v-if="order?.slug" :to="`/posts/${encodeURIComponent(order.slug)}`">
      {{ $t('donation.backToArticle') }}
    </NuxtLink>
    <NuxtLink v-else to="/">{{ $t('outbound.home') }}</NuxtLink>
  </section>
</template>

<style scoped lang="scss">
.receipt {
  background: var(--flec-card-bg);
  margin: auto;
  padding: 32px 24px;
  max-width: 460px;
  display: grid;
  justify-items: center;
  gap: 12px;
  border-radius: 16px;
  text-align: center;

  i {
    font-size: 2.5rem;
    line-height: 1;
    color: #ce385c;
  }

  a,
  button {
    color: var(--theme-color);
    font: inherit;
  }
}
</style>
