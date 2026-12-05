package booksquickbooksimport

import (
	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"tinycld.org/core/logging"
)

var log = logging.ForPackage("books-quickbooks-import")

// Register wires the QuickBooks import server. Core's generator calls it once
// from server/package_extensions.go. The routes read the uploaded files and
// the request only; they read and write no stored data.
func Register(app *pocketbase.PocketBase) {
	registerOAuth()
	app.OnServe().BindFunc(func(e *core.ServeEvent) error {
		bindRoutes(e)
		return e.Next()
	})
}
