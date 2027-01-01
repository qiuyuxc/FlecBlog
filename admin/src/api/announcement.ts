import request from '@/utils/request';

export interface AnnouncementInput {
  title: string;
  content: string;
  is_publish: boolean;
}

export interface Announcement extends AnnouncementInput {
  id: number;
  published_at: string | null;
  updated_at: string;
}

const endpoint = '/admin/announcements';

export function listAnnouncements(
  page: number,
  size: number
): Promise<{ list: Announcement[]; total: number }> {
  return request.get(endpoint, { params: { page, page_size: size } });
}

export function saveAnnouncement(input: AnnouncementInput, id?: number) {
  return id ? request.put(`${endpoint}/${id}`, input) : request.post(endpoint, input);
}

export function deleteAnnouncement(id: number) {
  return request.delete(`${endpoint}/${id}`);
}
