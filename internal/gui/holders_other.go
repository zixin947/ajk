//go:build !darwin

package gui

import (
	"github.com/zixin947/ajk/internal/appdir"
	"net/http"
)

func (*api) holders(w http.ResponseWriter, _ request, _ bool, _ appdir.Paths, _ appdir.Config, _ string) {
	problem(w, 501, "unsupported", "不支持停止占用程序")
}
