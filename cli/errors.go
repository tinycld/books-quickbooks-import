package cli

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"tinycld.org/cli/exitcode"
	"tinycld.org/cli/output"
)

// errorDoc is the one document a failed command writes to stdout with --json,
// so an agent that parses stdout always gets JSON: the result, or this.
type errorDoc struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	// Code is the name of the exit code: usage, auth, forbidden, not_found,
	// refused, unavailable or failed.
	Code string `json:"code"`
	// Exit is the process exit code.
	Exit int `json:"exit"`
	// Message says what went wrong.
	Message string `json:"message"`
}

// usagef is an error for a call that is wrong before anything is sent: exit 2.
func usagef(format string, a ...any) error {
	return exitcode.New(exitcode.Usage, fmt.Errorf(format, a...))
}

// report is the last step of every command. It gives err its exit code, and
// with --json writes the error document to stdout. The shell prints
// "Error: …" on stderr and exits.
func report(cmd *cobra.Command, o output.Options, err error) error {
	if err == nil {
		return nil
	}
	classified := exitcode.Classify(err)
	if o.Format == output.JSON {
		enc := json.NewEncoder(cmd.OutOrStdout())
		enc.SetIndent("", "    ")
		if encErr := enc.Encode(errorDoc{Error: bodyOf(err)}); encErr != nil {
			return errors.Join(classified, encErr)
		}
	}
	return classified
}

func bodyOf(err error) errorBody {
	code := exitcode.Of(exitcode.Classify(err))
	return errorBody{Code: exitcode.Name(code), Exit: code, Message: err.Error()}
}
