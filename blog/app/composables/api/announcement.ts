import type { PaginationData } from '~~/types/request';
import { createApi } from './createApi';

interface AnnouncementSummary {
  id: number;
  title: string;
  published_at: string;
}

interface Announcement extends AnnouncementSummary {
  content: string;
}

const announcements = createApi<Announcement>('/announcements');

export function getAnnouncementList(page: number, pageSize: number) {
  return announcements.get<PaginationData<AnnouncementSummary>>('', {
    page,
    page_size: pageSize,
    summary: true,
  });
}

export function getAnnouncement(id: number) {
  return announcements.getOne(id);
}
