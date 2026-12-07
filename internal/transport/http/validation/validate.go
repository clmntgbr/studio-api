package validation

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v3"
)

// Error is a request validation failure. The HTTP error handler renders it as
// 400 {"message": Message, "errors": Fields}.
type Error struct {
	Message string
	// Fields maps a JSON/query field name to its problem (nil when the body
	// could not be parsed at all).
	Fields map[string]string
}

func (e *Error) Error() string { return "validation: " + e.Message }

var validate *validator.Validate

func init() {
	validate = validator.New()
	validate.RegisterTagNameFunc(func(fld reflect.StructField) string {
		if name := tagName(fld, "json"); name != "" {
			return name
		}
		if name := tagName(fld, "query"); name != "" {
			return name
		}
		return fld.Name
	})
}

func tagName(fld reflect.StructField, key string) string {
	name := strings.SplitN(fld.Tag.Get(key), ",", 2)[0]
	if name == "" || name == "-" {
		return ""
	}
	return name
}

// StructValidator plugs the `validate` tags into Fiber: with it set in
// fiber.Config, every c.Bind() call validates the bound struct and returns an
// *Error on failure.
type StructValidator struct{}

func (StructValidator) Validate(out any) error {
	if err := validate.Struct(out); err != nil {
		return &Error{Message: "Validation failed", Fields: formatErrors(err)}
	}
	return nil
}

// BindBody parses the JSON body into dst; Fiber validates it with StructValidator.
func BindBody(c fiber.Ctx, dst any) error {
	return bindErr(c.Bind().Body(dst), "Invalid request body")
}

// BindAndValidateQuery parses the query string into dst; Fiber validates it with StructValidator.
func BindAndValidateQuery(c fiber.Ctx, dst any) error {
	return bindErr(c.Bind().Query(dst), "Invalid query parameters")
}

func bindErr(err error, parseMsg string) error {
	if err == nil {
		return nil
	}
	var ve *Error
	if errors.As(err, &ve) {
		return ve
	}
	return &Error{Message: parseMsg}
}

// Struct validates dst with its `validate` tags (for structs that are not bound
// by Fiber, e.g. a decoded webhook payload).
func Struct(_ fiber.Ctx, dst any) error {
	return StructValidator{}.Validate(dst)
}

func formatErrors(err error) map[string]string {
	out := make(map[string]string)
	var validationErrors validator.ValidationErrors
	if !errors.As(err, &validationErrors) {
		out["_error"] = err.Error()
		return out
	}

	for _, fieldErr := range validationErrors {
		out[fieldErr.Field()] = messageFor(fieldErr)
	}
	return out
}

func messageFor(fieldErr validator.FieldError) string {
	switch fieldErr.Tag() {
	case "required":
		return "is required"
	case "uuid":
		return "must be a valid UUID"
	case "email":
		return "must be a valid email"
	case "url":
		return "must be a valid URL"
	case "min":
		if fieldErr.Kind() == reflect.String {
			return fmt.Sprintf("must be at least %s characters", fieldErr.Param())
		}
		return fmt.Sprintf("must be at least %s", fieldErr.Param())
	case "max":
		if fieldErr.Kind() == reflect.String {
			return fmt.Sprintf("must be at most %s characters", fieldErr.Param())
		}
		return fmt.Sprintf("must be at most %s", fieldErr.Param())
	case "gte":
		return fmt.Sprintf("must be greater than or equal to %s", fieldErr.Param())
	case "lte":
		return fmt.Sprintf("must be less than or equal to %s", fieldErr.Param())
	case "oneof":
		return "is invalid"
	case "dive":
		return "contains invalid items"
	default:
		return fmt.Sprintf("failed on '%s' validation", fieldErr.Tag())
	}
}
