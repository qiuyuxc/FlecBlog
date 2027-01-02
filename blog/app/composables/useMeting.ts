import type { AudioTrack, LyricLine, MusicApiResponse, MusicSource } from '../../types/music';
import type { ApiResponse } from '../../types/request';

/** Meting API 兜底地址 */
const DEFAULT_METING_API = 'https://meting.flec.top/api';

/**
 * 解析 LRC 歌词文本为按时间升序的歌词行
 * @param lrcText - LRC 文本内容
 * @returns 歌词行数组，按时间升序排列
 */
function parseLyrics(lrcText: string): LyricLine[] {
  if (!lrcText) return [];
  const result: LyricLine[] = [];
  for (const line of lrcText.split('\n')) {
    const match = line.match(/\[(\d{2}):(\d{2})(?:\.(\d{2,3}))?\](.*)/);
    if (match && match[1] && match[2] && match[4]) {
      const text = match[4].trim();
      if (text) {
        const ms = match[3] ? parseInt(match[3].padEnd(3, '0')) : 0;
        result.push({ time: parseInt(match[1]) * 60 + parseInt(match[2]) + ms / 1000, text });
      }
    }
  }
  return result.sort((a, b) => a.time - b.time);
}

/**
 * 拉取并解析歌词，支持 LRC 文本或歌词文件 URL
 * @param lrc - LRC 文本内容或歌词文件 URL
 * @returns 歌词行数组，失败时返回空数组
 */
export async function fetchLrc(lrc: string): Promise<LyricLine[]> {
  if (!lrc) return [];
  try {
    const text = lrc.startsWith('http') ? await (await fetch(lrc)).text() : lrc;
    return parseLyrics(text);
  } catch {
    return [];
  }
}

/**
 * Meting 音乐源访问
 * @returns fetchTracks(source) - 拉取音轨列表
 * @returns fetchLyrics(lrc) - 拉取并解析歌词，支持 LRC 文本或歌词 URL
 */
export function useMeting() {
  const { basicConfig } = useSysConfig();
  const siteAPI = (useRuntimeConfig().public.apiUrl as string).replace(/\/+$/, '');

  const apiBase = computed(() => basicConfig.value.meting_api?.trim() || DEFAULT_METING_API);

  /**
   * 拉取音乐源对应的音轨列表
   * @param source - Meting 三元组 { server, type, id }
   * @throws 请求或解析失败时抛出
   */
  const fetchTracks = async (source: MusicSource, momentId?: number): Promise<AudioTrack[]> => {
    if (source.managed || (momentId !== undefined && source.server !== 'tencent')) {
      // 站内歌单和已发布动态均由服务端按当前配置查找，访客只指定动态 ID。
      const path = momentId === undefined ? '' : `moments/${momentId}/`;
      const base = new URL(`${siteAPI}/music/${path}`, window.location.origin).href;
      const res = await fetch(`${base}playlist`);
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      type Track = Pick<AudioTrack, 'name' | 'artist' | 'cover'> & { key: string };
      const { data } = (await res.json()) as ApiResponse<Track[]>;
      return (data ?? []).map(track => ({
        managed: true,
        name: track.name || $t('common.unknownSong'),
        artist: track.artist || $t('common.unknownArtist'),
        cover: track.cover,
        url: `${base}audio/${track.key}`,
        lrc: `${base}lyrics/${track.key}`,
      }));
    }
    const { server, type, id } = source;
    const endpoint = new URL(apiBase.value, window.location.origin);
    endpoint.searchParams.set('server', server);
    endpoint.searchParams.set('type', type);
    endpoint.searchParams.set('id', id);
    const res = await fetch(endpoint);
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const data = await res.json();
    const list = (Array.isArray(data) ? data : [data]) as MusicApiResponse[];
    return list
      .filter(item => !!item?.url)
      .map(item => ({
        name: item.name || item.title || $t('common.unknownSong'),
        artist: item.artist || item.author || $t('common.unknownArtist'),
        url: item.url,
        cover: item.pic || item.cover || '',
        lrc: item.lrc || '',
      }));
  };

  return { fetchTracks, fetchLyrics: fetchLrc };
}
