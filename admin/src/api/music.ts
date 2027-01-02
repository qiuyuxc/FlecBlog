import request from '@/utils/request';

export type MusicProvider = 'netease' | 'kugou';

const endpoint = (provider: MusicProvider) => `/admin/music/${provider}`;

export interface MusicStatus {
  enabled: boolean;
  connected: boolean;
  unavailable?: boolean;
  nickname?: string;
  vip: boolean;
}

export interface MusicQR {
  id: string;
  qr_code: string;
  expires_in: number;
}

export function getMusicStatus(provider: MusicProvider): Promise<MusicStatus> {
  return request.get(endpoint(provider), { timeout: 35000 });
}

export function createMusicQR(provider: MusicProvider): Promise<MusicQR> {
  return request.post(`${endpoint(provider)}/qr`, {}, { timeout: 35000 });
}

export function checkMusicQR(
  provider: MusicProvider,
  id: string
): Promise<{
  state: 'waiting' | 'scanned' | 'connected' | 'expired';
}> {
  // 酷狗确认扫码后还要初始化设备、查询用户和会员，每次网关请求最多 15 秒。
  return request.post(`${endpoint(provider)}/qr/check`, { id }, { timeout: 65000 });
}

export function revokeMusic(
  provider: MusicProvider,
  pending?: string
): Promise<{ logged_out: boolean }> {
  return request.delete(endpoint(provider), { params: { pending } });
}
