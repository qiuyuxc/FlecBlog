import { t } from '@/utils/i18n';

export const oauthProviders = [
  { id: 'github', name: 'GitHub', icon: 'ri-github-fill' },
  { id: 'gitee', name: 'Gitee', icon: 'ri-gitee-fill' },
  { id: 'google', name: 'Google', icon: 'ri-google-fill' },
  { id: 'qq', name: 'QQ', icon: 'ri-qq-fill' },
  { id: 'microsoft', name: 'Microsoft', icon: 'ri-microsoft-fill' },
  { id: 'oidc', name: 'OIDC', icon: 'ri-door-open-fill' },
  { id: 'feishu', name: t('security.feishu'), icon: 'feishu-icon' },
] as const;
