// Package matcher compares names with the rules in the configs.
package matcher

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/dlclark/regexp2"
)

// Operation is how a name is compared with a value.
type Operation string

const (
	Regex       Operation = "REGEX"
	Pattern     Operation = "PATTERN"
	Equals      Operation = "EQUALS"
	Contains    Operation = "CONTAINS"
	StartsWith  Operation = "STARTS_WITH"
	EndsWith    Operation = "ENDS_WITH"
	GreaterThan Operation = "GREATER_THAN"
)

// Values returns all operations.
func (Operation) Values() []string {
	return []string{
		string(Regex), string(Pattern), string(Equals), string(Contains), string(StartsWith), string(EndsWith),
		string(GreaterThan),
	}
}

// Validate returns an error if the value can't be used with the operation.
func (o Operation) Validate(value string) error {
	if o != Regex && o != Pattern {
		return nil
	}
	_, err := compile(value)
	return err
}

// Matches reports whether the name matches the value. Except for the regular expressions, it ignores the case.
func (o Operation) Matches(name, value string) bool {
	lowerName, lowerValue := strings.ToLower(name), strings.ToLower(value)
	switch o {
	case Regex, Pattern:
		return matchesRegex(name, value)
	case Equals:
		return lowerName == lowerValue
	case Contains:
		return strings.Contains(lowerName, lowerValue)
	case StartsWith:
		return strings.HasPrefix(lowerName, lowerValue)
	case EndsWith:
		return strings.HasSuffix(lowerName, lowerValue)
	case GreaterThan:
		return isGreater(name, value)
	}
	return false
}

func matchesRegex(name, value string) bool {
	expression, err := compile(value)
	if err != nil {
		return false
	}
	matches, err := expression.MatchString(name)
	return err == nil && matches
}

// compile uses regexp2 instead of Go's own regexp, because that one doesn't know lookaheads and back references.
func compile(expression string) (*regexp2.Regexp, error) {
	compiled, err := regexp2.Compile(`\A(?:`+expression+`)\z`, regexp2.None)
	if err != nil {
		return nil, fmt.Errorf("%q is not a valid regular expression: %w", expression, err)
	}
	return compiled, nil
}

func isGreater(name, value string) bool {
	number, err := strconv.ParseInt(name, 10, 32)
	if err != nil {
		return false
	}
	limit, err := strconv.ParseInt(value, 10, 32)
	return err == nil && number > limit
}

// Matcher is a rule for names.
type Matcher struct {
	Operation Operation `default:"STARTS_WITH"`
	Value     string
	Negate    bool
}

func (m *Matcher) Validate() error { return m.Operation.Validate(m.Value) }

// Matches reports whether the rule accepts the name.
func (m Matcher) Matches(name string) bool {
	return m.Operation.Matches(name, m.Value) != m.Negate
}
