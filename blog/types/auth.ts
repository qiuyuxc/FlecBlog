import type { UserInfo } from './user';

/** 登录请求参数 */
export interface LoginParams {
  email: string;
  password: string;
}

/** 登录响应数据 */
export interface LoginResponse {
  access_token: string;
  user: UserInfo;
  recovery_codes?: string[];
}

export interface LoginChallenge {
  challenge: string;
  two_factor_required: true;
}

export interface TwoFactorSetup {
  qr_code: string;
  secret: string;
  setup_token: string;
  password_required: boolean;
}

/** 注册请求参数 */
export interface RegisterParams {
  email: string;
  code?: string;
  nickname: string;
  password: string;
  website?: string;
}

/** 注册响应数据 */
export interface RegisterResponse {
  access_token: string;
  user: UserInfo;
}

/** 忘记密码请求参数 */
export interface ForgotPasswordParams {
  email: string;
}

/** 重置密码请求参数 */
export interface ResetPasswordParams {
  email: string;
  code: string;
  password: string;
}
