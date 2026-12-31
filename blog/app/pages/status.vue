<script setup lang="ts">
import { createApi } from '@/composables/api/createApi';

type State = 'up' | 'down' | 'pending' | 'maintenance' | 'unknown';
interface Monitor {
  name: string;
  state: State;
  history: State[];
  uptime: number | null;
  checkedAt: string | null;
}
interface StatusPage {
  groups: { name: string; monitors: Monitor[] }[];
  updatedAt: string;
}

definePageMeta({ showSidebar: false });
const { title } = usePageSeo({
  path: '/status',
  title: $t('status.title'),
  description: $t('status.description'),
});
const api = createApi<StatusPage>('/status');
const { data, error, refresh, status } = await useAsyncData('status-page', () => api.get(''));
const monitors = computed(() => data.value?.groups.flatMap(group => group.monitors) ?? []);
const online = computed(() => monitors.value.filter(m => m.state === 'up').length);
const updatedAt = computed(() =>
  !error.value && monitors.value.length && data.value ? toSiteTime(data.value.updatedAt) : null
);
const formatTime = (time: string) => toSiteTime(time).format('MM-DD HH:mm:ss');

let timer: ReturnType<typeof setInterval>;
onMounted(() => {
  timer = setInterval(() => {
    if (!document.hidden && status.value !== 'pending') refresh();
  }, 60_000);
});
onUnmounted(() => clearInterval(timer));
</script>

<template>
  <div class="status-page">
    <header :class="{ 'has-summary': updatedAt }">
      <div class="heading">
        <h1>{{ title }}</h1>
        <button
          type="button"
          :disabled="status === 'pending'"
          :aria-label="$t('status.refresh')"
          @click="refresh()"
        >
          <i class="ri-refresh-line" />
        </button>
      </div>
      <div v-if="updatedAt" class="summary">
        <div class="online">
          <i class="ri-pulse-line" />
          <strong>{{ online }} / {{ monitors.length }}</strong>
          <span>{{ $t('status.online') }}</span>
        </div>
        <div class="updated">
          <span>{{ $t('status.updated') }}</span>
          <time
            :datetime="updatedAt.toISOString()"
            :title="updatedAt.format('YYYY-MM-DD HH:mm:ss')"
          >
            <span>{{ updatedAt.format('MM-DD') }} </span>{{ updatedAt.format('HH:mm:ss') }}
          </time>
        </div>
      </div>
    </header>
    <p v-if="error" role="alert">{{ $t('status.unavailable') }}</p>
    <p v-else-if="!monitors.length">{{ $t('status.empty') }}</p>
    <template v-else-if="data">
      <section v-for="(group, index) in data.groups" :key="index">
        <h2>{{ group.name }}</h2>
        <div v-for="(monitor, id) in group.monitors" :key="id" class="monitor">
          <div class="name">
            <strong>{{ monitor.name }}</strong>
            <span :class="monitor.state">{{ $t(`status.${monitor.state}`) }}</span>
          </div>
          <div class="history" :aria-label="$t('status.history')">
            <i
              v-for="(state, i) in monitor.history"
              :key="i"
              :class="state"
              :title="$t(`status.${state}`)"
            />
          </div>
          <div class="metrics">
            <span>
              {{ $t('status.uptime') }}
              <span>{{
                monitor.uptime == null ? '—' : `${(monitor.uptime * 100).toFixed(2)}%`
              }}</span>
            </span>
            <span v-if="monitor.checkedAt">
              {{ $t('status.checked') }}
              <time :datetime="monitor.checkedAt">{{ formatTime(monitor.checkedAt) }}</time>
            </span>
          </div>
        </div>
      </section>
    </template>
  </div>
</template>

<style scoped lang="scss">
@use '@/assets/css/mixins' as *;
.status-page {
  @extend .cardHover;
  padding: clamp(20px, 4vw, 42px);
  width: 100%;
  .up {
    color: #20aa78;
  }
  .down {
    color: #e05051;
  }
  .pending {
    color: #db9b28;
  }
  .maintenance {
    color: #598ed8;
  }
  .unknown {
    color: var(--theme-meta-color);
  }
  .heading,
  .summary,
  .online,
  .updated,
  .name,
  .metrics {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .heading,
  .summary,
  .metrics {
    justify-content: space-between;
  }
  h1,
  h2 {
    margin: 0;
    overflow-wrap: anywhere;
  }
  h2 {
    margin-top: 1.6rem;
    font-size: 1.25rem;
  }
  button {
    flex-shrink: 0;
    color: inherit;
    background: var(--flec-heavy-bg);
    border: none;
    border-radius: 50%;
    width: 36px;
    height: 36px;
    cursor: pointer;
  }
  button:disabled {
    opacity: 0.5;
  }
  .summary {
    padding: 14px 18px;
    border-radius: 10px;
    background: var(--flec-heavy-bg);
  }
  .summary i {
    color: var(--theme-color);
  }
  .updated {
    gap: 6px;
  }
  time,
  .online strong {
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .monitor {
    border-top: 1px solid var(--flec-border);
    padding: 14px 0;
  }
  .name {
    overflow-wrap: anywhere;
  }
  .name span {
    flex-shrink: 0;
    margin-left: auto;
    font-size: 0.9rem;
  }
  .metrics,
  .updated {
    color: var(--theme-meta-color);
    font-size: 0.85rem;
  }
  .history {
    display: flex;
    gap: 4px;
    margin: 10px 0;
    min-height: 24px;
  }
  .history i {
    background: currentColor;
    flex: 1;
    border-radius: 4px;
  }
  .history:empty {
    background: var(--flec-heavy-bg);
    border-radius: 4px;
  }

  @media (max-width: 640px) {
    padding: 18px 12px;

    .has-summary {
      display: grid;
      grid-template-columns: minmax(0, 1.45fr) minmax(0, 1fr) minmax(0, 1.1fr);
      align-items: center;
      gap: 4px;
    }
    .heading {
      gap: 4px;
      justify-content: flex-start;
    }
    h1 {
      font-size: clamp(1rem, 5vw, 1.4rem);
      line-height: 1.3;
      text-wrap: balance;
    }
    button {
      width: 32px;
      height: 32px;
    }
    .summary {
      display: contents;
    }
    .online i,
    .updated time span {
      display: none;
    }
    .online,
    .updated {
      flex-direction: column;
      gap: 4px;
      border-left: 1px solid var(--flec-border);
      line-height: 1.4;
      overflow-wrap: anywhere;
      text-align: center;
    }
    .summary span {
      color: var(--theme-meta-color);
      font-size: 0.8rem;
    }
    .online strong,
    .updated time {
      order: 1;
      font-size: 0.925rem;
      color: var(--font-color);
    }
    .history {
      gap: 2px;
    }
    .metrics {
      line-height: 1.5;
      font-size: 0.8rem;
    }
    .metrics > span {
      display: grid;
      gap: 2px;
    }
    .metrics > span:last-child:not(:only-child) {
      text-align: right;
    }
  }
}
</style>
