package router

import (
	"flec_blog/api/middleware"
	v1 "flec_blog/api/v1"
	"flec_blog/api/v1/feeds"
	"flec_blog/config"
	"flec_blog/internal/repository"
	"flec_blog/internal/service"
	"flec_blog/pkg/database"
	"flec_blog/pkg/email"
	"flec_blog/pkg/logsetup"
	"flec_blog/pkg/mcp"
	"flec_blog/pkg/notification"
	"flec_blog/pkg/scheduler"
	"flec_blog/pkg/upload"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

// 内网IP白名单，用于本地服务间调用鉴权
var internalCIDRs = []string{"127.0.0.1/32", "::1/128", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"}

// InitRouter 初始化路由与调度器
func InitRouter(db *database.Database, conf *config.Config) (*gin.Engine, *scheduler.Scheduler) {
	// 设置为 release 模式
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	// 配置代理信任
	_ = r.SetTrustedProxies(internalCIDRs)

	// 初始化仓库
	articleRepo := repository.NewArticleRepository(db.DB)
	userRepo := repository.NewUserRepository(db.DB)
	categoryRepo := repository.NewCategoryRepository(db.DB)
	tagRepo := repository.NewTagRepository(db.DB)
	commentRepo := repository.NewCommentRepository(db.DB)
	fileRepo := repository.NewFileRepository(db.DB)
	verificationRepo := repository.NewVerificationRepository(db.DB)
	statsRepo := repository.NewStatsRepository(db.DB)
	friendRepo := repository.NewFriendRepository(db.DB)
	momentRepo := repository.NewMomentRepository(db.DB)
	notificationRepo := repository.NewNotificationRepository(db.DB)
	feedbackRepo := repository.NewFeedbackRepository(db.DB)
	subscriberRepo := repository.NewSubscriberRepository(db.DB)
	rssFeedRepo := repository.NewRssFeedRepository(db.DB)
	themeRepo := repository.NewThemeRepository(db.DB)
	pageRepo := repository.NewPageRepository(db.DB)

	// 初始化上传系统
	uploadManager := upload.InitializeUploadSystem(conf)

	// 使用中间件
	r.Use(middleware.Recovery())              // 错误恢复
	r.Use(middleware.CORS(conf))              // CORS跨域
	r.Use(middleware.RequestLogger())         // 请求日志
	r.Use(middleware.RateLimit(500, 1, "ip")) // 全局IP限流: 500次/分钟

	// 注册本地静态文件服务
	r.Group("", middleware.CacheUploadedImages).Static("/uploads", "/app/data/uploads")

	// 根路径欢迎页面
	r.GET("/", func(c *gin.Context) { c.String(200, "Flec-Server 运行成功") })

	// Swagger API文档
	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	fileService := service.NewFileService(fileRepo, uploadManager)

	// 初始化服务
	settingService := service.NewSettingService(db.DB)
	settingService.SetConfig(conf)
	emailClient := email.Initialize(settingService.EmailConfig)
	notificationSvc := notification.NewService(emailClient, conf)
	userService := service.NewUserService(userRepo, fileService, conf, settingService)
	verificationService := service.NewVerificationService(verificationRepo, userRepo, emailClient, settingService)
	articleService := service.NewArticleService(articleRepo, tagRepo, categoryRepo, commentRepo, fileService, db.DB)
	tagService := service.NewTagService(tagRepo, articleRepo)
	categoryService := service.NewCategoryService(categoryRepo, articleRepo)
	notificationService := service.NewNotificationService(notificationRepo, notificationSvc)
	lotteryService := service.NewLotteryService(db.DB)
	commentService := service.NewCommentService(commentRepo, articleRepo, userRepo, notificationService, fileService)
	friendService := service.NewFriendService(friendRepo, fileService, notificationService)
	momentService := service.NewMomentService(momentRepo, fileService, commentRepo)
	themeService := service.NewThemeService(themeRepo, fileService)
	feedbackService := service.NewFeedbackService(feedbackRepo, notificationService, fileService)
	subscriberService := service.NewSubscriberService(subscriberRepo, emailClient, conf)
	rssFeedService := service.NewRssFeedService(rssFeedRepo, notificationService)
	systemService := service.NewSystemService(db.DB, uploadManager, emailClient, notificationService)
	statsService := service.NewStatsService(statsRepo, settingService)
	settingService.SetFileService(fileService)             // 设置文件服务，用于文件状态管理
	friendService.SetRssFeedService(rssFeedService)        // 友链变动后失效友圈缓存
	articleService.SetSubscriberService(subscriberService) // 设置订阅服务，用于文章推送
	systemService.StartRegistration()

	// 初始化并启动定时任务调度器
	s := initScheduler(fileService, userService, verificationService, rssFeedService, friendService, articleService, lotteryService)

	// 站点时区变更后异步重建调度器，避免等待运行中的任务阻塞配置保存
	settingService.SetOnTimezoneChange(func() {
		go func() {
			defer logsetup.Recover("重建调度器")
			s.ReloadTimezone()
		}()
	})

	// 初始化控制器
	userController := v1.NewUserController(userService, verificationService, settingService)
	captcha := &v1.CaptchaController{Settings: settingService, Captcha: service.NewCaptchaService(db.DB)}
	oidc := &v1.OIDCController{Provider: service.NewOIDCProvider(db.DB)}
	articleController := v1.NewArticleController(articleService)
	categoryController := v1.NewCategoryController(categoryService)
	tagController := v1.NewTagController(tagService)
	commentController := v1.NewCommentController(commentService)
	fileController := v1.NewFileController(fileService)
	statsHandler := v1.NewStatsHandler(statsService)
	pageController := &v1.PageController{Pages: pageRepo, Stats: statsService}
	announcementController := &v1.AnnouncementController{Announcements: repository.NewAnnouncementRepository(db.DB)}
	linkController := &v1.PageController{Pages: repository.NewLinkRepository(db.DB), Config: conf}
	friendController := v1.NewFriendController(friendService)
	momentController := v1.NewMomentController(momentService)
	themeHandler := v1.NewThemeHandler(themeService)
	epay := &v1.EPayController{Payments: service.NewEPayService(db.DB, settingService, notificationService)}
	lottery := &v1.LotteryController{Lotteries: lotteryService}
	medal := &v1.MedalController{Medals: repository.NewMedalRepository(db.DB)}
	musicService := service.NewMusicService(db.DB, settingService, conf)
	music := &v1.MusicController{Music: musicService}
	notificationController := v1.NewNotificationController(notificationService)
	feedbackHandler := v1.NewFeedbackHandler(feedbackService)
	subscriberHandler := v1.NewSubscriberHandler(subscriberService)
	settingController := v1.NewSettingController(settingService, db.DB, uploadManager)
	systemController := v1.NewSystemController(systemService)
	atomController := feeds.NewAtomController(articleService, conf)
	rssController := feeds.NewRSSController(articleService, conf)
	toolsHandler := v1.NewToolsController()
	aiController := v1.NewAIController(settingService)
	rssFeedController := v1.NewRssFeedController(rssFeedService)

	// MCP 接口
	mcpHandler := gin.WrapH(mcp.NewHandler(articleService))
	r.Any("/mcp", middleware.MCPAuth(settingService.MCPSecret), mcpHandler)

	// Atom 订阅
	r.GET("/atom.xml", atomController.GetAtomFeed)
	// RSS 2.0 订阅
	r.GET("/rss.xml", rssController.GetRSSFeed)

	// ============================
	// 前台 API 路由组 - 面向普通用户的公开接口
	// ============================
	frontendAPI := r.Group("/api/v1")
	{
		// ==================== 站点配置（公开接口）====================
		frontendAPI.GET("/settings/:group", settingController.GetPublicSettingGroup)
		frontendAPI.GET("/indexnow", settingController.CheckIndexNowKey)
		frontendAPI.GET("/sitemap", articleController.Sitemap)
		frontendAPI.GET("/sitemap/collections", articleController.SitemapCollections)
		frontendAPI.GET("/status", settingController.Status)
		frontendAPI.POST("/donations/simulate", middleware.RateLimit(20, 1, "ip"), themeHandler.SimulateDonation)
		frontendAPI.POST("/donations/epay", middleware.RateLimit(10, 1, "ip"), middleware.RateLimit(120, 1, "global"), middleware.OptionalAuth(userService), epay.Checkout)
		frontendAPI.GET("/donations/epay/notify", epay.Notify)
		frontendAPI.POST("/donations/epay/notify", epay.Notify)
		frontendAPI.GET("/donations/epay/orders/:order", middleware.RateLimit(60, 1, "ip"), epay.Status)
		frontendAPI.GET("/lotteries/:id", middleware.OptionalAuth(userService), lottery.Detail)
		frontendAPI.POST("/lotteries/:id/join", middleware.Auth(userService), middleware.IsUserOrAbove(), middleware.RateLimit(30, 1, "ip"), lottery.Join)
		player := frontendAPI.Group("/music", middleware.RateLimit(90, 1, "ip"))
		player.GET("/playlist", music.Playlist)
		player.GET("/audio/:key", music.Audio)
		player.GET("/lyrics/:key", music.Lyrics)
		player.GET("/moments/:id/playlist", music.MomentTracks)
		player.GET("/moments/:id/audio/:key", music.MomentAudio)
		player.GET("/moments/:id/lyrics/:key", music.MomentLyrics)
		radio := player.Group("/radio", music.RequireRadio)
		radio.POST("/search", middleware.RateLimit(20, 1, "ip"), middleware.RateLimit(120, 1, "global"), music.RadioSearch)
		radio.GET("/audio/:key", music.RadioAudio)
		radio.GET("/lyrics/:key", music.RadioLyrics)
		frontendAPI.GET("/captcha/widget", captcha.Widget)
		frontendAPI.GET("/captcha/cap/assets/:resource", captcha.CapWidget)
		frontendAPI.POST("/captcha/cap/:resource", captcha.CapWidget)
		frontendAPI.POST("/captcha/verify", captcha.Verify)
		provider := frontendAPI.Group("/oidc", oidc.Enabled)
		{
			provider.GET("/discovery", oidc.Discovery)
			provider.GET("/jwks", oidc.Keys)
			provider.POST("/request", oidc.Request)
			provider.POST("/authorize", middleware.Auth(userService), middleware.IsUserOrAbove(), oidc.Authorize)
			provider.POST("/token", oidc.Token)
			provider.GET("/userinfo", oidc.UserInfo)
			provider.POST("/userinfo", oidc.UserInfo)
		}
		frontendAPI.GET("/pages", pageController.Published)
		frontendAPI.GET("/announcements", announcementController.Published)
		frontendAPI.GET("/announcements/:id", announcementController.Detail)
		frontendAPI.POST("/pages/:id/visit", pageController.Visit)
		frontendAPI.GET("/links/:id/redirect", linkController.Redirect)
		frontendAPI.POST("/links/:id/redirect", linkController.Redirect)

		// ==================== 统计数据收集（公开接口）====================
		frontendAPI.POST("/collect", statsHandler.Collect)

		// ==================== 统计信息（公开接口）====================
		statsGroup := frontendAPI.Group("/stats")
		{
			statsGroup.GET("/site", statsHandler.GetSiteStats)    // 网站统计信息
			statsGroup.GET("/archives", statsHandler.GetArchives) // 文章归档数据
		}

		// ==================== 用户认证相关 ====================
		authGroup := frontendAPI.Group("/auth")
		{
			// OAuth 第三方登录
			authGroup.GET("/:provider", userController.BeginAuth)
			authGroup.GET("/:provider/callback", userController.AuthCallback)
			authGroup.GET("/admin/providers", userController.AdminProviders)

			// 公开接口
			authGroup.POST("/register/code", captcha.Registration(true), userController.SendRegistrationCode)
			authGroup.POST("/register", captcha.Registration(false), userController.Register)
			authGroup.POST("/login", captcha.Require, userController.Login)
			authGroup.POST("/complete", userController.CompleteLogin)
			authGroup.POST("/wechat", userController.WechatLogin)
			authGroup.GET("/wechat/qrcode", userController.GetWechatQRCode)
			authGroup.GET("/wechat/scene/:scene", userController.PollWechatScene)
			authGroup.POST("/wechat/confirm", userController.ConfirmWechatLogin)
			authGroup.POST("/refresh", userController.RefreshToken)

			// 密码找回接口
			authGroup.POST("/forgot-password", captcha.Require, userController.ForgotPassword)
			authGroup.POST("/reset-password", userController.ResetPassword)

			// 需要登录的接口
			authGroup.POST("/logout", middleware.Auth(userService), userController.Logout)
		}

		// ==================== 用户信息相关 ====================
		userGroup := frontendAPI.Group("/user")
		userGroup.Use(middleware.Auth(userService), middleware.IsUserOrAbove())
		{
			userGroup.GET("/profile", userController.GetProfile)              // 获取当前用户信息
			userGroup.PATCH("/profile", userController.UpdateForWeb)          // 更新当前用户信息
			userGroup.DELETE("/deactivate", userController.DeactivateAccount) // 注销账号
			security := userGroup.Group("", middleware.ManageLogin(userService))
			security.PUT("/password", userController.ChangePassword)
			security.POST("/password", userController.SetPassword)
			security.POST("/oauth/:provider", userController.BeginBind)
			security.DELETE("/oauth/:provider", userController.UnbindOAuth)
			security.POST("/2fa/setup", middleware.RateLimit(10, 5, "user"), userController.SetupTwoFactor)
			security.POST("/2fa/enable", middleware.RateLimit(10, 5, "user"), userController.EnableTwoFactor)
			security.POST("/2fa/disable", userController.DisableTwoFactor)
		}

		// ==================== 文章相关 ====================
		articleGroup := frontendAPI.Group("/articles")
		{
			// 公开接口
			articleGroup.GET("", articleController.ListForWeb)       // 获取前台文章列表
			articleGroup.GET("/search", articleController.Search)    // 搜索文章
			articleGroup.GET("/random", articleController.GetRandom) // 随机文章
			articleGroup.GET("/:slug", articleController.GetBySlug)  // 通过slug获取文章详情
			articleGroup.POST("/:slug/unlock", middleware.RateLimit(10, 1, "ip"), articleController.Unlock)
		}

		// ==================== 标签相关 ====================
		tagGroup := frontendAPI.Group("/tags")
		{
			// 公开接口
			tagGroup.GET("", tagController.ListForWeb) // 获取标签列表
			// Gin 匹配路由前会解码 %2F，标签和分类名称可能包含斜杠。
			tagGroup.GET("/*slug", tagController.GetBySlug)
		}

		// ==================== 分类相关 ====================
		categoryGroup := frontendAPI.Group("/categories")
		{
			// 公开接口
			categoryGroup.GET("", categoryController.ListForWeb) // 获取分类列表
			categoryGroup.GET("/*slug", categoryController.GetBySlug)
		}

		// ==================== 友链相关 ====================
		friendGroup := frontendAPI.Group("/friends")
		{
			// 公开接口
			friendGroup.GET("", friendController.ListForWeb)                        // 获取友链分组列表
			friendGroup.GET("/circle", rssFeedController.FriendCircle)              // 获取友圈文章
			friendGroup.GET("/circle/random", rssFeedController.FriendCircleRandom) // 随机获取一篇友圈文章
			friendGroup.GET("/circle/stats", rssFeedController.FriendCircleStats)   // 获取友圈统计数据

			// 需要登录的接口
			authFriend := friendGroup.Group("")
			authFriend.Use(middleware.Auth(userService), middleware.IsUserOrAbove())
			{
				authFriend.POST("/apply", friendController.ApplyFriend) // 申请友链
			}
		}

		// ==================== 动态相关 ====================
		momentGroup := frontendAPI.Group("/moments")
		{
			// 公开接口
			momentGroup.GET("", momentController.ListForWeb) // 获取动态列表
			likes := momentGroup.Group("/:id/like", middleware.Auth(userService), middleware.IsUserOrAbove())
			likes.PUT("", momentController.SetLiked)
			likes.DELETE("", momentController.SetLiked)
		}

		// ==================== 主题相关 ====================
		themeGroup := frontendAPI.Group("/themes")
		{
			themeGroup.GET("", themeHandler.GetForWeb) // 获取主题配置
		}

		// ==================== 评论相关 ====================
		commentGroup := frontendAPI.Group("/comments")
		{
			// 公开接口
			commentGroup.GET("", commentController.ListForWeb) // 获取评论列表
			commentGroup.POST("", middleware.CommentAuth(userService, settingService), captcha.RequireComment, commentController.Create)

			// 需要登录的接口
			authComment := commentGroup.Group("")
			authComment.Use(middleware.Auth(userService), middleware.IsUserOrAbove())
			{
				authComment.PUT("/:id", commentController.Update)
				authComment.DELETE("/:id", commentController.DeleteForWeb)
			}
		}

		// ==================== 通知相关（前台用户）====================
		notificationGroup := frontendAPI.Group("/notifications")
		notificationGroup.Use(middleware.Auth(userService), middleware.IsUserOrAbove())
		{
			notificationGroup.GET("", notificationController.ListForWeb)             // 获取通知列表（含未读数量）
			notificationGroup.PUT("/:id/read", notificationController.MarkAsRead)    // 标记已读
			notificationGroup.PUT("/read-all", notificationController.MarkAllAsRead) // 全部标记已读
		}

		// ==================== 文件上传相关 ====================
		// 使用可选认证：用户头像需要登录，评论贴图/反馈投诉允许匿名
		uploadGroup := frontendAPI.Group("/upload")
		uploadGroup.Use(middleware.OptionalAuth(userService))
		{
			uploadGroup.POST("", fileController.UploadForWeb)
		}

		// ==================== 反馈投诉相关 ====================
		// 公开接口：反馈接口组
		feedbackGroup := frontendAPI.Group("/feedback")
		{
			feedbackGroup.POST("", feedbackHandler.Submit)                         // 提交反馈
			feedbackGroup.GET("/ticket/:ticket_no", feedbackHandler.GetByTicketNo) // 查询工单
		}

		// ==================== 邮件订阅相关 ====================
		// 公开接口：订阅接口组
		subscribeGroup := frontendAPI.Group("/subscribe")
		{
			subscribeGroup.POST("", subscriberHandler.Subscribe)              // 订阅
			subscribeGroup.GET("/unsubscribe", subscriberHandler.Unsubscribe) // 退订
		}
	}

	// ============================
	// 后台管理 API 路由组 - 面向管理员的管理接口
	// ============================
	adminAPI := r.Group("/api/v1/admin")
	adminAPI.Use(middleware.Auth(userService), middleware.IsAdminOrAbove())
	{
		adminAPI.GET("/profile", userController.GetProfile)
		adminAPI.GET("/donations/orders", middleware.IsSuperAdmin(), epay.Orders)
		lotteries := adminAPI.Group("/lotteries")
		{
			lotteries.GET("", lottery.List)
			lotteries.POST("", lottery.Save)
			lotteries.PUT("/:id", lottery.Save)
			lotteries.DELETE("/:id", lottery.Delete)
			lotteries.GET("/:id/entries", lottery.Entries)
			lotteries.POST("/:id/draw", lottery.Draw)
		}
		medals := adminAPI.Group("/medals")
		{
			medals.GET("", medal.List)
			medals.POST("", medal.Save)
			medals.PUT("/:id", medal.Save)
			medals.DELETE("/:id", medal.Delete)
		}
		// ==================== 用户管理 ====================
		userManagement := adminAPI.Group("/users")
		{
			userManagement.GET("", userController.List)       // 获取用户列表
			userManagement.POST("", userController.Create)    // 创建用户
			userManagement.PUT("/:id", userController.Update) // 更新用户信息
			userManagement.DELETE("/:id", userController.Delete)
			userManagement.POST("/:id/restore", userController.Restore)
			userManagement.POST("/:id/release-email", userController.ReleaseEmail)
			userManagement.DELETE("/:id/permanent", userController.Purge)
		}

		// ==================== 文章管理 ====================
		articleManagement := adminAPI.Group("/articles")
		{
			articleManagement.GET("", articleController.List)          // 获取文章列表
			articleManagement.GET("/:id", articleController.Get)       // 获取文章详情
			articleManagement.POST("", articleController.Create)       // 创建文章
			articleManagement.PUT("/:id", articleController.Update)    // 更新文章
			articleManagement.DELETE("/:id", articleController.Delete) // 删除文章

			// 数据导入
			articleManagement.POST("/import", articleController.ImportArticles) // 导入文章数据（Hexo等）

			// 文章下载
			articleManagement.GET("/:id/download/zip", articleController.DownloadZip) // 下载为 Markdown
		}

		announcements := adminAPI.Group("/announcements")
		{
			announcements.GET("", announcementController.List)
			announcements.POST("", announcementController.Save)
			announcements.PUT("/:id", announcementController.Save)
			announcements.DELETE("/:id", announcementController.Delete)
		}

		pages := adminAPI.Group("/pages")
		{
			pages.GET("", pageController.List)
			pages.GET("/:id", pageController.Get)
			pages.POST("", pageController.Save)
			pages.PUT("/:id", pageController.Save)
			pages.PATCH("/:id", pageController.SetEnabled)
			pages.DELETE("/:id", pageController.Delete)
		}

		links := adminAPI.Group("/links")
		{
			links.GET("", linkController.List)
			links.GET("/:id", linkController.Get)
			links.POST("", linkController.SaveLink)
			links.PUT("/:id", linkController.SaveLink)
			links.PATCH("/:id", linkController.SetEnabled)
			links.DELETE("/:id", linkController.Delete)
		}

		// ==================== 标签管理 ====================
		tagManagement := adminAPI.Group("/tags")
		{
			tagManagement.GET("", tagController.List)          // 获取标签列表
			tagManagement.POST("", tagController.Create)       // 创建标签
			tagManagement.PUT("/:id", tagController.Update)    // 更新标签
			tagManagement.DELETE("/:id", tagController.Delete) // 删除标签
		}

		// ==================== 分类管理 ====================
		categoryManagement := adminAPI.Group("/categories")
		{
			categoryManagement.GET("", categoryController.List)          // 获取分类列表
			categoryManagement.POST("", categoryController.Create)       // 创建分类
			categoryManagement.PUT("/:id", categoryController.Update)    // 更新分类
			categoryManagement.DELETE("/:id", categoryController.Delete) // 删除分类
		}

		// ==================== 友链管理 ====================
		friendManagement := adminAPI.Group("/friends")
		{
			// 友链类型管理
			friendManagement.GET("/types", friendController.ListTypes)         // 获取类型列表
			friendManagement.POST("/types", friendController.CreateType)       // 创建类型
			friendManagement.PUT("/types/:id", friendController.UpdateType)    // 更新类型
			friendManagement.DELETE("/types/:id", friendController.DeleteType) // 删除类型

			// 友链管理
			friendManagement.GET("", friendController.List)          // 获取友链列表
			friendManagement.POST("", friendController.Create)       // 创建友链
			friendManagement.PUT("/:id", friendController.Update)    // 更新友链
			friendManagement.DELETE("/:id", friendController.Delete) // 删除友链
		}

		// ==================== 动态管理 ====================
		momentManagement := adminAPI.Group("/moments")
		{
			momentManagement.GET("", momentController.List)    // 获取动态列表
			momentManagement.POST("", momentController.Create) // 创建动态
			momentManagement.POST("/music/search", middleware.RateLimit(30, 1, "user"), music.SearchMomentMusic)
			momentManagement.POST("/music/resolve", middleware.RateLimit(30, 1, "user"), music.ResolveMomentMusic)
			momentManagement.PUT("/:id", momentController.Update)    // 更新动态
			momentManagement.DELETE("/:id", momentController.Delete) // 删除动态
		}

		// ==================== 评论管理 ====================
		commentManagement := adminAPI.Group("/comments")
		{
			commentManagement.POST("", captcha.RequireComment, commentController.CreateForAdmin) // 创建评论（管理员回复）
			commentManagement.GET("", commentController.List)                                    // 获取评论列表
			commentManagement.PUT("/:id/toggle-status", commentController.ToggleStatus)          // 切换评论状态
			commentManagement.PUT("/:id/toggle-pinned", commentController.TogglePinned)          // 切换评论置顶
			commentManagement.POST("/:id/restore", commentController.Restore)
			commentManagement.DELETE("/:id", commentController.Delete) // 删除评论（管理员硬删除）

			// 数据导入
			commentManagement.POST("/import", commentController.ImportComments) // 导入评论数据（Artalk等）
		}

		// ==================== 文件管理 ====================
		fileManagement := adminAPI.Group("/files")
		{
			fileManagement.POST("", fileController.Upload) // 上传文件
			fileManagement.GET("", fileController.List)    // 获取文件列表
			fileManagement.DELETE("/unused-images", fileController.CleanImages)
			fileManagement.DELETE("/:id", fileController.Delete) // 移入回收站
			fileManagement.POST("/:id/restore", fileController.Restore)
			fileManagement.DELETE("/:id/permanent", fileController.Purge)
		}

		// ==================== 统计管理 ====================
		statsManagement := adminAPI.Group("/stats")
		{
			statsManagement.GET("/dashboard", statsHandler.GetDashboard)              // 获取仪表盘统计
			statsManagement.GET("/trend", statsHandler.GetTrend)                      // 获取访问趋势
			statsManagement.GET("/category", statsHandler.GetCategoryStats)           // 获取分类统计
			statsManagement.GET("/tag", statsHandler.GetTagStats)                     // 获取标签统计
			statsManagement.GET("/contribution", statsHandler.GetArticleContribution) // 获取文章贡献数据
			statsManagement.GET("/visits", statsHandler.GetVisitLogs)                 // 获取访问日志
		}

		// ==================== 主题管理 ====================
		for provider, authorization := range musicService.Authorizations {
			account := &v1.MusicAccountController{Auth: authorization}
			musicManagement := adminAPI.Group("/music/"+provider, middleware.IsSuperAdmin())
			musicManagement.GET("", account.Status)
			musicManagement.POST("/qr", middleware.RateLimit(5, 5, "user"), account.BeginQR)
			musicManagement.POST("/qr/check", middleware.RateLimit(30, 1, "user"), account.CheckQR)
			musicManagement.DELETE("", account.Revoke)
		}

		themeManagement := adminAPI.Group("/themes")
		{
			themeManagement.GET("", themeHandler.Get)                 // 获取主题配置
			themeManagement.PUT("/config", themeHandler.UpdateConfig) // 更新主题配置
			themeManagement.PUT("/menus", themeHandler.UpdateMenus)   // 更新主题菜单
			themeManagement.PUT("/pages", themeHandler.UpdatePages)   // 更新页面文案
		}

		// ==================== 反馈管理 ====================
		feedbackManagement := adminAPI.Group("/feedback")
		{
			feedbackManagement.GET("", feedbackHandler.List)          // 获取反馈列表
			feedbackManagement.GET("/:id", feedbackHandler.Get)       // 获取反馈详情
			feedbackManagement.PUT("/:id", feedbackHandler.Update)    // 更新反馈
			feedbackManagement.DELETE("/:id", feedbackHandler.Delete) // 删除反馈
		}

		// ==================== 通知管理 ====================
		notificationManagement := adminAPI.Group("/notifications")
		{
			notificationManagement.GET("", notificationController.List)                   // 获取通知列表（含未读数量）
			notificationManagement.PUT("/:id/read", notificationController.MarkAsRead)    // 标记已读
			notificationManagement.PUT("/read-all", notificationController.MarkAdminRead) // 全部标记已读
		}

		// ==================== 配置管理 ====================
		clients := adminAPI.Group("/oidc/clients", middleware.IsSuperAdmin())
		{
			clients.GET("", oidc.ListClients)
			clients.POST("", oidc.SaveClient)
			clients.PUT("/:id", oidc.SaveClient)
			clients.POST("/:id/rotate-secret", oidc.RotateClientSecret)
			clients.DELETE("/:id", oidc.DeleteClient)
		}
		settingManagement := adminAPI.Group("/settings")
		{
			settingManagement.GET("/:group", settingController.GetGroup)                                               // 获取指定分组的配置
			settingManagement.PATCH("/:group", middleware.IsSuperAdmin(), settingController.UpdateGroup)               // 更新指定分组的配置（仅超级管理员）
			settingManagement.PUT("/ai/mcp-secret/reset", middleware.IsSuperAdmin(), settingController.ResetMCPSecret) // 重置 MCP Secret（仅超级管理员）
		}

		// ==================== 系统信息 ====================
		systemManagement := adminAPI.Group("/system")
		{
			systemManagement.GET("/static", systemController.GetSystemStatic)    // 获取系统静态信息
			systemManagement.GET("/dynamic", systemController.GetSystemDynamic)  // 获取系统动态信息
			systemManagement.POST("/check-update", systemController.CheckUpdate) // 检查版本更新
		}

		// ==================== 管理工具相关 ====================
		toolsManagement := adminAPI.Group("/tools")
		toolsManagement.POST("/parse-video", toolsHandler.ParseVideo)
		toolsManagement.POST("/fetch-linkmeta", toolsHandler.FetchLinkMetadata)
		toolsManagement.POST("/download-image", toolsHandler.DownloadImage)

		// ==================== AI功能相关 ====================
		aiManagement := adminAPI.Group("/ai")
		aiManagement.POST("/test", aiController.TestConfig)
		aiManagement.POST("/summary", aiController.Summary)
		aiManagement.POST("/ai-summary", aiController.AISummary)
		aiManagement.POST("/title", aiController.Title)

		// ==================== RSS订阅管理 ====================
		rssFeedManagement := adminAPI.Group("/rssfeed")
		{
			rssFeedManagement.GET("", rssFeedController.List)                                                       // 获取RSS文章列表
			rssFeedManagement.PUT("/:id/read", middleware.IsSuperAdmin(), rssFeedController.MarkRead)               // 标记文章已读（仅超级管理员）
			rssFeedManagement.PUT("/read-all", middleware.IsSuperAdmin(), rssFeedController.MarkAllRead)            // 全部标记已读（仅超级管理员）
			rssFeedManagement.PUT("/:id/block-circle", middleware.IsSuperAdmin(), rssFeedController.SetBlockCircle) // 设置文章友圈屏蔽（仅超级管理员）
		}

		// ==================== 邮件订阅者管理 ====================
		subscriberManagement := adminAPI.Group("/subscribers")
		{
			subscriberManagement.GET("", subscriberHandler.List)          // 获取订阅者列表
			subscriberManagement.DELETE("/:id", subscriberHandler.Delete) // 删除订阅者
		}
	}

	return r, s
}

// initScheduler 初始化并启动定时任务调度器
func initScheduler(fileService *service.FileService, userService *service.UserService, verificationService *service.VerificationService, rssFeedService *service.RssFeedService, friendService *service.FriendService, articleService *service.ArticleService, lotteryService *service.LotteryService) *scheduler.Scheduler {
	s := scheduler.NewScheduler()
	_ = s.AddJob(scheduler.NewJob("抽奖自动开奖", "*/15 * * * * *", lotteryService.DrawDue))
	_ = s.AddJob(scheduler.NewJob("文章链接自动推送", "0 * * * * *", articleService.PushPendingURLs))

	// 注册清理任务
	_ = s.AddJob(scheduler.NewJob("清理过期验证码", "0 0 2 * * *", verificationService.CleanExpiredVerifications))
	_ = s.AddJob(scheduler.NewJob("清理未使用文件", "0 0 3 * * *", fileService.DeleteUnusedFiles))
	_ = s.AddJob(scheduler.NewJob("清理回收站过期文件", "0 15 * * * *", fileService.PurgeExpiredFiles))
	_ = s.AddJob(scheduler.NewJob("清理过期Token黑名单", "0 0 4 * * *", userService.CleanupExpiredTokens))

	// RSS订阅相关任务
	_ = s.AddJob(scheduler.NewJob("刷新RSS订阅源", "0 0 * * * *", rssFeedService.RefreshAllFeeds))
	_ = s.AddJob(scheduler.NewJob("清理孤立RSS文章", "0 0 5 * * *", rssFeedService.CleanOrphanedArticles))
	_ = s.AddJob(scheduler.NewJob("每日RSS订阅推送", "0 0 9 * * *", rssFeedService.SendDailyPush))

	// 友链检测任务
	_ = s.AddJob(scheduler.NewJob("友链状态检测", "0 0 2 * * 3", friendService.CheckAllFriends))

	s.Start()
	return s
}
