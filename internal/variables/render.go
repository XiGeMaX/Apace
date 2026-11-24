package variables

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/xigemax/apace/internal/domain"
)

type Destination string

const (
	DestinationText         Destination = "text"
	DestinationURL          Destination = "url"
	DestinationURLComponent Destination = "url_component"
	DestinationJSON         Destination = "json"
	DestinationHeader       Destination = "header"
	DestinationScriptArg    Destination = "script_argument"
)

type RenderOptions struct {
	Destination     Destination
	RedactSensitive bool
}

type RenderResult struct {
	Output      string
	Destination Destination
	Traces      []domain.VariableTrace
}

func NormalizeDestination(value string) (Destination, error) {
	switch Destination(strings.ToLower(strings.TrimSpace(value))) {
	case DestinationText, "":
		return DestinationText, nil
	case DestinationURL, "webhook_url", "url_template":
		return DestinationURL, nil
	case DestinationURLComponent, "query", "path":
		return DestinationURLComponent, nil
	case DestinationJSON, "webhook_body", "body":
		return DestinationJSON, nil
	case DestinationHeader, "webhook_header":
		return DestinationHeader, nil
	case DestinationScriptArg, "script", "argv":
		return DestinationScriptArg, nil
	default:
		return "", newError(
			ErrorCodeDestination,
			"",
			"destination must be text, url, url_component, json, header, or script_argument",
		)
	}
}

func Render(
	ctx context.Context,
	registry *Registry,
	template string,
	options RenderOptions,
) (RenderResult, error) {
	destination := options.Destination
	if destination == "" {
		destination = DestinationText
	}
	segments, err := Parse(template)
	if err != nil {
		return RenderResult{}, err
	}
	var output strings.Builder
	traces := make([]domain.VariableTrace, 0)
	for _, segment := range segments {
		if segment.Kind == SegmentLiteral {
			output.WriteString(segment.Text)
		} else {
			resolved, err := registry.Resolve(ctx, segment.Key)
			if err != nil {
				return RenderResult{}, err
			}
			value := resolved.Value
			masked := resolved.Sensitive && options.RedactSensitive
			if masked {
				value = "[REDACTED]"
			}
			encoded, err := encodeValue(value, resolved, destination, template, segment)
			if err != nil {
				return RenderResult{}, err
			}
			output.WriteString(encoded)
			traces = append(traces, domain.VariableTrace{
				Key:         segment.Key,
				Token:       "{" + segment.Key + "}",
				Start:       segment.Start,
				End:         segment.End,
				Type:        string(resolved.Type),
				Unit:        resolved.Unit,
				Source:      resolved.Source,
				CacheState:  resolved.CacheState,
				ResolvedAt:  resolved.ResolvedAt,
				Sensitive:   resolved.Sensitive,
				ValueMasked: masked,
			})
		}
		if output.Len() > MaxOutputBytes {
			return RenderResult{}, newError(
				ErrorCodeOutputLimit,
				segment.Key,
				fmt.Sprintf("rendered output exceeds %d bytes", MaxOutputBytes),
			)
		}
	}
	rendered := output.String()
	if err := validateDestinationOutput(rendered, destination); err != nil {
		return RenderResult{}, err
	}
	return RenderResult{Output: rendered, Destination: destination, Traces: traces}, nil
}

func FormatValue(value any, valueType ValueType, unit string) string {
	var formatted string
	switch typed := value.(type) {
	case string:
		formatted = typed
	case bool:
		formatted = strconv.FormatBool(typed)
	case int:
		formatted = strconv.Itoa(typed)
	case int32:
		formatted = strconv.FormatInt(int64(typed), 10)
	case int64:
		formatted = strconv.FormatInt(typed, 10)
	case uint:
		formatted = strconv.FormatUint(uint64(typed), 10)
	case uint32:
		formatted = strconv.FormatUint(uint64(typed), 10)
	case uint64:
		formatted = strconv.FormatUint(typed, 10)
	case float32:
		formatted = strconv.FormatFloat(float64(typed), 'f', -1, 32)
	case float64:
		formatted = strconv.FormatFloat(typed, 'f', -1, 64)
	default:
		encoded, _ := json.Marshal(typed)
		formatted = string(encoded)
	}
	if unit != "" && valueType != ValueTypeJSON {
		formatted += " " + unit
	}
	return formatted
}

func encodeValue(
	value any,
	resolved ResolvedValue,
	destination Destination,
	template string,
	segment Segment,
) (string, error) {
	formatted := FormatValue(value, resolved.Type, resolved.Unit)
	switch destination {
	case DestinationJSON:
		if insideJSONString(template, segment.Start) {
			encoded, err := json.Marshal(formatted)
			if err != nil {
				return "", newError(ErrorCodeInvalidValue, resolved.Source, err.Error())
			}
			raw := string(encoded)
			return raw[1 : len(raw)-1], nil
		}
		if resolved.Type == ValueTypeJSON {
			if text, ok := value.(string); ok {
				if !json.Valid([]byte(text)) {
					return "", newError(
						ErrorCodeInvalidValue,
						resolved.Source,
						"JSON variable is not valid JSON",
					)
				}
				return text, nil
			}
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return "", newError(ErrorCodeInvalidValue, resolved.Source, err.Error())
		}
		return string(encoded), nil
	case DestinationURL:
		return formatted, nil
	case DestinationURLComponent:
		return url.QueryEscape(formatted), nil
	case DestinationHeader:
		if strings.ContainsAny(formatted, "\r\n\x00") {
			return "", newError(
				ErrorCodeDestination,
				resolved.Source,
				"header values cannot contain CR, LF, or NUL",
			)
		}
		return formatted, nil
	case DestinationScriptArg:
		if strings.ContainsRune(formatted, '\x00') {
			return "", newError(
				ErrorCodeDestination,
				resolved.Source,
				"script arguments cannot contain NUL",
			)
		}
		return formatted, nil
	default:
		return formatted, nil
	}
}

func insideJSONString(template string, position int) bool {
	inString := false
	escaped := false
	for index := 0; index < position && index < len(template); index++ {
		char := template[index]
		if escaped {
			escaped = false
			continue
		}
		if inString && char == '\\' {
			escaped = true
			continue
		}
		if char == '"' {
			inString = !inString
		}
	}
	return inString
}

func validateDestinationOutput(output string, destination Destination) error {
	if len(output) > MaxOutputBytes {
		return newError(ErrorCodeOutputLimit, "", "rendered output is too large")
	}
	switch destination {
	case DestinationJSON:
		if !json.Valid([]byte(output)) {
			return newError(ErrorCodeDestination, "", "rendered JSON is invalid")
		}
	case DestinationURL:
		parsed, err := url.Parse(output)
		if err != nil ||
			(parsed.Scheme != "http" && parsed.Scheme != "https") ||
			parsed.Host == "" {
			return newError(ErrorCodeDestination, "", "rendered URL must be an absolute HTTP(S) URL")
		}
		if parsed.User != nil {
			return newError(ErrorCodeDestination, "", "rendered URL cannot contain userinfo")
		}
	case DestinationHeader:
		if strings.ContainsAny(output, "\r\n\x00") {
			return newError(ErrorCodeDestination, "", "header value contains control characters")
		}
		if !utf8.ValidString(output) {
			return newError(ErrorCodeDestination, "", "header value is not valid UTF-8")
		}
	}
	return nil
}
