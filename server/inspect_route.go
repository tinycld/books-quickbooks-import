package booksquickbooksimport

import (
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/pocketbase/pocketbase/core"

	"tinycld.org/packages/books-quickbooks-import/api"
	"tinycld.org/packages/books-quickbooks-import/qbo"
)

const (
	msgSignIn       = "Sign in to import QuickBooks files."
	msgDisabled     = "Your account is disabled."
	msgNoFile       = "Choose a file to inspect."
	msgUnreadable   = "The request is not valid."
	msgUnknownKindF = "The kind %q is not a QuickBooks export kind."
)

// serveInspect answers qbo.Inspect of the `file` part. The optional `kind`
// field forces the kind; one that names no kind is refused.
func serveInspect(re *core.RequestEvent) error {
	if re.Auth == nil {
		return re.UnauthorizedError(msgSignIn, nil)
	}
	// A token minted before the account was disabled still authenticates, and a
	// raw route has no collection rule to refuse it.
	if re.Auth.GetBool("disabled") {
		return re.ForbiddenError(msgDisabled, nil)
	}
	// A body over the bound holds a file over the size limit.
	if re.Request.ContentLength > maxInspectBody {
		return re.Error(http.StatusRequestEntityTooLarge, api.ProblemTooBig, nil)
	}
	re.Request.Body = http.MaxBytesReader(re.Response, re.Request.Body, maxInspectBody)
	// The whole body stays in memory (the MaxBytesReader bounds it): the file
	// is never written to a temporary file.
	if err := re.Request.ParseMultipartForm(maxInspectBody); err != nil {
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			return re.Error(http.StatusRequestEntityTooLarge, api.ProblemTooBig, nil)
		}
		log.InfoContext(re.Request.Context(), "inspect: read the multipart body", "err", err)
		return re.BadRequestError(msgUnreadable, nil)
	}
	kind := re.Request.FormValue("kind")
	if _, known := qbo.KindByID(kind); kind != "" && !known {
		return re.BadRequestError(fmt.Sprintf(msgUnknownKindF, kind), nil)
	}
	file, header, err := re.Request.FormFile("file")
	if err != nil {
		return re.BadRequestError(msgNoFile, nil)
	}
	defer file.Close()
	// One byte over the limit is enough for Inspect to answer ProblemTooBig.
	data, err := io.ReadAll(io.LimitReader(file, api.MaxFileBytes+1))
	if err != nil {
		log.InfoContext(re.Request.Context(), "inspect: read the file part", "err", err)
		return re.BadRequestError(msgUnreadable, nil)
	}
	answer := qbo.Inspect(header.Filename, data, kind)
	if answer.Refused {
		log.InfoContext(re.Request.Context(), "inspect: file refused", "problem", answer.Problem, "bytes", len(data))
	}
	return re.JSON(http.StatusOK, answer)
}
