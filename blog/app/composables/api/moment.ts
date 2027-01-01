import type { Moment } from '../../../types/moment';
import type { PaginationQuery } from '../../../types/request';
import { createApi } from './createApi';

const momentApi = createApi<Moment>('/moments');

/** 获取动态列表 */
export const getMoments = async (
  params: PaginationQuery & { with_comments?: boolean; id?: number } = {}
) => {
  return momentApi.getList(params);
};

export async function setMomentLiked(id: number, liked: boolean) {
  const path = `/${id}/like`;
  if (liked) await momentApi.put(path);
  else await momentApi.deleteRequest(path);
}
