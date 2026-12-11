package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUpdateHTTPServerDownloadFilenameRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)

	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	dataDir := t.TempDir()
	releaseID := "84db7d03-1230-4ea2-9136-0ea140fb060b"
	relKey := "0.2.40/win32/x64/" + releaseID + "/yingzo-0.2.40-win-x64.exe"
	fullPath := filepath.Join(dataDir, "desktop-updates", filepath.FromSlash(relKey))
	require.NoError(t, os.MkdirAll(filepath.Dir(fullPath), 0o750))
	require.NoError(t, os.WriteFile(fullPath, []byte("MZ-installer"), 0o640))

	cfg := &config.Config{}
	cfg.Pricing.DataDir = dataDir
	svc := service.NewDesktopUpdateService(db, nil, nil, nil, cfg)
	srv := ProvideUpdateHTTPServer(&handler.Handlers{
		Admin: &handler.AdminHandlers{
			DesktopUpdate: admin.NewDesktopUpdateHandler(svc),
		},
	})

	cols := []string{"id", "version", "platform", "arch", "status", "package_filename", "storage_backend", "storage_key", "metadata_key", "package_size_bytes", "sha256", "sha512", "release_notes", "download_url", "metadata_url", "installer_filename", "installer_storage_key", "installer_size_bytes", "installer_sha256", "installer_sha512", "installer_download_url", "created_at", "published_at"}
	now := time.Now().UTC()
	addRow := func() {
		mock.ExpectQuery("SELECT id, version, platform").WillReturnRows(sqlmock.NewRows(cols).AddRow(
			releaseID, "0.2.40", "win32", "x64", "published", "yingzo-0.2.40-win-x64.exe", "local", relKey, relKey+".yml", int64(12), "sha256", "sha512", "", "", "", "yingzo-0.2.40-win-x64.exe", relKey, int64(12), "sha256", "sha512", "", now, now,
		))
	}

	// 1) 带匹配 .exe 文件名访问成功返回安装包
	addRow() // VerifyDownloadFilename
	addRow() // RedirectURL
	addRow() // LocalPackagePath
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/updates/download/"+releaseID+"/yingzo-0.2.40-win-x64.exe", nil)
	srv.Server.Handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "MZ-installer", rec.Body.String())

	// 2) electron-updater 探测 .exe.blockmap 必须返回 404，不能误返回安装包
	addRow() // VerifyDownloadFilename
	recBlockmap := httptest.NewRecorder()
	reqBlockmap := httptest.NewRequest(http.MethodGet, "/v1/updates/download/"+releaseID+"/yingzo-0.2.40-win-x64.exe.blockmap", nil)
	srv.Server.Handler.ServeHTTP(recBlockmap, reqBlockmap)
	require.Equal(t, http.StatusNotFound, recBlockmap.Code)

	// 3) 旧路径 /download/:id 保持兼容
	addRow() // RedirectURL
	addRow() // LocalPackagePath
	recLegacy := httptest.NewRecorder()
	reqLegacy := httptest.NewRequest(http.MethodGet, "/v1/updates/download/"+releaseID, nil)
	srv.Server.Handler.ServeHTTP(recLegacy, reqLegacy)
	require.Equal(t, http.StatusOK, recLegacy.Code)
	require.Equal(t, "MZ-installer", recLegacy.Body.String())

	require.NoError(t, mock.ExpectationsWereMet())
}
