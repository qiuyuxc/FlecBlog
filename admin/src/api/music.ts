import request from '@/utils/request';

const endpoint = '/admin/music/netease';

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

export function getMusicStatus(): Promise<MusicStatus> {
  return request.get(endpoint);
}

export function createMusicQR(): Promise<MusicQR> {
  return request.post(`${endpoint}/qr`);
}

export function checkMusicQR(id: string): Promise<{
  state: 'waiting' | 'scanned' | 'connected' | 'expired';
}> {
  return request.post(`${endpoint}/qr/check`, { id });
}

export function revokeMusic(pending?: string): Promise<{ logged_out: boolean }> {
  return request.delete(endpoint, { params: { pending } });
}
