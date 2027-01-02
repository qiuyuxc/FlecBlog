<script setup lang="ts">
import { getLottery, joinLottery } from '~/composables/api/lottery';

const props = defineProps<{ id: number; embedded?: boolean }>();
const { userInfo } = useUser();
const loggedIn = useAuth();
const login = useLoginModal();
const joining = ref(false);
const failure = ref('');
const {
  data: item,
  error,
  status,
  refresh,
} = await useAsyncData(`lottery:${props.id}`, () => getLottery(props.id), { dedupe: 'defer' });

if (!props.embedded) {
  if (error.value?.statusCode === 404 || error.value?.statusCode === 400) {
    throw createError({ statusCode: 404, fatal: true });
  }
  useSeoMeta({
    title: () => item.value?.title ?? $t('lottery.details'),
    ogTitle: () => item.value?.title,
  });
}

const drawTime = computed(() => item.value?.drawn_at || item.value?.draw_at);
const visibility = useDocumentVisibility();
const busy = computed(() => joining.value || status.value === 'pending');

function reload() {
  failure.value = '';
  return refresh({ dedupe: 'cancel' });
}

watch(() => userInfo.value?.id, reload);
onMounted(() => {
  // 独立页的首屏来自公开 SSR，登录态就绪后同步本人的结果。
  if (!props.embedded && loggedIn.value) void reload();
});
watch(visibility, state => {
  if (state === 'visible' && !busy.value && !item.value?.drawn_at) void reload();
});
useIntervalFn(() => {
  const current = item.value;
  if (!current || busy.value || current.drawn_at || visibility.value !== 'visible') return;
  if (current.joined || (current.draw_at && Date.parse(current.draw_at) <= Date.now())) {
    void refresh();
  }
}, 15000);

async function join() {
  if (busy.value || !item.value || item.value.closed || item.value.joined) return;
  if (!loggedIn.value) {
    login.open();
    return;
  }
  joining.value = true;
  failure.value = '';
  try {
    await joinLottery(props.id);
  } catch (err) {
    failure.value = (err as Error).message;
  } finally {
    await refresh({ dedupe: 'cancel' });
    joining.value = false;
  }
}
</script>

<template>
  <section class="lottery-card" :class="{ embedded }">
    <template v-if="item">
      <div class="lottery-heading">
        <i class="ri-gift-2-line gift" aria-hidden="true" />
        <div>
          <component :is="embedded ? 'h3' : 'h1'" class="lottery-title">{{ item.title }}</component>
          <span class="prize">{{ item.prize }} × {{ item.winner_count }}</span>
        </div>
        <NuxtLink
          v-if="embedded"
          :to="`/lotteries/${id}`"
          :title="$t('lottery.details')"
          :aria-label="$t('lottery.details')"
        >
          <i class="ri-external-link-line" />
        </NuxtLink>
      </div>
      <p v-if="item.description" class="description">{{ item.description }}</p>
      <div class="draw-info">
        <span
          ><i class="ri-group-line" />
          {{ $t('lottery.entries', { count: item.entry_count }) }}</span
        >
        <time v-if="drawTime" :datetime="drawTime">
          <i class="ri-time-line" />
          {{
            $t(item.drawn_at ? 'lottery.drawnAt' : 'lottery.drawAt', {
              time: toSiteTime(drawTime).format('YYYY-MM-DD HH:mm'),
            })
          }}
        </time>
        <span v-else>{{ $t('lottery.manual') }}</span>
      </div>
      <div v-if="item.drawn_at" class="result" aria-live="polite">
        <strong v-if="item.won"><i class="ri-trophy-line" /> {{ $t('lottery.won') }}</strong>
        <span v-else-if="item.joined">{{ $t('lottery.missed') }}</span>
        <div v-if="item.winners.length" class="winners">
          <b>{{ $t('lottery.winners') }}</b>
          <span v-for="(name, index) in item.winners" :key="index">{{ name }}</span>
        </div>
        <span v-else>{{ $t('lottery.noWinners') }}</span>
      </div>
      <div v-else class="lottery-actions">
        <span v-if="item.closed" role="status">{{ $t('lottery.drawing') }}</span>
        <span v-else-if="item.joined" role="status"
          ><i class="ri-checkbox-circle-line" /> {{ $t('lottery.joined') }}</span
        >
        <template v-else>
          <button type="button" class="join" :disabled="busy" @click="join">
            {{ $t(loggedIn ? 'lottery.join' : 'lottery.login') }}
          </button>
          <small>{{ $t('lottery.rule') }}</small>
        </template>
        <button
          class="reload"
          type="button"
          :aria-label="$t('lottery.refresh')"
          :title="$t('lottery.refresh')"
          :disabled="busy"
          @click="reload"
        >
          <i class="ri-refresh-line" />
        </button>
      </div>
      <p v-if="failure && !item.closed && !item.joined" role="alert">{{ failure }}</p>
    </template>
    <div v-else class="lottery-actions">
      <span role="status">{{ $t('lottery.unavailable') }}</span>
      <button type="button" class="reload" :disabled="busy" @click="reload">
        {{ $t('lottery.refresh') }}
      </button>
    </div>
  </section>
</template>

<style scoped lang="scss">
@use '@/assets/css/mixins' as *;

.lottery-card {
  @extend .cardHover;
  max-width: 720px;
  margin: 0 auto;
  padding: clamp(20px, 5vw, 38px);
  color: var(--font-color);
  overflow-wrap: anywhere;
  line-height: 1.65;

  &.embedded {
    max-width: none;
    margin: 1.5em 0;
    padding: clamp(16px, 3vw, 26px);
    border: 1px solid var(--flec-border);
    box-shadow: none;
    background: color-mix(in srgb, var(--theme-color) 5%, transparent);
  }

  .lottery-heading,
  .draw-info,
  .lottery-actions,
  .winners {
    display: flex;
    align-items: center;
    gap: 8px 14px;
  }

  .gift {
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    flex-shrink: 0;
    background: color-mix(in srgb, var(--theme-color) 14%, transparent);
    color: var(--theme-color);
    border-radius: 12px;
    font-size: 1.6rem;
  }

  .lottery-title {
    font-size: 1.28rem;
    color: var(--prose-heading);
    margin: 0 0 4px;
    padding: 0;
    border: 0;
    line-height: 1.45;
  }

  .lottery-heading a,
  .reload {
    color: var(--theme-meta-color);
    margin-left: auto;
    padding: 6px;
    flex-shrink: 0;
    border: none;
    background: none;

    &:hover {
      color: var(--theme-color);
    }
  }

  .description {
    white-space: pre-wrap;
    color: var(--font-color);
    margin: 18px 0;
  }

  .draw-info,
  .lottery-actions,
  .winners {
    flex-wrap: wrap;
  }

  .draw-info,
  small {
    font-size: 0.88rem;
    color: var(--prose-light);
  }

  .draw-info {
    margin: 16px 0;
  }

  .draw-info + div {
    padding-top: 16px;
    border-top: 1px dashed var(--flec-border);
  }

  .join {
    background: color-mix(in srgb, var(--theme-color) 68%, #122239);
    color: #fff;
    padding: 9px 22px;
    border-radius: 8px;
    line-height: 1.5;
    font-size: 0.95rem;
    &:hover {
      filter: brightness(1.12);
    }
  }

  button:disabled {
    opacity: 0.65;
    cursor: wait;
  }

  .result strong,
  .lottery-actions [role='status'] i {
    color: var(--toast-success);
  }

  .result > :first-child + .winners {
    margin-top: 10px;
  }

  [role='alert'] {
    color: var(--flec-danger);
    margin: 8px 0 0;
  }
}
</style>
