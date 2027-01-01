import type {
  UserInfo,
  UpdateProfileParams,
  ChangePasswordParams,
  DeactivateAccountParams,
} from '../../../types/user';
import type { LoginResponse, TwoFactorSetup } from '../../../types/auth';
import { createApi } from './createApi';

const userApi = createApi<UserInfo>('/user');

/** 获取当前用户信息 */
export const getUserProfile = async () => {
  return userApi.get<UserInfo>('/profile');
};

/** 更新用户资料 */
export const updateUserProfile = async (data: UpdateProfileParams) => {
  return userApi.patchRequest<UserInfo>('/profile', data);
};

/** 修改密码 */
export const changePassword = async (data: ChangePasswordParams) => {
  await userApi.put('/password', data);
};

/** 设置密码（OAuth 用户首次设置密码） */
export const setPassword = async (data: { password: string; confirm_password: string }) => {
  await userApi.post('/password', data);
};

/** 注销账户 */
export const deactivateAccount = async (data: DeactivateAccountParams) => {
  await userApi.deleteRequest('/deactivate', data);
};

export const bindOAuth = (provider: string) => userApi.post<{ url: string }>(`/oauth/${provider}`);

export const setupTwoFactor = () => userApi.post<TwoFactorSetup>('/2fa/setup', {});

export const enableTwoFactor = (code: string, setupToken: string, password: string) =>
  userApi.post<LoginResponse>('/2fa/enable', { code, setup_token: setupToken, password });

export const disableTwoFactor = (code: string) =>
  userApi.post<LoginResponse>('/2fa/disable', { code });

/** 解绑第三方账号 */
export const unbindOAuth = async (provider: string) => {
  await userApi.deleteRequest(`/oauth/${provider}`);
};
