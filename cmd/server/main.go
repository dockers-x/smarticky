package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"smarticky/ent"
	"smarticky/internal/handler"
	"smarticky/internal/logger"
	mcpserver "smarticky/internal/mcp"
	authmw "smarticky/internal/middleware"
	"smarticky/internal/notetools"
	searchsvc "smarticky/internal/search"
	"smarticky/internal/storage"
	"smarticky/internal/version"
	"smarticky/web"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	_ "github.com/lib-x/entsqlite"
	"go.uber.org/zap"
)

func getDataDir() string {
	// Try to get data directory from environment variable
	dataDir := os.Getenv("SMARTICKY_DATA_DIR")
	if dataDir == "" {
		// Default to ./data directory
		dataDir = "data"
	}

	// Create directory if it doesn't exist
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		fmt.Printf("Failed to create data directory: %v\n", err)
		os.Exit(1)
	}

	return dataDir
}

func main() {
	// 1. Initialize data directory
	dataDir := getDataDir()

	// 2. Initialize logger
	if err := logger.InitLogger(dataDir); err != nil {
		fmt.Printf("Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	defer logger.Sync()

	zap.L().Info("Starting Smarticky Notes",
		zap.String("data_dir", dataDir),
	)

	// 3. Initialize Ent client with configurable data directory
	dbPath := filepath.Join(dataDir, "smarticky.db")
	zap.L().Info("Using database", zap.String("path", dbPath))

	uriPath := (&url.URL{Path: filepath.ToSlash(dbPath)}).EscapedPath()
	dsn := "file:" + uriPath + "?_pragma=busy_timeout(10000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_txlock=immediate"
	driver, err := entsql.Open(dialect.SQLite, dsn)
	if err != nil {
		zap.L().Fatal("Failed to open database connection", zap.Error(err))
	}
	driver.DB().SetMaxOpenConns(4)
	driver.DB().SetMaxIdleConns(4)
	client := ent.NewClient(ent.Driver(driver))
	defer client.Close()

	// Run the auto migration tool
	if err := client.Schema.Create(context.Background()); err != nil {
		zap.L().Fatal("Schema migration failed", zap.Error(err))
	}

	searchService, err := searchsvc.Open(filepath.Join(dataDir, "search.bleve"))
	if err != nil {
		zap.L().Warn("Failed to initialize note search index", zap.Error(err))
		searchService = nil
	} else if err := searchService.Rebuild(context.Background(), client); err != nil {
		zap.L().Warn("Failed to rebuild note search index", zap.Error(err))
		_ = searchService.Close()
		searchService = nil
	}
	if searchService != nil {
		defer searchService.Close()
	}

	// 4. Initialize Echo
	e := echo.New()
	e.HideBanner = true
	e.HidePort = true

	// Middleware
	e.Use(middleware.RequestID())
	e.Use(zapLoggerMiddleware())
	e.Use(middleware.Recover())
	e.Use(middleware.CORS())
	e.Use(middleware.Secure())
	e.Use(middleware.Gzip())

	// 5. Initialize FileSystem and Handlers
	fs := storage.NewFileSystem("")
	h := handler.NewHandlerWithSearch(client, fs, searchService)

	if created, err := h.InitializeAdminFromEnv(context.Background(), os.Getenv); err != nil {
		zap.L().Fatal("Failed to initialize admin from environment", zap.Error(err))
	} else if created {
		zap.L().Info("Initialized first admin from environment")
	}

	// Start automatic backup scheduler
	h.StartAutoBackup()

	// 4. Routes
	// API
	api := e.Group("/api")

	// Public routes (no auth required)
	api.GET("/setup/check", h.CheckSetup)
	api.POST("/setup", h.Setup)
	api.POST("/auth/login", h.Login)

	// Version info endpoint (public)
	api.GET("/version", func(c echo.Context) error {
		return c.JSON(http.StatusOK, version.GetInfo())
	})

	// Protected routes (auth required)
	protected := api.Group("")
	protected.Use(authmw.JWTAuth())
	registry, err := notetools.Open(filepath.Join(dataDir, "plugins"))
	if err != nil {
		zap.L().Error("Note tools unavailable", zap.Error(err))
	} else {
		h.RegisterNoteTools(protected, registry)
	}

	// Auth endpoints
	protected.GET("/auth/me", h.GetCurrentUser)
	protected.POST("/auth/logout", h.Logout)

	// MCP management API
	protected.GET("/mcp/tokens", h.ListMCPTokens)
	protected.POST("/mcp/tokens", h.CreateMCPToken)
	protected.DELETE("/mcp/tokens/:id", h.DeleteMCPToken)
	protected.GET("/mcp/images/:id", h.DownloadMCPImage)

	// Notes API
	protected.GET("/sync/manifest", h.SyncManifest)
	protected.POST("/sync/read", h.SyncRead)
	protected.PUT("/sync/write", h.SyncWrite)
	protected.GET("/notes", h.ListNotes)
	protected.GET("/notes/quick", h.FindNotesQuickly)
	protected.POST("/notes/daily/:date", h.OpenDailyNote)
	protected.GET("/note-links", h.ListNoteLinkGraph)
	protected.POST("/notes", h.CreateNote)
	protected.POST("/notes/move", h.MoveNotes)
	protected.GET("/notes/:id/links", h.GetNoteLinks)
	protected.GET("/notes/:id", h.GetNote)
	protected.PUT("/notes/:id", h.UpdateNote)
	protected.DELETE("/notes/trash", h.EmptyTrash)
	protected.DELETE("/notes/:id", h.DeleteNote)
	protected.POST("/notes/:id/verify-password", h.VerifyNotePassword)

	// Folders API
	protected.GET("/folders", h.ListFolders)
	protected.POST("/folders", h.CreateFolder)
	protected.GET("/folders/settings", h.GetFolderSettings)
	folderAdminRoutes := protected.Group("/folders")
	folderAdminRoutes.Use(authmw.AdminOnly())
	folderAdminRoutes.PUT("/settings", h.UpdateFolderSettings)
	protected.PUT("/folders/:id", h.UpdateFolder)
	protected.DELETE("/folders/:id", h.DeleteFolder)

	// Tags API
	protected.GET("/tags", h.GetTags)
	protected.POST("/tags", h.CreateTag)
	protected.PUT("/tags/:id", h.UpdateTag)
	protected.DELETE("/tags/:id", h.DeleteTag)
	protected.POST("/notes/:noteId/tags/:tagId", h.AddTagToNote)
	protected.DELETE("/notes/:noteId/tags/:tagId", h.RemoveTagFromNote)

	// Attachments API
	protected.POST("/notes/:id/attachments", h.UploadAttachment)
	protected.GET("/notes/:id/attachments", h.ListAttachments)
	protected.GET("/attachments/:id/download", h.DownloadAttachment)
	protected.DELETE("/attachments/:id", h.DeleteAttachment)

	// Whiteboards API
	protected.POST("/notes/:id/whiteboards", h.CreateWhiteboard)
	protected.GET("/notes/:id/whiteboards", h.ListWhiteboards)
	protected.GET("/whiteboards/:id", h.GetWhiteboard)
	protected.PUT("/whiteboards/:id", h.UpdateWhiteboard)
	protected.DELETE("/whiteboards/:id", h.DeleteWhiteboard)
	protected.GET("/excalidraw/library", h.GetExcalidrawLibrary)
	protected.PUT("/excalidraw/library", h.UpdateExcalidrawLibrary)

	// Import API
	protected.POST("/import/evernote/preview", h.PreviewEvernoteImport)
	protected.POST("/import/evernote/confirm", h.ConfirmEvernoteImport)
	protected.GET("/import/jobs", h.ListImportJobs)
	protected.GET("/import/jobs/:id", h.GetImportJob)

	// Note connection accounts API
	protected.GET("/note-connections/accounts", h.ListNoteConnectionAccounts)
	protected.POST("/note-connections/accounts", h.CreateNoteConnectionAccount)
	protected.POST("/note-connections/accounts/test", h.TestUnsavedNoteConnectionAccount)
	protected.PUT("/note-connections/accounts/:id", h.UpdateNoteConnectionAccount)
	protected.DELETE("/note-connections/accounts/:id", h.DeleteNoteConnectionAccount)
	protected.POST("/note-connections/accounts/:id/test", h.TestNoteConnectionAccount)
	protected.GET("/note-connections/accounts/:id/targets", h.ListNoteConnectionTargets)
	protected.POST("/note-connections/accounts/:id/import", h.ImportNoteConnection)
	protected.POST("/note-connections/accounts/:id/push", h.PushNoteConnection)
	protected.GET("/note-connections/jobs", h.ListNoteConnectionJobs)

	// Fonts API
	protected.POST("/fonts", h.UploadFont)
	protected.GET("/fonts", h.GetFonts)
	protected.GET("/fonts/:id/download", h.DownloadFont)
	protected.DELETE("/fonts/:id", h.DeleteFont)

	// User management (admin only for most)
	adminRoutes := protected.Group("/users")
	adminRoutes.Use(authmw.AdminOnly())
	adminRoutes.GET("", h.ListUsers)
	adminRoutes.POST("", h.CreateUser)
	adminRoutes.DELETE("/:id", h.DeleteUser)

	// User self-management (authenticated users can manage themselves)
	protected.PUT("/users/:id", h.UpdateUser)
	protected.PUT("/users/:id/password", h.UpdatePassword)
	protected.POST("/users/:id/avatar", h.UploadAvatar)

	// Backup targets, tasks, and restore API
	protected.GET("/backup/targets", h.ListBackupTargets)
	protected.POST("/backup/targets", h.CreateBackupTarget)
	protected.POST("/backup/targets/test", h.TestUnsavedBackupTarget)
	protected.PUT("/backup/targets/:id", h.UpdateBackupTarget)
	protected.DELETE("/backup/targets/:id", h.DeleteBackupTarget)
	protected.POST("/backup/targets/:id/test", h.TestBackupTarget)
	protected.POST("/backup/targets/:id/run", h.RunBackupTarget)
	protected.GET("/backup/targets/:id/files", h.ListBackupTargetFiles)
	protected.POST("/backup/targets/:id/verify", h.VerifyBackupTargetFile)
	protected.POST("/backup/targets/:id/restore", h.RestoreBackupTargetFile)

	protected.GET("/backup/tasks", h.ListBackupTasks)
	protected.POST("/backup/tasks", h.CreateBackupTask)
	protected.PUT("/backup/tasks/:id", h.UpdateBackupTask)
	protected.DELETE("/backup/tasks/:id", h.DeleteBackupTask)
	protected.POST("/backup/tasks/:id/run", h.RunBackupTask)

	// Serve uploaded files from data directory
	uploadsDir := filepath.Join(getDataDir(), "uploads")
	e.Static("/uploads", uploadsDir)

	// MCP endpoint
	trustLazyCatHeaders := strings.EqualFold(os.Getenv("SMARTICKY_TRUST_LAZYCAT_HEADERS"), "true")
	e.Any("/mcp", echo.WrapHandler(mcpserver.NewHTTPHandler(
		client,
		h.NotesService(),
		h.ShareImageService(),
		trustLazyCatHeaders,
	)))
	e.GET("/mcp/images/:id", echo.WrapHandler(mcpserver.NewImageDownloadHandler(
		client,
		h.ShareImageService(),
		trustLazyCatHeaders,
	)))

	// Static Files - Use embedded FS
	webFS := echo.MustSubFS(web.Assets, "static")
	e.StaticFS("/static", webFS)

	// Frontend - Serve compiled SPA shell from embedded FS
	e.GET("/", func(c echo.Context) error {
		html, err := web.Assets.ReadFile("static/app/index.html")
		if err != nil {
			return c.String(http.StatusInternalServerError, "Failed to load app")
		}
		return c.HTMLBlob(http.StatusOK, html)
	})

	// Setup page
	e.GET("/setup", func(c echo.Context) error {
		htmlContent, err := web.Assets.ReadFile("templates/setup.html")
		if err != nil {
			return c.String(http.StatusInternalServerError, "Failed to load setup page")
		}
		return c.HTMLBlob(http.StatusOK, htmlContent)
	})

	// Login page
	e.GET("/login", func(c echo.Context) error {
		htmlContent, err := web.Assets.ReadFile("templates/login.html")
		if err != nil {
			return c.String(http.StatusInternalServerError, "Failed to load login page")
		}
		return c.HTMLBlob(http.StatusOK, htmlContent)
	})

	// Test page
	e.GET("/test", func(c echo.Context) error {
		htmlContent, err := web.Assets.ReadFile("templates/test.html")
		if err != nil {
			return c.String(http.StatusInternalServerError, "Failed to load test page")
		}
		return c.HTMLBlob(http.StatusOK, htmlContent)
	})

	// Start server
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	zap.L().Info("Server starting", zap.String("port", port))
	if err := e.Start(":" + port); err != nil && err != http.ErrServerClosed {
		zap.L().Fatal("Server failed to start", zap.Error(err))
	}
}

// zapLoggerMiddleware returns a middleware that logs HTTP requests using zap
func zapLoggerMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			start := time.Now()
			req := c.Request()
			res := c.Response()

			err := next(c)

			// Calculate duration
			duration := time.Since(start)

			// Log request details
			fields := []zap.Field{
				zap.String("method", req.Method),
				zap.String("uri", req.RequestURI),
				zap.Int("status", res.Status),
				zap.Int64("bytes_out", res.Size),
				zap.Duration("duration", duration),
				zap.String("remote_ip", c.RealIP()),
				zap.String("user_agent", req.UserAgent()),
			}

			// Add request ID if available
			if reqID := c.Response().Header().Get(echo.HeaderXRequestID); reqID != "" {
				fields = append(fields, zap.String("request_id", reqID))
			}

			// Log errors at error level, success at info level
			if err != nil {
				fields = append(fields, zap.Error(err))
				zap.L().Error("Request failed", fields...)
			} else if res.Status >= 500 {
				zap.L().Error("Server error", fields...)
			} else if res.Status >= 400 {
				zap.L().Warn("Client error", fields...)
			} else {
				zap.L().Info("Request completed", fields...)
			}

			return err
		}
	}
}
