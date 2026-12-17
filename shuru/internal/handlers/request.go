package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"shuru/internal/domain"
	"shuru/pkg/validator"
)

const maxBodyBytes = 1 << 20 // 1 MiB

// DecodeAndValidate decodes a JSON body into T and validates it with the
// struct's `validate` tags. Errors are returned as *domain.AppError.
func DecodeAndValidate[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var v T
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()

	if err := dec.Decode(&v); err != nil {
		if errors.Is(err, io.EOF) {
			return v, domain.NewError(domain.KindInvalidInput, "request body is empty")
		}
		return v, domain.WrapError(domain.KindInvalidInput, fmt.Sprintf("invalid JSON body: %v", err), err)
	}
	if dec.More() {
		return v, domain.NewError(domain.KindInvalidInput, "request body must contain a single JSON object")
	}

	if err := validator.Struct(v); err != nil {
		if fes := validator.FormatErrors(err); fes != nil {
			return v, domain.WrapError(domain.KindValidation, "request validation failed", err).WithDetails(fes)
		}
		return v, domain.WrapError(domain.KindInternal, "validation error", err)
	}
	return v, nil
}
