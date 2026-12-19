# Caller-supplied sentinels in a shared error translator

> Part of the [DDD patterns](../../../.claude/rules/ddd-patterns.md) rules.

## Why

A bio and a master cardgroup description both allow an explicit clear.
Each has its own grapheme cap and error sentinel. The usecase layer needs
to report the correct field and limit when validation fails.

## What

In [validators.go](../../../backend/internal/usecase/validators.go),
`translateBioErr` and `translateDescriptionErr` supply the field name,
domain limit, sentinel and wrapping context to one helper.

```go
func translateTrinaryTextErr(err error, field string, max int, tooLong error, wrap string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, tooLong) {
		return ucerr.NewValidationError(field, fmt.Sprintf("%s must be at most %d characters", field, max))
	}
	return eris.Wrap(err, wrap)
}

// translateBioErr maps domain Bio sentinels into usecase-layer typed errors.
// Unexpected errors are wrapped with eris. Returns nil when err is nil.
func translateBioErr(err error) error {
	return translateTrinaryTextErr(err, "bio", domain.BioMax, domain.ErrBioTooLong, "usecase: translate bio error")
}

func translateDescriptionErr(err error) error {
	return translateTrinaryTextErr(err, "description", domain.DescriptionMax, domain.ErrDescriptionTooLong, "usecase: translate description error")
}
```

Only the supplied sentinel matches the validation branch. For example,
`translateBioErr` wraps `domain.ErrDescriptionTooLong` as an unexpected
error because it cannot describe a bio validation failure.

## Domain validation

[Bio and Description](trinary-value-object.md) use `bioRule` and
`descriptionRule` to validate non-nil input. The parser panics if `tooLong` is nil.
A nil `required` permits an empty value after trimming.
`ParseCardFront` and `ParseCardBack` each supply both errors through
their own rules and return the same `CardText` type.
