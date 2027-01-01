import type {
  LoginParams,
  LoginChallenge,
  LoginResponse,
  RegisterParams,
  RegisterResponse,
  ForgotPasswordParams,
  ResetPasswordParams,
} from '../../../types/auth';
import { createApi } from './createApi';

const authApi = createApi<LoginResponse>('/auth');

/** 用户登录 */
export const login = async (data: LoginParams) => {
  return authApi.post<LoginResponse | LoginChallenge>('/login', data);
};

export const completeLogin = (challenge: string, code: string) => {
  return authApi.post<LoginResponse>('/complete', { challenge, code });
};

/** 用户注册 */
export const register = async (data: RegisterParams) => {
  return authApi.post<RegisterResponse>('/register', data);
};

/** 发送注册验证码 */
export const sendRegistrationCode = async (email: string) => {
  await authApi.post('/register/code', { email });
};

/** 忘记密码 */
export const forgotPassword = async (data: ForgotPasswordParams) => {
  await authApi.post('/forgot-password', data);
};

/** 重置密码 */
export const resetPassword = async (data: ResetPasswordParams) => {
  await authApi.post('/reset-password', data);
};

/** 获取微信登录二维码 */
export const getWechatQrcode = async (): Promise<{ blob: Blob; scene: string }> => {
  const apiUrl = useRuntimeConfig().public.apiUrl as string;
  const resp = await $fetch.raw(`${apiUrl}/auth/wechat/qrcode`, { responseType: 'blob' });
  return { blob: resp._data as Blob, scene: resp.headers.get('X-Scene') || '' };
};

/** 查询微信扫码状态 */
export const getWechatScene = async (scene: string) => {
  return authApi.get<{ status: string; access_token?: string; challenge?: string }>(
    `/wechat/scene/${scene}`
  );
};

/** 登出（通知后端清除 session） */
export const logout = async () => {
  await authApi.post('/logout');
};

/** 获取 OAuth 登录跳转地址 */
export const getOAuthUrl = (provider: string, redirect: string) => {
  const config = useRuntimeConfig();
  return `${config.public.apiUrl}/auth/${provider}?redirect=${encodeURIComponent(redirect)}`;
};
