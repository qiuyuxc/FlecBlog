import { t } from '@/utils/i18n';

export const oauthProviders = [
  { id: 'feishu', name: t('security.feishu'), icon: 'ri-building-2-fill' },
  { id: 'github', name: 'GitHub', icon: 'ri-github-fill' },
  { id: 'gitee', name: 'Gitee', icon: 'ri-gitee-fill' },
  { id: 'google', name: 'Google', icon: 'ri-google-fill' },
  { id: 'qq', name: 'QQ', icon: 'ri-qq-fill' },
  { id: 'microsoft', name: 'Microsoft', icon: 'ri-microsoft-fill' },
  { id: 'oidc', name: 'OIDC', icon: 'ri-door-open-fill' },
] as const;
