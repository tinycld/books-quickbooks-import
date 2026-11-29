package booksquickbooksimport

import (
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"tinycld.org/packages/books-quickbooks-import/api"
)

const (
	inspectPath = "/api/books-quickbooks-import/inspect"
	// planPath is classified for tokens now so the scope's surface is
	// complete; checkpoint 2 binds its route.
	planPath = "/api/books-quickbooks-import/plan"
)

// maxInspectBody is the largest inspect request: one file of the size limit
// plus 1 MB for the multipart framing and the form fields. A file between the
// limit and this bound reaches qbo.Inspect, which answers ProblemTooBig.
const maxInspectBody = api.MaxFileBytes + 1<<20

// The route bounds its own body (serveInspect): PocketBase's BodyLimit
// answers its own "Request entity too large." in place of ProblemTooBig.
func bindRoutes(e *core.ServeEvent) {
	e.Router.POST(inspectPath, serveInspect).Unbind(apis.DefaultBodyLimitMiddlewareId)
}
