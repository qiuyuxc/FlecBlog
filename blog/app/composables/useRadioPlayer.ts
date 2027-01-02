import { useCycleList, useEventListener, useMediaControls } from '@vueuse/core';
import type { LyricLine, RadioTrack } from '~~/types/music';
import { fetchLrc } from './useMeting';

/** 点歌队列只在当前页面生效，和悬浮播放器共用发声权。 */
export function useRadioPlayer() {
  const audio = ref<HTMLAudioElement | null>(null);
  const queue = ref<RadioTrack[]>([]);
  const index = ref(0);
  const current = computed(() => queue.value[index.value]);
  const { state: repeat, next: cycleRepeat } = useCycleList(['off', 'all', 'one'] as const);
  // 随机顺序独立于点歌列表，上一首可以沿原来的播放顺序返回。
  const shuffleOrder = ref<string[] | null>(null);
  const shuffled = computed(() => shuffleOrder.value !== null);
  const order = computed(() => shuffleOrder.value ?? queue.value.map(track => track.key));
  const cursor = computed(() => (current.value ? order.value.indexOf(current.value.key) : -1));
  const previousIndex = computed(() => adjacentIndex(-1));
  const nextIndex = computed(() => adjacentIndex(1));
  const { currentTime, duration, volume, playing: mediaPlaying } = useMediaControls(audio);
  const { claim, release } = usePlaybackSlot('radio', () => audio.value?.pause());
  const loading = ref(false);
  const failed = ref(false);
  const playing = computed(() => mediaPlaying.value && !failed.value);
  const lyrics = ref<LyricLine[]>([]);
  const lyric = computed(() => lyrics.value.findLast(line => line.time <= currentTime.value)?.text);
  const length = computed(() => (Number.isFinite(duration.value) ? duration.value : 0));

  const loadLyrics = async () => {
    const url = current.value?.lrc;
    if (!url) return;
    const lines = await fetchLrc(url);
    if (current.value?.lrc === url) lyrics.value = lines;
  };

  function onPause() {
    if (!audio.value?.paused) return;
    loading.value = false;
    release();
  }

  function onError() {
    audio.value?.pause();
    onPause();
    failed.value = true;
  }

  useEventListener(audio, 'play', claim);
  useEventListener(audio, 'playing', () => {
    loading.value = false;
  });
  useEventListener(audio, 'waiting', () => {
    loading.value = !audio.value?.paused;
  });
  useEventListener(audio, 'pause', onPause);
  useEventListener(audio, 'ended', () => {
    if (repeat.value === 'one' || (repeat.value === 'all' && queue.value.length === 1)) {
      playAt(index.value);
    } else {
      playAt(nextIndex.value);
    }
  });
  useEventListener(audio, 'loadedmetadata', loadLyrics);
  useEventListener(audio, 'error', () => {
    if (audio.value?.error) onError();
  });

  function adjacentIndex(step: -1 | 1) {
    const count = order.value.length;
    if (count < 2) return -1;
    let position = cursor.value + step;
    if (repeat.value === 'all') position = (position + count) % count;
    const key = order.value[position];
    return queue.value.findIndex(track => track.key === key);
  }

  function toggleShuffle() {
    if (shuffleOrder.value) {
      shuffleOrder.value = null;
      return;
    }
    const keys = queue.value.map(track => track.key);
    const [active] = keys.splice(index.value, 1);
    for (let i = keys.length - 1; i > 0; i--) {
      const j = Math.floor(Math.random() * (i + 1));
      [keys[i], keys[j]] = [keys[j]!, keys[i]!];
    }
    if (active) keys.unshift(active);
    shuffleOrder.value = keys;
  }

  function playAt(position: number) {
    const track = queue.value[position];
    const el = audio.value;
    if (!track || !el) return;
    index.value = position;
    if (el.src !== track.url || el.error) {
      lyrics.value = [];
      duration.value = 0;
      el.src = track.url;
      el.load();
    } else if (el.ended) {
      el.currentTime = 0;
    }
    failed.value = false;
    loading.value = true;
    el.play().catch((error: DOMException) => {
      if (el.src !== track.url || error.name === 'AbortError') return;
      if (error.name === 'NotAllowedError') onPause();
      else onError();
    });
  }

  function toggle() {
    if (audio.value && !audio.value.paused) audio.value.pause();
    else playAt(index.value);
  }

  function enqueue(track: RadioTrack) {
    if (queue.value.some(item => item.key === track.key)) return;
    if (shuffleOrder.value) {
      const first = cursor.value + 1;
      const slot = first + Math.floor(Math.random() * (queue.value.length - first + 1));
      shuffleOrder.value.splice(slot, 0, track.key);
    }
    queue.value.push(track);
  }

  function requestTrack(track: RadioTrack) {
    const position = queue.value.findIndex(item => item.key === track.key);
    if (position === -1) {
      // 尚未开始播放时，保留已排队的第一首作为下一首。
      const insertAt = audio.value?.src ? index.value + 1 : index.value;
      shuffleOrder.value?.splice(audio.value?.src ? cursor.value + 1 : 0, 0, track.key);
      queue.value.splice(insertAt, 0, track);
      playAt(insertAt);
      return;
    }
    // 重新搜索可以取得新的播放凭证。
    queue.value[position] = track;
    if (position === index.value) {
      toggle();
      return;
    }
    if (shuffleOrder.value) {
      // 点播已排队的歌曲时，保留后面还没听过的歌。
      shuffleOrder.value = shuffleOrder.value.filter(key => key !== track.key);
      shuffleOrder.value.splice(audio.value?.src ? cursor.value + 1 : 0, 0, track.key);
    }
    playAt(position);
  }

  function resetAudio() {
    const el = audio.value;
    if (!el) return;
    el.pause();
    el.removeAttribute('src');
    el.load();
    lyrics.value = [];
    duration.value = 0;
    failed.value = false;
    onPause();
  }

  function remove(position: number) {
    const track = queue.value[position];
    if (!track) return;
    const resume = audio.value && !audio.value.paused;
    const next = nextIndex.value;
    const replacement = next >= 0 ? next : previousIndex.value;
    shuffleOrder.value = shuffleOrder.value?.filter(key => key !== track.key) ?? null;
    queue.value.splice(position, 1);
    if (position < index.value) index.value--;
    else if (position === index.value) {
      resetAudio();
      index.value = Math.max(0, replacement > position ? replacement - 1 : replacement);
      if (resume && next >= 0) playAt(index.value);
    }
  }

  onBeforeUnmount(resetAudio);

  return {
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
  };
}
