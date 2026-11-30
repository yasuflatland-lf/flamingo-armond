# GORM v1 string-typed primary key with DB-generated UUID requires `default:` tag

> Part of the [Go library gotchas](../../../.claude/rules/go-library-gotchas.md) rules.

GORM's `BeforeCreate` hook auto-generates a UUID when a primary key field is a `string` type and is zero-valued — but only when the field carries `gorm:"default:..."` in its tag. Without the tag, GORM leaves the field empty and the INSERT fails.

The application supplies the UUID before calling `Create` for every current repository model, including `gormUser` and `gormCard`, so none needs a `default:` tag for its ID. Any future model that relies on the database to generate its UUID must include the `default:` tag on its ID field.
