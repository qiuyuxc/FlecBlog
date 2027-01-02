import { createApi } from './createApi';

export interface Lottery {
  id: number;
  title: string;
  prize: string;
  description: string;
  winner_count: number;
  entry_count: number;
  joined: boolean;
  closed: boolean;
  won: boolean;
  winners: string[];
  draw_at: string | null;
  drawn_at: string | null;
}

const lotteries = createApi<Lottery>('/lotteries');

export const getLottery = (id: number) => lotteries.getOne(id);
export const joinLottery = (id: number) => lotteries.post<undefined>(`/${id}/join`);
