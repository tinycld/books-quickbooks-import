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
	// The old layouts of the open items (spec 3.3.10) have no party column.
	ProblemOldOpenInvoices = "This is the Open Invoices report. Export the A/R Aging Detail report as of the starting date."
	ProblemOldUnpaidBills  = "This is the Unpaid Bills report. Export the A/P Aging Detail report as of the starting date."
)

// msgOpeningLinesDiffer is the Error of each balances row and each new
// transaction of the period while the lines of the history's own opening
// balance entry in Books differ from the lines the files give (spec 10.2.7).
const msgOpeningLinesDiffer = "The opening balances in Books do not agree with the files. Void the opening balance entry in Books, then import again."

// UnknownKindMessage is the refusal of a kind id that names no kind, from
// the inspect route and from Plan.
func UnknownKindMessage(id string) string {
	return fmt.Sprintf("The kind %q is not a QuickBooks export kind.", id)
}

// fileProblem is an error whose text is a problem of the file, for the user.
type fileProblem string

func (p fileProblem) Error() string { return string(p) }
