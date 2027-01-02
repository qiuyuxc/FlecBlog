import request from '@/utils/request';

interface DonationOrder {
  order_no: string;
  trade_no: string;
  amount_cents: number;
  pay_type: string;
  user_id: number | null;
  nickname: string;
  article_id: number | null;
  article_title: string;
  created_at: string;
  paid_at: string | null;
}

export interface DonationOrders {
  list: DonationOrder[];
  total: number;
  paid_count: number;
  paid_cents: number;
}

export function listOrders(params: {
  page: number;
  page_size: number;
  status: string;
  keyword: string;
}): Promise<DonationOrders> {
  return request.get('/admin/donations/orders', { params });
}
