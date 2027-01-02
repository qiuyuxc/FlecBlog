import request from '@/utils/request';

export interface LotteryInput {
  title: string;
  description: string;
  prize: string;
  winner_count: number;
  draw_at: string | null;
  is_publish: boolean;
}

export interface Lottery extends LotteryInput {
  id: number;
  entry_count: number;
  drawn_at: string | null;
}

export interface LotteryEntry {
  user_id: number | null;
  nickname: string;
  joined_at: string;
  is_winner: boolean;
}

const endpoint = '/admin/lotteries';

export function listLotteries(
  page: number,
  size: number,
  filters?: { keyword: string; published_only: boolean }
): Promise<{ list: Lottery[]; total: number }> {
  return request.get(endpoint, { params: { page, page_size: size, ...filters } });
}

export function saveLottery(input: LotteryInput, id?: number) {
  return id ? request.put(`${endpoint}/${id}`, input) : request.post(endpoint, input);
}

export function deleteLottery(id: number) {
  return request.delete(`${endpoint}/${id}`);
}

export function drawLottery(id: number) {
  return request.post(`${endpoint}/${id}/draw`);
}

export function listEntries(
  id: number,
  page: number
): Promise<{ list: LotteryEntry[]; total: number }> {
  return request.get(`${endpoint}/${id}/entries`, { params: { page, page_size: 20 } });
}

export const lotteryBlock = (id: number) => `:::lottery ${id} :::`;
