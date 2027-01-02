<script setup lang="ts">
import type { RadioProvider, RadioResult, RadioTrack } from '~~/types/music';
import type { ApiResponse } from '~~/types/request';

definePageMeta({ showSidebar: false });

const { themeConfig, radioEnabled } = useTheme();
if (!radioEnabled.value) throw createError({ statusCode: 404, fatal: true });

const { title } = usePageSeo({
  path: '/radio',
  title: $t('radio.title'),
  description: $t('radio.description'),
});
const {
  audio,
  queue,
  current,
  previousIndex,
  nextIndex,
  shuffled,
  toggleShuffle,
  repeat,
  cycleRepeat,
  playing,
  loading,
  failed,
  currentTime,
  length,
  volume,
  lyric,
  requestTrack,
  enqueue,
  remove,
  toggle,
  playAt,
} = useRadioPlayer();

const repeatLabel = computed(() => {
  if (repeat.value === 'one') return $t('player.playModeSingle');
  return $t(repeat.value === 'all' ? 'radio.repeatAll' : 'radio.repeatOff');
});

const { state: station } = useAudioEngine();
const providers = computed<RadioProvider[]>(() => {
  const source = themeConfig.value.music_radio_source;
  return source === 'netease' || source === 'kugou' ? [source] : ['netease', 'kugou'];
});
const tabs = computed(() =>
  providers.value.length > 1 ? (['all', ...providers.value] as const) : providers.value
);
const filter = ref<RadioProvider | 'all'>(tabs.value[0] ?? 'all');
const selected = computed(() =>
  providers.value.filter(p => filter.value === 'all' || filter.value === p)
);
const picks = computed<RadioTrack[]>(() => {
  const provider = themeConfig.value.music_server === 'kugou' ? 'kugou' : 'netease';
  if (!selected.value.includes(provider)) return [];
  return station.value.tracks
    .slice(0, 12)
    .filter(track => track.managed)
    .map(track => ({ ...track, key: track.url, provider }));
});
const showQueue = ref(false);
const failedCovers = ref(new Set<string>());
const queued = computed(() => new Set(queue.value.map(track => track.key)));
const input = ref('');
const query = ref('');
const api = `${useRuntimeConfig().public.apiUrl.replace(/\/+$/, '')}/music/radio`;
interface Results {
  tracks: RadioTrack[];
  pending: boolean;
  error: string;
}
const results = ref<Partial<Record<RadioProvider, Results>>>({});
const pending = computed(() => selected.value.some(p => results.value[p]?.pending));
const errors = computed(() => selected.value.map(p => results.value[p]?.error).filter(Boolean));
const tracks = computed(() => {
  if (showQueue.value) return queue.value;
  if (!query.value) return picks.value;
  // 按两个平台各自的搜索排名交替展示。
  const groups = selected.value.map(p => results.value[p]?.tracks ?? []);
  const items: RadioTrack[] = [];
  const count = Math.max(...groups.map(group => group.length));
  for (let i = 0; i < count; i++) {
    for (const group of groups) {
      const track = group[i];
      if (track) items.push(track);
    }
  }
  return items;
});

let controller: AbortController | undefined;

async function searchProvider(provider: RadioProvider, signal: AbortSignal) {
  if (results.value[provider]) return;
  const page = reactive<Results>({ tracks: [], pending: true, error: '' });
  results.value[provider] = page;
  try {
    const response = await fetch(`${api}/search`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ provider, keyword: query.value }),
      signal,
    });
    if (signal.aborted) return;
    if (response.status === 404) {
      showError({ statusCode: 404, fatal: true });
      return;
    }
    if (response.status === 429) {
      page.error = $t('radio.limited', { provider: $t(`radio.${provider}`) });
      return;
    }
    if (!response.ok) throw new Error();
    const { data } = (await response.json()) as ApiResponse<RadioResult[]>;
    const base = new URL(`${api}/`, window.location.origin).href;
    page.tracks = (data ?? []).map(({ token, ...track }) => {
      const path = `${track.key}?token=${encodeURIComponent(token)}`;
      return { ...track, managed: true, url: `${base}audio/${path}`, lrc: `${base}lyrics/${path}` };
    });
  } catch {
    if (!signal.aborted)
      page.error = $t('radio.unavailable', { provider: $t(`radio.${provider}`) });
  } finally {
    page.pending = false;
  }
}

function selectSource(source: RadioProvider | 'all') {
  filter.value = source;
  showQueue.value = false;
  if (!query.value || !controller) return;
  for (const provider of selected.value) void searchProvider(provider, controller.signal);
}

function search() {
  controller?.abort();
  controller = new AbortController();
  query.value = input.value.trim();
  results.value = {};
  selectSource(filter.value);
}

function clearSearch() {
  input.value = '';
  search();
}

onBeforeUnmount(() => controller?.abort());
</script>

<template>
  <div class="radio">
    <header class="heading">
      <h1><i class="ri-radio-2-line" aria-hidden="true" />{{ title }}</h1>
      <form role="search" @submit.prevent="search">
        <i class="ri-search-line" aria-hidden="true" />
        <input
          v-model="input"
          type="text"
          enterkeyhint="search"
          autocomplete="off"
          maxlength="64"
          :placeholder="$t('radio.placeholder')"
          :aria-label="$t('radio.placeholder')"
        />
        <button
          v-if="input || query"
          type="button"
          :aria-label="$t('radio.clear')"
          @click="clearSearch"
        >
          <i class="ri-close-line" />
        </button>
        <button type="submit" :disabled="!input.trim() || (pending && query === input.trim())">
          {{ $t('common.search') }}
        </button>
      </form>
    </header>

    <section class="deck" :aria-label="$t('radio.playing')">
      <audio ref="audio" preload="none" />
      <div class="record" :class="{ turning: playing }" aria-hidden="true">
        <div class="label">
          <img
            v-if="current?.cover && !failedCovers.has(current.cover)"
            referrerpolicy="no-referrer"
            :src="current.cover"
            alt=""
            @error="failedCovers.add(current.cover)"
          />
          <i v-else class="ri-radio-2-line" />
        </div>
      </div>
      <div class="now" aria-live="polite">
        <h2>{{ current?.name || $t('radio.idle') }}</h2>
        <p v-if="current">
          {{ current.artist || $t('common.unknownArtist') }} · {{ $t(`radio.${current.provider}`) }}
          <span v-if="length > 0 && length <= 30.1"> · {{ $t('player.preview') }}</span>
        </p>
        <p v-else>{{ $t('radio.start') }}</p>
      </div>
      <p v-if="failed" class="lyric" role="alert">{{ $t('radio.playFailed') }}</p>
      <p v-else class="lyric">{{ lyric }}</p>
      <div class="progress">
        <time>{{ formatDuration(currentTime) }}</time>
        <input
          v-model.number="currentTime"
          type="range"
          min="0"
          :max="length || 1"
          step="0.1"
          :disabled="!length"
          :aria-label="$t('radio.seek')"
        />
        <time>{{ formatDuration(length) }}</time>
      </div>
      <div class="transport">
        <button
          :aria-pressed="shuffled"
          :aria-label="$t('player.playModeRandom')"
          :title="$t('player.playModeRandom')"
          @click="toggleShuffle"
        >
          <i class="ri-shuffle-line" />
        </button>
        <button
          :disabled="previousIndex < 0"
          :aria-label="$t('player.prevTrack')"
          @click="playAt(previousIndex)"
        >
          <i class="ri-skip-back-fill" />
        </button>
        <button
          class="play"
          :disabled="!current"
          :aria-label="$t(playing || loading ? 'common.pause' : 'common.play')"
          @click="toggle"
        >
          <i v-if="loading" class="ri-loader-4-line" />
          <i v-else :class="playing ? 'ri-pause-fill' : 'ri-play-fill'" />
        </button>
        <button
          :disabled="nextIndex < 0"
          :aria-label="$t('player.nextTrack')"
          @click="playAt(nextIndex)"
        >
          <i class="ri-skip-forward-fill" />
        </button>
        <button
          :aria-pressed="repeat !== 'off'"
          :aria-label="repeatLabel"
          :title="repeatLabel"
          @click="cycleRepeat()"
        >
          <i :class="repeat === 'one' ? 'ri-repeat-one-line' : 'ri-repeat-line'" />
        </button>
      </div>
      <label class="volume">
        <i :class="volume ? 'ri-volume-up-line' : 'ri-volume-mute-line'" />
        <input
          v-model.number="volume"
          type="range"
          min="0"
          max="1"
          step="0.01"
          :aria-label="$t('player.volume')"
        />
      </label>
    </section>

    <section class="library" :aria-label="$t('radio.title')">
      <div class="sources">
        <button
          v-for="source in tabs"
          :key="source"
          :aria-pressed="!showQueue && source === filter"
          @click="selectSource(source)"
        >
          {{ $t(`radio.${source}`) }}
        </button>
        <button class="queue" :aria-pressed="showQueue" @click="showQueue = !showQueue">
          <i class="ri-play-list-2-line" /> {{ $t('radio.queue') }} {{ queue.length }}
        </button>
      </div>
      <template v-if="!showQueue">
        <p v-if="!query && tracks.length" class="caption">{{ $t('radio.picks') }}</p>
        <p v-if="pending || (!query && station.loading)" class="caption" role="status">
          {{ $t('common.loadingEllipsis') }}
        </p>
        <p v-for="error in errors" :key="error" role="alert" class="caption">{{ error }}</p>
      </template>
      <ol v-if="tracks.length" class="songs">
        <li
          v-for="(track, position) in tracks"
          :key="track.key"
          :class="{ active: current?.key === track.key }"
        >
          <button class="song" @click="requestTrack(track)">
            <span class="art">
              <img
                v-if="track.cover && !failedCovers.has(track.cover)"
                referrerpolicy="no-referrer"
                :src="track.cover"
                alt=""
                loading="lazy"
                @error="failedCovers.add(track.cover)"
              />
              <i v-else class="ri-music-2-line" />
            </span>
            <span class="info">
              <strong>{{ track.name }}</strong>
              <small
                >{{ track.artist || $t('common.unknownArtist')
                }}<template v-if="track.album"> · {{ track.album }}</template></small
              >
            </span>
            <span class="provider">{{ $t(`radio.${track.provider}`) }}</span>
            <time v-if="track.duration">{{ formatDuration(track.duration) }}</time>
            <span class="action">
              <template v-if="current?.key === track.key && (playing || loading)">
                <i class="ri-pause-fill" />{{ $t('common.pause') }}
              </template>
              <template v-else><i class="ri-play-fill" />{{ $t('radio.request') }}</template>
            </span>
          </button>
          <button
            v-if="showQueue"
            :aria-label="$t('radio.remove', { name: track.name })"
            :title="$t('radio.remove', { name: track.name })"
            @click="remove(position)"
          >
            <i class="ri-close-line" />
          </button>
          <button
            v-else
            :disabled="queued.has(track.key)"
            :aria-label="$t('radio.enqueue', { name: track.name })"
            :title="$t('radio.enqueue', { name: track.name })"
            @click="enqueue(track)"
          >
            <i :class="queued.has(track.key) ? 'ri-check-line' : 'ri-play-list-add-line'" />
          </button>
        </li>
      </ol>
      <p v-else-if="showQueue" class="empty">{{ $t('radio.emptyQueue') }}</p>
      <p
        v-else-if="!pending && !errors.length && (query || !station.loading)"
        class="empty"
        role="status"
      >
        {{ $t(query ? 'radio.noResults' : 'radio.description') }}
      </p>
    </section>
  </div>
</template>

<style lang="scss" scoped>
@use '@/assets/css/mixins' as *;

.radio {
  --columns: minmax(300px, 34%) minmax(0, 1fr);
  --accent: color-mix(in srgb, var(--theme-color) 63%, var(--font-color));
  display: grid;
  grid-template-columns: var(--columns);
  align-items: start;
  gap: 20px;
  line-height: 1.5;
}

button {
  color: inherit;
  font-size: inherit;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  min-height: 40px;
  transition:
    color 0.2s,
    background 0.2s;

  &:disabled {
    cursor: default;
    opacity: 0.45;
  }
}

.heading {
  grid-column: 1 / -1;
  display: grid;
  grid-template-columns: var(--columns);
  align-items: center;
  gap: inherit;
}

h1,
form,
.sources,
li,
.progress,
.transport,
.volume {
  display: flex;
  align-items: center;
}

h1 {
  font-size: clamp(1.55rem, 3vw, 2.05rem);
  gap: 12px;

  i {
    color: var(--accent);
  }
}

form,
.library,
.deck {
  @extend .cardHover;
  border-radius: 16px;
}

form {
  padding: 6px 6px 6px 18px;
  gap: 10px;
  color: var(--theme-meta-color);

  &:focus-within {
    box-shadow: 0 0 0 2px var(--theme-color);
  }

  input {
    flex: 1;
    width: 0;
    color: var(--font-color);
    border: 0;
    background: transparent;
    outline: none;
  }

  button[type='submit'] {
    background: var(--accent);
    padding: 0 24px;
    border-radius: 11px;
    color: white;
  }
}

.deck {
  background:
    radial-gradient(
      ellipse at 20% 0%,
      color-mix(in srgb, var(--theme-color) 35%, #173652),
      transparent 75%
    ),
    #111a2a;
  color: #f9fafb;
  padding: 32px 26px 22px;
  text-align: center;
}

.record,
.label,
.art {
  display: grid;
  place-items: center;
  overflow: hidden;
  aspect-ratio: 1;
  border-radius: 50%;

  img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
}

.record {
  width: min(78%, 238px);
  margin: 0 auto 26px;
  border: 5px solid #0d1118;
  background:
    repeating-radial-gradient(circle, transparent 0 3px, #ffffff12 3px 4px),
    repeating-conic-gradient(from 14deg, #11141c 0deg, #384052 48deg, #12151f 96deg, #151922 180deg);
  box-shadow:
    0 0 0 1px #ffffff36,
    0 14px 28px #0006;
  animation: spin 25s linear infinite paused;

  &.turning {
    animation-play-state: running;
  }
}

.label {
  width: 58%;
  font-size: 2rem;
  border: 4px solid #0b0e16;
  background: linear-gradient(135deg, var(--theme-color), #33658a);
}

.now {
  min-width: 0;
  overflow-wrap: anywhere;

  h2 {
    font-size: 1.35rem;
    line-height: 1.4;
  }

  p {
    color: #cad6e1;
    font-size: 0.9rem;
    margin-top: 6px;
  }
}

.lyric {
  min-height: 1.5em;
  margin: 14px 0 16px;
  color: #cfedff;
  overflow-wrap: anywhere;
  font-size: 0.88rem;
}

.progress,
.volume {
  color: #cad6e1;
  font-size: 0.8rem;
  font-variant-numeric: tabular-nums;
  gap: 10px;

  input {
    flex: 1;
    min-width: 0;
    margin: 0;
    cursor: pointer;
    accent-color: var(--theme-color);
  }
}

.transport {
  justify-content: center;
  gap: clamp(2px, 2%, 10px);
  margin: 15px 0;

  button {
    width: 42px;
    font-size: 1.3rem;
    border-radius: 50%;

    &:enabled:hover {
      color: var(--theme-color);
    }

    &[aria-pressed='true'] {
      background: #ffffff26;
      color: #cfedff;
    }
  }

  .play {
    width: 54px;
    height: 54px;
    background: #f7fbff;
    color: #162d44;
    font-size: 1.55rem;
  }
}

.volume {
  max-width: 132px;
  margin: auto;
}

.ri-loader-4-line {
  animation: spin 0.9s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
@media (prefers-reduced-motion: reduce) {
  .record {
    animation: none;
  }
}

.library {
  overflow: hidden;
  min-width: 0;
  padding: 4px 20px 12px;
}

.sources {
  border-bottom: 1px solid var(--flec-border);
  gap: 20px;
  flex-wrap: wrap;
  row-gap: 0;
  color: var(--theme-meta-color);

  button {
    min-height: 52px;
    border-bottom: 2px solid transparent;
    &[aria-pressed='true'] {
      border-color: var(--theme-color);
      color: var(--accent);
    }
  }

  .queue {
    margin-left: auto;
  }
}

.caption,
.empty {
  color: var(--theme-meta-color);
  font-size: 0.9rem;
  margin-top: 14px;
}

.empty {
  text-align: center;
  padding: 54px 0;
}
[role='alert'] {
  color: #da6655;
}
.deck [role='alert'] {
  color: #ffc0af;
}

.songs {
  max-height: min(65vh, 612px);
  overflow-y: auto;
  margin: 6px -6px 0;
  padding: 0 6px;
  scrollbar-width: thin;
}

li {
  gap: 6px;
  border-bottom: 1px solid var(--flec-border);
  &:last-child {
    border: 0;
  }
  &.active strong,
  button:enabled:hover {
    color: var(--accent);
  }
  > button:last-child {
    min-width: 36px;
  }
}

.song {
  flex: 1;
  min-width: 0;
  text-align: left;
  gap: 14px;
  padding: 10px 0;

  .art {
    flex: 0 0 46px;
    border-radius: 8px;
    background: var(--flec-heavy-bg);
    color: var(--accent);
  }

  .info {
    min-width: 0;
    flex: 1;
    strong,
    small {
      display: block;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
      font-weight: inherit;
    }
  }

  small,
  .provider,
  time {
    color: var(--theme-meta-color);
    font-size: 0.8rem;
  }

  time {
    font-variant-numeric: tabular-nums;
  }
  .action {
    color: var(--accent);
    white-space: nowrap;
    font-size: 0.92rem;
  }
}

@media (max-width: 850px) {
  .radio {
    --columns: minmax(0, 1fr);
    gap: 14px;
  }
  .deck {
    display: grid;
    grid-template-columns: 88px minmax(0, 1fr);
    gap: 10px 16px;
    text-align: left;
    align-items: center;
    padding: 18px;
  }
  .record {
    grid-row: 1 / 3;
    width: 100%;
    margin: 0;
  }
  .label {
    font-size: 1.25rem;
  }
  .now h2 {
    font-size: 1.15rem;
  }
  .lyric {
    grid-column: 2;
    margin: 0;
  }
  .lyric:empty {
    display: none;
  }
  .progress,
  .transport {
    grid-column: 1 / -1;
    margin: 0;
  }
  .transport .play {
    height: 46px;
    width: 46px;
  }
  .volume {
    display: none;
  }
  .library {
    padding: 4px 12px;
  }
  .songs {
    max-height: none;
  }
}

@media (max-width: 560px) {
  .sources {
    gap: 0 12px;
    font-size: 0.85rem;
  }
  .sources button {
    min-height: 44px;
  }
  .song {
    gap: 8px;
  }
  .song .art {
    flex-basis: 38px;
  }
  .song .provider {
    max-width: 5.5em;
    font-size: 0.72rem;
  }
  .song time,
  .action i {
    display: none;
  }
  .song .action {
    font-size: 0.82rem;
  }
  form button[type='submit'] {
    padding: 0 16px;
  }
}
</style>
