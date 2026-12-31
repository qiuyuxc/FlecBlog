import request from '@/utils/request';

export interface LinkInput {
  title: string;
  path: string;
  target_url: string;
  enabled: boolean;
}

export interface LinkRow extends LinkInput {
  id: number;
  redirect_count: number;
}

const endpoint = '/admin/links';

export function listLinks(page: number, size: number): Promise<{ list: LinkRow[]; total: number }> {
  return request.get(endpoint, { params: { page, page_size: size } });
}

export function saveLink(input: LinkInput, id?: number) {
  return id ? request.put(`${endpoint}/${id}`, input) : request.post(endpoint, input);
}

export function setLinkEnabled(id: number, enabled: boolean) {
  return request.patch(`${endpoint}/${id}`, { enabled });
}

export function deleteLink(id: number) {
  return request.delete(`${endpoint}/${id}`);
}
