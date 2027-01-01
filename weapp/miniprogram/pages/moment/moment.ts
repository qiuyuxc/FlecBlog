/**
 * 动态页面
 * 展示动态列表，支持下拉刷新和手动翻页
 */

import type { MomentListItem } from '../../types';
import { getMoments } from '../../api/moment';
import { formatRelativeTime } from '../../utils/format';

const pageSize = 12;

interface MomentDisplay extends MomentListItem {
  formattedTime: string;
}

Page({
  data: {
    moments: [] as MomentDisplay[],
    loading: false,
    page: 1,
    totalPages: 0,
    error: '',
  },

  onLoad() {
    this.loadPage(1);
  },

  async loadPage(page: number) {
    if (this.data.loading) return;
    this.setData({ loading: true, error: '' });

    try {
      let result = await getMoments({ page, page_size: pageSize });
      // 翻页前若最后几条动态已下架，回到仍有内容的页码。
      if (page > 1 && !result.list.length) {
        page = Math.max(1, Math.ceil(result.total / pageSize));
        result = await getMoments({ page, page_size: pageSize });
      }
      const moments = result.list.map(item => ({
        ...item,
        formattedTime: formatRelativeTime(item.publish_time),
      }));
      const pageChanged = page !== this.data.page;
      this.setData({
        moments,
        page,
        totalPages: Math.ceil(result.total / pageSize),
        loading: false,
      }, () => {
        if (pageChanged) wx.pageScrollTo({ scrollTop: 0, duration: 0 });
      });
    } catch (error) {
      const errorMsg = error instanceof Error ? '加载失败' : '请求失败';
      this.setData({ loading: false, error: errorMsg });
      wx.showToast({ title: errorMsg, icon: 'none' });
    }
  },

  previousPage() {
    if (this.data.page > 1) this.loadPage(this.data.page - 1);
  },

  nextPage() {
    if (this.data.page < this.data.totalPages) this.loadPage(this.data.page + 1);
  },

  onPullDownRefresh() {
    this.loadPage(1).finally(() => {
      wx.stopPullDownRefresh();
    });
  },

  onRefresh() {
    this.loadPage(1);
  },

  onImageTap(e: any) {
    const { images, current } = e.currentTarget.dataset;
    if (images && images.length > 0) {
      wx.previewImage({
        current: current || images[0],
        urls: images,
      });
    }
  },

  onCopyUrl(e: any) {
    const { url } = e.currentTarget.dataset;
    if (url) {
      wx.setClipboardData({
        data: url,
        success: () => {
          wx.showToast({ title: '链接已复制', icon: 'success' });
        },
      });
    }
  },

  onShareAppMessage() {
    return { title: '动态' };
  },

  onShareTimeline() {
    return { title: '动态' };
  },
});
