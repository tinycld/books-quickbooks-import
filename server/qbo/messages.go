package qbo

// The problems of a file. api.ProblemTooBig is the one the app shows too, so
// it lives in the payload package.
const (
	ProblemNoKind      = "No QuickBooks export has these column headings."
	ProblemNotTable    = "Not a CSV or Excel file."
	ProblemUnreadable  = "The file cannot be read."
	ProblemTooManyRows = "The file has more than 20,000 data rows."
	ProblemNoDataRows  = "The file has no data rows."
)

// fileProblem is an error whose text is a problem of the file, for the user.
type fileProblem string

func (p fileProblem) Error() string { return string(p) }
