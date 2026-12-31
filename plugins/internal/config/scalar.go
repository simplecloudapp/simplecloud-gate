package config

import (
	"math"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Java reads YAML 1.1. There, for example, an unquoted "no" is false and 1.20 is the number 1.2.
var (
	yamlTrue  = regexp.MustCompile(`^(?:yes|Yes|YES|true|True|TRUE|on|On|ON)$`)
	yamlFalse = regexp.MustCompile(`^(?:no|No|NO|false|False|FALSE|off|Off|OFF)$`)
	yamlInt   = regexp.MustCompile(`^[-+]?(?:0b_*[01][01_]*|0[0-7_]+|0|[1-9][0-9_]*|0x[0-9a-fA-F_]+|[1-9][0-9_]*(?::[0-5]?[0-9])+)$`)
	yamlFloat = regexp.MustCompile(`^(?:[-+]?[0-9][0-9_]*\.[0-9_]*(?:[eE][-+]?[0-9]+)?|[-+]?[0-9][0-9_]*[eE][-+]?[0-9]+|\.[0-9][0-9_]*(?:[eE][-+]?[0-9]+)?)$`)
)

func isPlain(node *yaml.Node) bool {
	const quoted = yaml.DoubleQuotedStyle | yaml.SingleQuotedStyle | yaml.LiteralStyle | yaml.FoldedStyle | yaml.TaggedStyle
	return node.Kind == yaml.ScalarNode && node.Style&quoted == 0
}

func isNull(node *yaml.Node) bool { return node.Tag == "!!null" }

// scalarText returns the value as Java prints it after it was read.
func scalarText(node *yaml.Node) string {
	text := node.Value
	if !isPlain(node) {
		return text
	}
	switch {
	case yamlTrue.MatchString(text):
		return "true"
	case yamlFalse.MatchString(text):
		return "false"
	case yamlInt.MatchString(text):
		return intText(strings.ReplaceAll(text, "_", ""))
	case yamlFloat.MatchString(text):
		number, err := strconv.ParseFloat(strings.ReplaceAll(text, "_", ""), 64)
		if err != nil {
			return text
		}
		return floatText(number)
	}
	return text
}

func intText(text string) string {
	digits := strings.TrimLeft(text, "+-")
	number := new(big.Int)
	if strings.Contains(digits, ":") {
		// Numbers such as 1:30 have the base 60.
		for part := range strings.SplitSeq(digits, ":") {
			value, _ := strconv.ParseInt(part, 10, 64)
			number.Add(number.Mul(number, big.NewInt(60)), big.NewInt(value))
		}
	} else if _, ok := number.SetString(digits, 0); !ok {
		return text
	}
	if strings.HasPrefix(text, "-") {
		number.Neg(number)
	}
	return number.String()
}

// floatText is Java's Double.toString.
func floatText(number float64) string {
	size := math.Abs(number)
	if number == 0 || size >= 1e-3 && size < 1e7 {
		return withFraction(strconv.FormatFloat(number, 'f', -1, 64))
	}
	mantissa, exponent, found := strings.Cut(strconv.FormatFloat(number, 'e', -1, 64), "e")
	if !found {
		return "Infinity"
	}
	power, _ := strconv.Atoi(exponent)
	return withFraction(mantissa) + "E" + strconv.Itoa(power)
}

func withFraction(number string) string {
	if strings.Contains(number, ".") {
		return number
	}
	return number + ".0"
}

func parseBool(text string) (value, ok bool) {
	lower := strings.ToLower(text)
	if slices.Contains([]string{"true", "t", "yes", "y", "1"}, lower) {
		return true, true
	}
	if slices.Contains([]string{"false", "f", "no", "n", "0"}, lower) {
		return false, true
	}
	number, err := strconv.ParseFloat(text, 64)
	return number != 0, err == nil
}
