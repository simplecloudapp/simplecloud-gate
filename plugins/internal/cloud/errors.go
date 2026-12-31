package cloud

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	cloudapi "github.com/simplecloudapp/cloud-api/go"
	"github.com/simplecloudapp/cloud-api/go/generated"
)

const maxErrorBody = 200

// Error is a failed request to the controller.
type Error struct {
	// Status is the HTTP status, or 0 if the controller didn't answer.
	Status int
	// Message is what the controller answered.
	Message string
	Err     error
}

func (e *Error) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return e.Err.Error()
}

func (e *Error) Unwrap() error { return e.Err }

// Result turns the results of a client's method into a value and an *Error.
func Result[T any](value T, response *http.Response, err error) (T, error) {
	if err == nil {
		return value, nil
	}
	failure := &Error{Err: err}
	if response != nil {
		failure.Status = response.StatusCode
	}
	if errors.Is(err, cloudapi.ErrNotFound) {
		failure.Status = http.StatusNotFound
	}
	var answer *generated.GenericOpenAPIError
	if errors.As(err, &answer) && failure.Status >= 300 {
		failure.Message = answerMessage(answer.Body())
	}
	return value, failure
}

func answerMessage(body []byte) string {
	var answer struct{ Error string }
	if json.Unmarshal(body, &answer) == nil && strings.TrimSpace(answer.Error) != "" {
		return answer.Error
	}
	text := strings.TrimSpace(string(body))
	if text == "" {
		return "Controller request failed"
	}
	return text[:min(len(text), maxErrorBody)]
}

// IsNotFound reports whether the controller doesn't know what was asked for.
func IsNotFound(err error) bool {
	var failure *Error
	return errors.As(err, &failure) && failure.Status == http.StatusNotFound
}

var (
	statusSuffix  = regexp.MustCompile(`\s*\(\d+\)$`)
	unavailable   = []int{408, 429, 502, 503, 504}
	internalError = "an internal error occurred"
)

// Reason describes the error for the end of a sentence, such as "The command failed because <reason>."
func Reason(err error) string {
	var failure *Error
	switch {
	case !errors.As(err, &failure):
		return internalError
	case failure.Status == 0:
		return "the controller is not reachable"
	case slices.Contains(unavailable, failure.Status):
		return "the controller is currently unavailable"
	default:
		return endOfSentence(failure.Error())
	}
}

func endOfSentence(message string) string {
	message = strings.TrimRight(strings.TrimSpace(statusSuffix.ReplaceAllString(message, "")), ".")
	if strings.TrimSpace(message) == "" {
		return "an unknown error occurred"
	}
	first, size := utf8.DecodeRuneInString(message)
	if second, _ := utf8.DecodeRuneInString(message[size:]); unicode.IsUpper(second) {
		// An abbreviation, such as "UUID is missing".
		return message
	}
	return string(unicode.ToLower(first)) + message[size:]
}
