package variables

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	MaxTemplateBytes = 32 << 10
	MaxOutputBytes   = 64 << 10
	MaxTokens        = 64
	MaxTokenBytes    = 128
)

var tokenKeyPattern = regexp.MustCompile(
	`^[A-Za-z][A-Za-z0-9_.-]*(?:\[[A-Za-z0-9_.:-]+\])*$`,
)

type ErrorCode string

const (
	ErrorCodeMalformed       ErrorCode = "MALFORMED_TEMPLATE"
	ErrorCodeUnknown         ErrorCode = "UNKNOWN_VARIABLE"
	ErrorCodeUnavailable     ErrorCode = "VARIABLE_UNAVAILABLE"
	ErrorCodeInvalidValue    ErrorCode = "INVALID_VARIABLE_VALUE"
	ErrorCodeCycle           ErrorCode = "VARIABLE_CYCLE"
	ErrorCodeResolutionLimit ErrorCode = "RESOLUTION_LIMIT_EXCEEDED"
	ErrorCodeInvalidProvider ErrorCode = "INVALID_PROVIDER"
	ErrorCodeDestination     ErrorCode = "INVALID_DESTINATION"
	ErrorCodeOutputLimit     ErrorCode = "OUTPUT_LIMIT_EXCEEDED"
	ErrorCodeProviderTimeout ErrorCode = "PROVIDER_TIMEOUT"
)

type Error struct {
	Code   ErrorCode
	Key    string
	Detail string
}

func (e *Error) Error() string {
	if e.Key == "" {
		return fmt.Sprintf("%s: %s", e.Code, e.Detail)
	}
	return fmt.Sprintf("%s (%s): %s", e.Code, e.Key, e.Detail)
}

func newError(code ErrorCode, key string, detail string) *Error {
	return &Error{Code: code, Key: key, Detail: detail}
}

type SegmentKind string

const (
	SegmentLiteral SegmentKind = "literal"
	SegmentToken   SegmentKind = "token"
)

type Segment struct {
	Kind  SegmentKind
	Text  string
	Key   string
	Start int
	End   int
}

func Parse(source string) ([]Segment, error) {
	if len(source) > MaxTemplateBytes {
		return nil, newError(
			ErrorCodeMalformed,
			"",
			fmt.Sprintf("template exceeds %d bytes", MaxTemplateBytes),
		)
	}
	if !utf8.ValidString(source) {
		return nil, newError(ErrorCodeMalformed, "", "template is not valid UTF-8")
	}

	segments := make([]Segment, 0, 8)
	var literal strings.Builder
	flushLiteral := func() {
		if literal.Len() == 0 {
			return
		}
		segments = append(segments, Segment{Kind: SegmentLiteral, Text: literal.String()})
		literal.Reset()
	}
	tokenCount := 0
	for index := 0; index < len(source); {
		switch {
		case strings.HasPrefix(source[index:], "{{"):
			literal.WriteByte('{')
			index += 2
		case strings.HasPrefix(source[index:], "}}"):
			literal.WriteByte('}')
			index += 2
		case source[index] == '{':
			flushLiteral()
			end := strings.IndexByte(source[index+1:], '}')
			if end < 0 {
				return nil, newError(
					ErrorCodeMalformed,
					"",
					fmt.Sprintf("unclosed token at byte %d", index),
				)
			}
			end += index + 1
			if end == index+1 {
				return nil, newError(
					ErrorCodeMalformed,
					"",
					fmt.Sprintf("empty token at byte %d", index),
				)
			}
			rawKey := strings.TrimSpace(source[index+1 : end])
			if len(rawKey) > MaxTokenBytes {
				return nil, newError(
					ErrorCodeMalformed,
					rawKey,
					fmt.Sprintf("token key exceeds %d bytes", MaxTokenBytes),
				)
			}
			if err := validateTokenKey(rawKey); err != nil {
				return nil, err
			}
			tokenCount++
			if tokenCount > MaxTokens {
				return nil, newError(
					ErrorCodeMalformed,
					rawKey,
					fmt.Sprintf("template exceeds %d tokens", MaxTokens),
				)
			}
			segments = append(segments, Segment{
				Kind: SegmentToken, Key: rawKey, Start: index, End: end + 1,
			})
			index = end + 1
		case source[index] == '}':
			return nil, newError(
				ErrorCodeMalformed,
				"",
				fmt.Sprintf("unescaped closing brace at byte %d", index),
			)
		default:
			literal.WriteByte(source[index])
			index++
		}
	}
	flushLiteral()
	if len(segments) == 1 {
		segments[0].Start = 0
		segments[0].End = len(source)
	}
	return segments, nil
}

func validateTokenKey(key string) error {
	if key == "" {
		return newError(ErrorCodeMalformed, "", "token key is empty")
	}
	if len(key) > MaxTokenBytes {
		return newError(ErrorCodeMalformed, key, "token key is too long")
	}
	if !tokenKeyPattern.MatchString(key) {
		return newError(ErrorCodeMalformed, key, "token keys are case-sensitive dotted lookup paths")
	}
	return nil
}
