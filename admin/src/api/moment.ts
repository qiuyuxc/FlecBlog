import request from '@/utils/request';
import type {
  Moment,
  MomentMusic,
  MomentListData,
  CreateMomentRequest,
  UpdateMomentRequest,
  MomentListQuery,
} from '@/types/moment';

export function searchMomentMusic(
  provider: string,
  keyword: string,
  signal: AbortSignal
): Promise<MomentMusic[]> {
  return request.post(
    '/admin/moments/music/search',
    { provider, keyword },
    { signal, timeout: 35000 }
  );
}

export function resolveMomentMusic(music: MomentMusic, signal: AbortSignal): Promise<MomentMusic> {
  const { server, type, id } = music;
  return request.post(
    '/admin/moments/music/resolve',
    { server, type, id },
    { signal, timeout: 35000 }
  );
}

/**
 * 获取动态列表
 * @param params 查询参数
 * @returns Promise<MomentListData>
 */
export function getMoments(params: MomentListQuery): Promise<MomentListData> {
  return request.get('/admin/moments', { params });
}

/**
 * 创建动态
 * @param data 动态数据
 * @returns Promise<Moment>
 */
export function createMoment(data: CreateMomentRequest): Promise<Moment> {
  return request.post('/admin/moments', data);
}

/**
 * 更新动态
 * @param id 动态ID
 * @param data 动态数据
 * @returns Promise<Moment>
 */
export function updateMoment(id: number, data: UpdateMomentRequest): Promise<Moment> {
  return request.put(`/admin/moments/${id}`, data);
}

/**
 * 删除动态
 * @param id 动态ID
 * @returns Promise<void>
 */
export function deleteMoment(id: number): Promise<void> {
  return request.delete(`/admin/moments/${id}`);
}
