// 系统设置页各配置分组的表单类型

// BasicForm 基础配置表单
export interface BasicForm {
  author: string;
  author_email: string;
  author_desc: string;
  home_url: string;
  author_avatar: string;
  icp: string;
  police_record: string;
  admin_url: string;
  blog_url: string;
  title: string;
  subtitle: string;
  description: string;
  keywords: string;
  favicon: string;
  established: string;
  custom_head: string;
  custom_body: string;
  emojis: string;
  meting_api: string;
  cravatar_url: string;
  ip_api_url: string;
  cover_maker_api: string;
  worker_proxy: string;
  site_language: string;
  site_timezone: string;
  comment_require_login: string;
  show_visit_stats: string;
  allow_email_registration: string;
  require_email_verification: string;
  allow_oauth_registration: string;
  uptime_kuma_url: string;
}

// AdminForm 管理端配置表单
export interface AdminForm {
  admin_title: string;
  admin_favicon: string;
}

// NotificationForm 通知配置表单
export interface NotificationForm {
  email_host: string;
  email_port: string;
  email_secure: string;
  email_username: string;
  email_from: string;
  email_password: string;
  feishu_webhook_url: string;
  feishu_secret: string;
  telegram_bot_token: string;
  telegram_chat_id: string;
}

// UploadForm 上传配置表单
export interface UploadForm {
  storage_type: string;
  max_file_size: number;
  trash_retention_days: number;
  path_pattern: string;
  access_key: string;
  secret_key: string;
  region: string;
  bucket: string;
  endpoint: string;
  domain: string;
  use_ssl: boolean;
}

// AIForm AI 配置表单
export interface AIForm {
  base_url: string;
  api_key: string;
  model: string;
  summary_prompt: string;
  ai_summary_prompt: string;
  title_prompt: string;
  mcp_secret: string;
}

// OAuthForm OAuth 配置表单
export interface OAuthForm {
  admin_providers: string;
  'feishu.enabled': string;
  'feishu.frontend_enabled': string;
  'feishu.frontend_hint': string;
  'feishu.app_id': string;
  'feishu.app_secret': string;
  'feishu.tenant_key': string;
  'feishu.redirect_url': string;
  'github.enabled': string;
  'github.client_id': string;
  'github.client_secret': string;
  'github.redirect_url': string;
  'gitee.enabled': string;
  'gitee.client_id': string;
  'gitee.client_secret': string;
  'gitee.redirect_url': string;
  'google.enabled': string;
  'google.client_id': string;
  'google.client_secret': string;
  'google.redirect_url': string;
  'qq.enabled': string;
  'qq.client_id': string;
  'qq.client_secret': string;
  'qq.redirect_url': string;
  'microsoft.enabled': string;
  'microsoft.client_id': string;
  'microsoft.client_secret': string;
  'microsoft.redirect_url': string;
  'wechat.enabled': string;
  'wechat.appid': string;
  'wechat.secret': string;
  'oidc.enabled': string;
  'oidc_provider.enabled': string;
  'oidc.icon': string;
  'oidc.issuer_url': string;
  'oidc.client_id': string;
  'oidc.client_secret': string;
  'oidc.redirect_url': string;
}
