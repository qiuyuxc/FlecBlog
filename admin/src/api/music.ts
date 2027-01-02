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
  return request.get(endpoint(provider), { timeout: 25000 });
}

export function createMusicQR(provider: MusicProvider): Promise<MusicQR> {
  return request.post(`${endpoint(provider)}/qr`, {}, { timeout: 25000 });
}

export function checkMusicQR(
  provider: MusicProvider,
  id: string
): Promise<{
  state: 'waiting' | 'scanned' | 'connected' | 'expired';
}> {
  // 扫码确认时服务端会继续校验账号和会员状态，每次上游请求最多 10 秒。
  return request.post(`${endpoint(provider)}/qr/check`, { id }, { timeout: 45000 });
}

export function revokeMusic(
  provider: MusicProvider,
  pending?: string
): Promise<{ logged_out: boolean }> {
  return request.delete(endpoint(provider), { params: { pending } });
}
