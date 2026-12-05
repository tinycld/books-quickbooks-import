package booksquickbooksimport

import (
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// maxInspectBody is the largest inspect request: one file of the size limit
// plus 1 MB for the multipart framing and the form fields. A file between the
// limit and this bound reaches qbo.Inspect, which answers ProblemTooBig.
const maxInspectBody = api.MaxFileBytes + 1<<20

// Each route bounds its own body (serveInspect, servePlan): PocketBase's
// BodyLimit answers its own "Request entity too large." in place of
// ProblemTooBig, and its default bound is below a plan of several files.
func bindRoutes(e *core.ServeEvent) {
	e.Router.POST(api.InspectPath, serveInspect).Unbind(apis.DefaultBodyLimitMiddlewareId)
	e.Router.POST(api.PlanPath, servePlan).Unbind(apis.DefaultBodyLimitMiddlewareId)
}
