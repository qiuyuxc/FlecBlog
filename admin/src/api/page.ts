import request from '@/utils/request';

export interface PageInput {
  title: string;
  path: string;
  html: string;
  enabled: boolean;
}

export interface PageRow extends Omit<PageInput, 'html'> {
  id: number;
  visitors: number;
  updated_at: string;
}

export function listPages(
  page: number,
  pageSize: number
): Promise<{ list: PageRow[]; total: number }> {
  return request.get('/admin/pages', { params: { page, page_size: pageSize } });
}

export function getPage(id: number): Promise<PageInput> {
  return request.get(`/admin/pages/${id}`);
}

export function savePage(input: PageInput, id?: number) {
  return id ? request.put(`/admin/pages/${id}`, input) : request.post('/admin/pages', input);
}

export function setPageEnabled(id: number, enabled: boolean) {
  return request.patch(`/admin/pages/${id}`, { enabled });
}

export function deletePage(id: number) {
  return request.delete(`/admin/pages/${id}`);
}
