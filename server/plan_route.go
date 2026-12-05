package booksquickbooksimport

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"tinycld.org/packages/books-quickbooks-import/api"
	"tinycld.org/packages/books-quickbooks-import/qbo"
)

// maxPlanBody is the largest plan request: 12 × (a file of the size limit +
// 1 MB), 132 MB. A plan reads at most 22 files (one of each kind, and 12 of the
// Journal), and a body over the limit is msgPlanTooBig: the files of a real
// plan are far under the size limit each, and the room covers the request
// field with its snapshot and the multipart framing.
const maxPlanBody = 12 * (api.MaxFileBytes + 1<<20)

const (
	msgPlanTooBig     = "The files are over the size limit of a plan."
	msgNoRequest      = "The request field is missing or is not valid."
	msgMissingPartF   = "The request names the file part %q, which the request does not have."
	msgPlanFileCountF = "A plan reads at most %d files."
)

// servePlan answers the plan of the files of the request. It reads no
// collection: the snapshot of Books comes with the request.
func servePlan(re *core.RequestEvent) error {
	if re.Auth == nil {
		return re.UnauthorizedError(msgSignIn, nil)
	}
	// A token minted before the account was disabled still authenticates, and a
	// raw route has no collection rule to refuse it.
	if re.Auth.GetBool("disabled") {
		return re.ForbiddenError(msgDisabled, nil)
	}
	if re.Request.ContentLength > maxPlanBody {
		return re.Error(http.StatusRequestEntityTooLarge, msgPlanTooBig, nil)
	}
	re.Request.Body = http.MaxBytesReader(re.Response, re.Request.Body, maxPlanBody)
	// The whole body stays in memory (the MaxBytesReader bounds it): no file
	// is written to a temporary file.
	if err := re.Request.ParseMultipartForm(maxPlanBody); err != nil {
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			return re.Error(http.StatusRequestEntityTooLarge, msgPlanTooBig, nil)
		}
		log.InfoContext(re.Request.Context(), "plan: read the multipart body", "err", err)
		return re.BadRequestError(msgUnreadable, nil)
	}
	var req api.PlanRequest
	if err := json.Unmarshal([]byte(re.Request.FormValue("request")), &req); err != nil {
		return re.BadRequestError(msgNoRequest, nil)
	}
	// One file of each kind, and up to MaxJournalFiles of the Journal kind.
	if maxFiles := len(qbo.Kinds()) - 1 + api.MaxJournalFiles; len(req.Files) > maxFiles {
		return re.BadRequestError(fmt.Sprintf(msgPlanFileCountF, maxFiles), nil)
	}
	files := make([]qbo.File, 0, len(req.Files))
	for _, f := range req.Files {
		file, refusal, err := planFileOf(re, f)
		if err != nil {
			return err
		}
		if refusal != "" {
			return planRefusal(refusal)
		}
		files = append(files, file)
	}
	plan, err := qbo.Planner{NewID: core.GenerateDefaultRandomId}.Plan(req, files)
	if err != nil {
		return planRefusal(err.Error())
	}
	return re.JSON(http.StatusOK, plan)
}

// planRefusal is a 400 with the message as it is. re.BadRequestError would
// make its first letter a capital, and a refusal of a file starts with the
// file's name ("notes.pdf: Not a CSV or Excel file."). Every message of the
// planner ends with a period already.
func planRefusal(message string) error {
	return &router.ApiError{Status: http.StatusBadRequest, Message: message, Data: map[string]any{}}
}

// planFileOf reads the part of one file of the request. It answers the
// refusal of a missing part or of a file that Inspect refuses.
func planFileOf(re *core.RequestEvent, f api.PlanFile) (qbo.File, string, error) {
	part, header, err := re.Request.FormFile(f.Part)
	if err != nil {
		return qbo.File{}, fmt.Sprintf(msgMissingPartF, f.Part), nil
	}
	defer part.Close()
	// One byte over the limit is enough for Inspect to answer ProblemTooBig.
	data, err := io.ReadAll(io.LimitReader(part, api.MaxFileBytes+1))
	if err != nil {
		log.InfoContext(re.Request.Context(), "plan: read a file part", "err", err)
		return qbo.File{}, "", re.BadRequestError(msgUnreadable, nil)
	}
	if inspected := qbo.Inspect(header.Filename, data, f.Kind); inspected.Refused {
		return qbo.File{}, fmt.Sprintf("%s: %s", header.Filename, inspected.Problem), nil
	}
	return qbo.File{Kind: f.Kind, Name: header.Filename, Data: data, Mapping: f.Mapping, DateFormat: f.DateFormat}, "", nil
}
