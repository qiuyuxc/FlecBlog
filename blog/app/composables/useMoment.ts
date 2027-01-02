import type { MusicSource, AudioTrack } from '../../types/music';
import { getMoments } from './api/moment';

/** 分页获取动态，首页轮播和动态页分别缓存。 */
export function useMomentList(
  pageSize: MaybeRefOrGetter<number>,
  options: {
    page?: MaybeRefOrGetter<number>;
    withComments?: boolean;
    id?: MaybeRefOrGetter<number | undefined>;
  } = {}
) {
  const params = computed(() => ({
    page: toValue(options.page) ?? 1,
    page_size: toValue(pageSize),
    with_comments: options.withComments,
    id: toValue(options.id),
  }));
  const key = computed(() => `moments:${JSON.stringify(params.value)}`);
  return useAsyncData(key, () => getMoments(params.value), { dedupe: 'defer' });
}

/**
 * 动态音乐播放器状态管理
 * @param music - 音乐数据 { server, type, id }，支持 ref / computed / getter
 * @returns tracks - 音轨列表
 * @returns loading / error - 加载状态
 * @returns load - 加载音乐
 * @returns fetchLyrics(lrc) - 解析歌词
 */
export function useMusic(music: MaybeRefOrGetter<MusicSource>, momentId: number) {
  const { fetchTracks, fetchLyrics } = useMeting();

  const tracks = ref<AudioTrack[]>([]);
  const loading = ref(true);
  const error = ref(false);

  const load = async () => {
    loading.value = true;
    try {
      tracks.value = await fetchTracks(toValue(music), momentId);
      error.value = tracks.value.length === 0;
    } catch {
      error.value = true;
    } finally {
      loading.value = false;
    }
  };

  return { tracks, loading, error, load, fetchLyrics };
}
