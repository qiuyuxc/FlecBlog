<script setup lang="ts">
import { onKeyStroke } from '@vueuse/core';
import type { DonationMethod } from '~~/types/theme';
import type { ApiResponse } from '~~/types/request';
import { post } from '~/composables/api/http';

const open = defineModel<boolean>({ required: true });
const props = defineProps<{
  methods: DonationMethod[];
  demoEnabled: boolean;
  epayEnabled: boolean;
  articleId: number;
}>();

type Selection = DonationMethod | 'demo' | 'epay' | null;
const selected = ref<Selection>(null);
const amount = ref(6);
const status = ref<'ready' | 'sending' | 'done' | 'failed'>('ready');
const qrFailed = ref(false);
const panel = useTemplateRef('panel');
const title = computed(() => {
  if (selected.value === 'demo') return $t('donation.demo');
  if (selected.value === 'epay') return $t('donation.epay');
  return selected.value?.name ?? $t('article.reward');
});
const isEPay = computed(() => selected.value === 'epay');

function iconFor(method: DonationMethod) {
  if (method.icon?.trim()) return method.icon;
  if (/支付宝|支付寶|alipay/i.test(method.name)) return 'ri-alipay-fill';
  if (/微信|wechat|weixin/i.test(method.name)) return 'ri-wechat-pay-fill';
  if (/爱发电|愛發電|afdian/i.test(method.name)) return 'ri-flashlight-fill';
  return 'ri-heart-3-fill';
}

function choose(method: Selection) {
  selected.value = method;
  status.value = 'ready';
  qrFailed.value = false;
  nextTick(() => panel.value?.focus());
}

async function confirm() {
  if (status.value === 'sending') return;
  status.value = 'sending';
  try {
    if (selected.value === 'epay') {
      const { data } = await post<ApiResponse<{ url: string }>>('/donations/epay', {
        article_id: props.articleId,
        amount: amount.value,
      });
      if (!open.value || !panel.value) return;
      if (!data?.url || new URL(data.url).protocol !== 'https:') throw new Error();
      window.location.assign(data.url);
      status.value = 'ready';
      return;
    }
    const { data } = await post<
      ApiResponse<{ simulated: boolean; amount: number; charged: number }>
    >('/donations/simulate', { amount: amount.value });
    if (!data?.simulated || data.charged !== 0 || data.amount !== amount.value) throw new Error();
    status.value = 'done';
  } catch {
    status.value = 'failed';
  }
}

onMounted(() => panel.value?.focus());
onKeyStroke('Escape', () => (open.value = false));
</script>

<template>
  <UiBaseDialog
    v-model="open"
    :title="title"
    confirm-text=""
    role="dialog"
    aria-modal="true"
    :aria-label="title"
    style="--dialog-width: 400px"
  >
    <div ref="panel" class="donation-panel" tabindex="-1">
      <template v-if="!selected">
        <component
          :is="method.qrcode ? 'button' : 'a'"
          v-for="(method, index) in methods"
          :key="index"
          class="method"
          :type="method.qrcode ? 'button' : undefined"
          :href="method.qrcode ? undefined : method.url"
          :target="method.qrcode ? undefined : '_blank'"
          :rel="method.qrcode ? undefined : 'noopener noreferrer'"
          @click="method.qrcode && choose(method)"
        >
          <UiThemeIcon :icon="iconFor(method)" />
          <span>{{ method.name }}</span>
          <i
            :class="method.qrcode ? 'ri-qr-code-line' : 'ri-external-link-line'"
            aria-hidden="true"
          />
        </component>
        <button v-if="epayEnabled" type="button" class="method epay" @click="choose('epay')">
          <i class="ri-bank-card-fill" aria-hidden="true" />
          <span>{{ $t('donation.epay') }}</span>
          <small>CNY</small>
        </button>
        <button v-if="demoEnabled" type="button" class="method demo" @click="choose('demo')">
          <i class="ri-gift-2-fill" aria-hidden="true" />
          <span>{{ $t('donation.demo') }}</span>
          <small>{{ $t('donation.free') }}</small>
        </button>
      </template>
      <template v-else>
        <div
          v-if="selected === 'demo' || selected === 'epay'"
          class="checkout"
          :class="{ simulation: !isEPay }"
        >
          <div v-if="status === 'done'" role="status" class="thanks">
            <i class="ri-heart-3-fill" aria-hidden="true" />
            <strong>{{ $t('donation.thanks') }}</strong>
            <span>{{ $t('donation.success', { amount }) }}</span>
          </div>
          <template v-else>
            <span>{{ $t(isEPay ? 'donation.epayAmount' : 'donation.amount') }}</span>
            <div class="amounts">
              <button
                v-for="value in [1, 6, 18]"
                :key="value"
                type="button"
                :disabled="status === 'sending'"
                :aria-pressed="amount === value"
                @click="amount = value"
              >
                {{ isEPay ? `¥${value}` : $t('donation.inspiration', { amount: value }) }}
              </button>
            </div>
          </template>
          <small>{{ $t(isEPay ? 'donation.epayHint' : 'donation.charge') }}</small>
          <span v-if="status === 'failed'" role="alert">{{
            $t(isEPay ? 'donation.epayFailed' : 'donation.failed')
          }}</span>
          <button
            v-if="status !== 'done'"
            type="button"
            class="confirm"
            :disabled="status === 'sending'"
            @click="confirm"
          >
            {{
              status === 'sending'
                ? $t('common.processing')
                : $t(isEPay ? 'donation.epayConfirm' : 'donation.confirm', { amount })
            }}
          </button>
        </div>
        <div v-else class="scan">
          <span v-if="qrFailed" role="alert">{{ $t('donation.qrError') }}</span>
          <img
            v-else
            :src="selected.qrcode"
            :alt="$t('donation.scan')"
            referrerpolicy="no-referrer"
            @error="qrFailed = true"
          />
          <a v-if="selected.url" :href="selected.url" target="_blank" rel="noopener noreferrer">
            {{ $t('donation.link') }} <i class="ri-external-link-line" />
          </a>
        </div>
        <button type="button" class="back" :disabled="status === 'sending'" @click="choose(null)">
          <i class="ri-arrow-left-line" /> {{ $t('common.back') }}
        </button>
      </template>
    </div>
  </UiBaseDialog>
</template>

<style scoped lang="scss">
.donation-panel {
  --accent: #ce385c;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
  color: var(--font-color);
  outline: none;

  button,
  a {
    color: inherit;
    background: none;
    font: inherit;
    text-decoration: none;
    cursor: pointer;
  }

  button:disabled {
    opacity: 0.65;
    cursor: wait;
  }

  .method,
  .amounts button {
    border: 1px solid var(--flec-border);
    border-radius: 10px;
    padding: 12px 14px;
    transition:
      background 0.2s,
      border-color 0.2s;

    &:hover,
    &[aria-pressed='true'] {
      border-color: var(--accent);
      background: color-mix(in srgb, var(--accent) 7%, transparent);
    }
  }

  .method {
    display: flex;
    align-items: center;
    gap: 12px;
    text-align: left;

    span {
      flex: 1;
      overflow-wrap: anywhere;
      font-weight: 500;
    }

    .theme-icon,
    .ri-bank-card-fill,
    .ri-gift-2-fill {
      color: var(--accent);
      font-size: 1.6rem;
    }

    .ri-alipay-fill {
      color: #1677ff;
    }
    .ri-wechat-pay-fill {
      color: #07b65a;
    }
    .ri-flashlight-fill {
      color: #946ce6;
    }
    i:last-child {
      color: var(--theme-meta-color);
    }
    small {
      color: var(--accent);
    }
  }

  .scan,
  .checkout,
  .thanks {
    display: flex;
    flex-direction: column;
    align-items: center;
    text-align: center;
    gap: 12px;
  }

  .scan img {
    width: min(100%, 232px);
    max-height: 50vh;
    padding: 10px;
    object-fit: contain;
    background: white;
    border-radius: 10px;
  }

  .scan a {
    color: var(--flec-btn);
  }
  .thanks i {
    font-size: 2.5rem;
    color: var(--accent);
  }

  .amounts {
    display: grid;
    width: 100%;
    grid-template-columns: repeat(3, 1fr);
    gap: 8px;

    button {
      padding-inline: 4px;
      font-size: 0.875rem;
    }
  }

  .confirm {
    width: 100%;
    padding: 12px;
    border: 0;
    border-radius: 10px;
    background: var(--accent);
    color: white;
  }

  .back {
    justify-self: center;
    border: 0;
    padding: 5px;
    font-size: 0.875rem;
  }
}
</style>
