package dto

// ============ 通用验证请求 ============

// RegistrationCodeRequest 发送邮箱注册验证码
type RegistrationCodeRequest struct {
	Email string `json:"email" binding:"required,email,max=100"`
}

// ForgotPasswordRequest 忘记密码请求
type ForgotPasswordRequest struct {
	Email string `json:"email" binding:"required,email"`
}

// ResetPasswordRequest 重置密码请求
type ResetPasswordRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Code     string `json:"code" binding:"required,len=6"`
	Password string `json:"password" binding:"required,min=6,max=20"`
}
