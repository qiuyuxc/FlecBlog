import request from '@/utils/request';
import type {
  LoginParams,
  LoginChallenge,
  LoginResponse,
  TwoFactorSetup,
  User,
  UserListData,
  UserListQuery,
  CreateUserRequest,
  UpdateUserRequest,
} from '@/types/user';

export function login(data: LoginParams): Promise<LoginResponse | LoginChallenge> {
  return request.post('/auth/login', data, { params: { target: 'admin' } });
}

export function completeLogin(challenge: string, code: string): Promise<LoginResponse> {
  return request.post('/auth/complete', { challenge, code }, { params: { target: 'admin' } });
}

export function getAdminProviders(): Promise<string[]> {
  return request.get('/auth/admin/providers');
}

export function oauthLoginUrl(provider: string): string {
  return request.getUri({ url: `/auth/${provider}`, params: { target: 'admin' } });
}

export function bindOAuth(provider: string): Promise<{ url: string }> {
  return request.post(`/user/oauth/${provider}`);
}

export function unbindOAuth(provider: string): Promise<void> {
  return request.delete(`/user/oauth/${provider}`);
}

export function setupTwoFactor(): Promise<TwoFactorSetup> {
  return request.post('/user/2fa/setup', {});
}

export function enableTwoFactor(
  code: string,
  setupToken: string,
  password: string
): Promise<LoginResponse> {
  return request.post('/user/2fa/enable', { code, setup_token: setupToken, password });
}

export function disableTwoFactor(code: string): Promise<LoginResponse> {
  return request.post('/user/2fa/disable', { code });
}

/**
 * 获取当前登录用户信息
 * @returns Promise<User>
 */
export function getProfile(): Promise<User> {
  return request.get('/admin/profile');
}

/**
 * 用户登出
 * @returns Promise<void>
 */
export function logout(): Promise<void> {
  return request.post('/auth/logout');
}

/**
 * 获取用户列表
 * @param params 查询参数
 * @returns Promise<UserListData>
 */
export function getUsers(params: UserListQuery): Promise<UserListData> {
  return request.get('/admin/users', { params });
}

/**
 * 删除用户
 * @param id 用户ID
 * @returns Promise<void>
 */
export function deleteUser(id: number): Promise<void> {
  return request.delete(`/admin/users/${id}`);
}

export function restoreUser(id: number, email?: string): Promise<void> {
  return request.post(`/admin/users/${id}/restore`, { email });
}

export function releaseUserEmail(id: number): Promise<void> {
  return request.post(`/admin/users/${id}/release-email`);
}

export function purgeUser(id: number): Promise<void> {
  return request.delete(`/admin/users/${id}/permanent`);
}

/**
 * 创建用户
 * @param data 用户数据
 * @returns Promise<User>
 */
export function createUser(data: CreateUserRequest): Promise<User> {
  return request.post('/admin/users', data);
}

/**
 * 更新用户
 * @param id 用户ID
 * @param data 更新数据
 * @returns Promise<User>
 */
export function updateUser(id: number, data: UpdateUserRequest): Promise<User> {
  return request.put(`/admin/users/${id}`, data);
}
