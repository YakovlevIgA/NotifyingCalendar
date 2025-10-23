package validator

import (
	"context"
	"errors"
	"regexp"

	v "github.com/go-playground/validator/v10"
	"third/internal/dto"
)

var global *v.Validate

const tagRegex = `^#[a-z0-9_\-]+$`

func init() {
	SetValidator(New())
}

func New() *v.Validate {
	validate := v.New()
	_ = validate.RegisterValidation("tag", validateTag)
	validate.RegisterStructValidation(eventCreateStructLevelValidation, dto.EventCreate{})
	return validate
}

func SetValidator(validate *v.Validate) {
	global = validate
}

func Validator() *v.Validate {
	return global
}

func validateTag(fl v.FieldLevel) bool {
	re := regexp.MustCompile(tagRegex)
	return re.MatchString(fl.Field().String())
}

func eventCreateStructLevelValidation(sl v.StructLevel) {
	event := sl.Current().Interface().(dto.EventCreate)

	if event.Title == "" {
		sl.ReportError(event.Title, "Title", "title", "required", "")
	}

	if event.StartTime.IsZero() {
		sl.ReportError(event.StartTime, "StartTime", "start_time", "required", "")
	}

	if event.EndTime.IsZero() {
		sl.ReportError(event.EndTime, "EndTime", "end_time", "required", "")
	}

	if !event.StartTime.IsZero() && !event.EndTime.IsZero() && event.EndTime.Before(event.StartTime) {
		sl.ReportError(event.EndTime, "EndTime", "end_time", "gtefield", "StartTime")
	}
}

func Validate(ctx context.Context, structure any) *dto.Error {
	err := Validator().StructCtx(ctx, structure)
	if err == nil {
		return nil
	}

	var vErrors v.ValidationErrors
	if !errors.As(err, &vErrors) || len(vErrors) == 0 {
		return &dto.Error{
			Code: dto.FieldBadFormat,
			Desc: "unknown validation error",
		}
	}

	validationError := vErrors[0]
	code := dto.FieldBadFormat
	desc := ""

	switch validationError.Tag() {
	case "required":
		desc = "field is required: " + validationError.Field()
	case "max":
		desc = "field exceeds maximum length: " + validationError.Field()
	case "min":
		desc = "field below minimum length: " + validationError.Field()
	case "lt", "lte":
		desc = "field exceeds maximum value: " + validationError.Field()
	case "gt", "gte":
		desc = "field below minimum value: " + validationError.Field()
	case "tag":
		desc = "invalid tag format: " + validationError.Field()
	case "eqfield", "nefield", "gtfield", "ltfield", "gtefield", "ltefield":
		desc = "field value is invalid relative to another field: " + validationError.Field()
	default:
		desc = "unknown validation error: " + validationError.Field()
	}

	return &dto.Error{
		Code: code,
		Desc: desc,
	}
}
