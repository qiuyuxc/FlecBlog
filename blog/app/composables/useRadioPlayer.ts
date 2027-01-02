import { useEventListener, useMediaControls } from '@vueuse/core';
import type { LyricLine, RadioTrack } from '~~/types/music';
import { fetchLrc } from './useMeting';

/** 点歌队列只在当前页面生效，和悬浮播放器共用发声权。 */
export function useRadioPlayer() {
  const audio = ref<HTMLAudioElement | null>(null);
  const queue = ref<RadioTrack[]>([]);
  const index = ref(0);
  const current = computed(() => queue.value[index.value]);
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
  useEventListener(audio, 'ended', () => playAt(index.value + 1));
  useEventListener(audio, 'loadedmetadata', loadLyrics);
  useEventListener(audio, 'error', () => {
    if (audio.value?.error) onError();
  });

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
    if (!queue.value.some(item => item.key === track.key)) queue.value.push(track);
  }

  function requestTrack(track: RadioTrack) {
    const position = queue.value.findIndex(item => item.key === track.key);
    if (position === -1) {
      // 尚未开始播放时，保留已排队的第一首作为下一首。
      const insertAt = audio.value?.src ? index.value + 1 : index.value;
      queue.value.splice(insertAt, 0, track);
      playAt(insertAt);
      return;
    }
    // 重新搜索可以取得新的播放凭证。
    queue.value[position] = track;
    if (position === index.value) toggle();
    else playAt(position);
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
    const resume = audio.value && !audio.value.paused;
    queue.value.splice(position, 1);
    if (position < index.value) index.value--;
    else if (position === index.value) {
      resetAudio();
      index.value = Math.max(0, Math.min(position, queue.value.length - 1));
      if (resume && position < queue.value.length) playAt(position);
    }
  }

  onBeforeUnmount(resetAudio);

  return {
    audio,
    queue,
    current,
    index,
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
