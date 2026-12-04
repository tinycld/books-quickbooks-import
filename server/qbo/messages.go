package qbo

import "fmt"

// The problems of a file. api.ProblemTooBig is the one the app shows too, so
// it lives in the payload package.
const (
	ProblemNoKind      = "No QuickBooks export has these column headings."
	ProblemNotTable    = "Not a CSV or Excel file."
	ProblemUnreadable  = "The file cannot be read."
	ProblemEncrypted   = "The Excel file has a password. Remove the password in Excel, then add the file again."
	ProblemOldExcel    = "The Excel file is from Excel 4.0 or older. Save it as .xlsx, then add the file again."
	ProblemTooManyRows = "The file has more than 20,000 data rows."
	ProblemNoDataRows  = "The file has no data rows."
	ProblemCutReport   = "QuickBooks Desktop cut this report at 32,768 rows. Export a shorter range of dates."
)

// UnknownKindMessage is the refusal of a kind id that names no kind, from
// the inspect route and from Plan.
func UnknownKindMessage(id string) string {
	return fmt.Sprintf("The kind %q is not a QuickBooks export kind.", id)
}

// fileProblem is an error whose text is a problem of the file, for the user.
type fileProblem string

func (p fileProblem) Error() string { return string(p) }
