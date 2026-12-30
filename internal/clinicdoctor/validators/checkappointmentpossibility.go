package validators

import (
	"fmt"
	"reflect"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

// CheckAppointmentPossibilityFilters validates that `filters` is a valid, non-empty MongoDB filter
// matching `targetStruct`'s JSON tags, collecting all validation errors into `errs`.
func CheckAppointmentPossibilityFilters(filters bson.M, targetStruct any) map[string]string {
	errs := make(map[string]string)

	if len(filters) == 0 {
		errs["filters"] = "at least one filter must be provided"
		return errs
	}

	if targetStruct == nil {
		errs["targetStruct"] = "target struct cannot be nil"
		return errs
	}

	st := reflect.TypeOf(targetStruct)
	if st.Kind() == reflect.Ptr {
		st = st.Elem()
	}
	if st.Kind() != reflect.Struct {
		errs["targetStruct"] = "expected a struct or pointer to a struct"
		return errs
	}

	allowedFields := extractJSONFields(st)

	for key, val := range filters {
		expectedType, ok := allowedFields[key]
		if !ok {
			errs[key] = fmt.Sprintf("invalid filter key: %q is not allowed", key)
			continue
		}

		validateFieldFilter(key, val, expectedType, errs)
	}

	if len(errs) > 0 {
		return errs
	}
	return nil
}

// extractJSONFields extracts exported fields with `json` tags (including embedded structs).
func extractJSONFields(st reflect.Type) map[string]reflect.Type {
	fields := make(map[string]reflect.Type)
	for i := 0; i < st.NumField(); i++ {
		field := st.Field(i)
		if !field.IsExported() {
			continue
		}

		// Support embedded structs
		if field.Anonymous {
			ft := field.Type
			if ft.Kind() == reflect.Ptr {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				for k, v := range extractJSONFields(ft) {
					fields[k] = v
				}
				continue
			}
		}

		tag := field.Tag.Get("json")
		if tag == "" {
			continue
		}
		name := strings.Split(tag, ",")[0]
		if name != "" && name != "-" {
			fields[name] = field.Type
		}
	}
	return fields
}

// validateFieldFilter validates a single field's filter value or MongoDB operator expression,
// recording all discovered errors into `errs`.
func validateFieldFilter(path string, val any, expectedType reflect.Type, errs map[string]string) {
	if val == nil {
		errs[path] = fmt.Sprintf("filter %q cannot be nil", path)
		return
	}

	rv := reflect.ValueOf(val)
	if rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			errs[path] = fmt.Sprintf("filter %q cannot be nil", path)
			return
		}
		rv = rv.Elem()
	}

	targetType := expectedType
	if targetType.Kind() == reflect.Ptr {
		targetType = targetType.Elem()
	}

	// Case 1: Target field is a slice (e.g., []string or []models.ConsultationTimings)
	if targetType.Kind() == reflect.Slice {
		elemType := targetType.Elem()
		if elemType.Kind() == reflect.Ptr {
			elemType = elemType.Elem()
		}

		// 1a. Exact slice passed: validate non-empty and verify every element is non-zero
		if rv.Type().AssignableTo(targetType) {
			if rv.Len() == 0 {
				errs[path] = fmt.Sprintf("filter %q cannot be an empty slice", path)
				return
			}
			for i := 0; i < rv.Len(); i++ {
				elemPath := fmt.Sprintf("%s[%d]", path, i)
				validateScalarOrStruct(elemPath, rv.Index(i).Interface(), elemType, errs)
			}
			return
		}

		// 1b. Single element passed for a slice field (MongoDB matches array containing this element)
		if rv.Type().AssignableTo(elemType) {
			checkNonZero(path, rv, errs)
			return
		}

		// 1c. MongoDB operator map on a slice field ($elemMatch or $in)
		if opMap, ok := toBsonM(rv.Interface()); ok {
			validateSliceOperators(path, opMap, elemType, errs)
			return
		}

		errs[path] = fmt.Sprintf("invalid type for %q: got %s, expected %s, %s, or valid MongoDB operator", path, rv.Type(), targetType, elemType)
		return
	}

	// Case 2: Target field is a scalar or struct, and value is a MongoDB operator map (e.g., $gt, $lte, $in)
	if opMap, ok := toBsonM(rv.Interface()); ok && targetType.Kind() != reflect.Struct {
		validateScalarOperators(path, opMap, targetType, errs)
		return
	}
	// Note: time.Time is a struct in Go, so handle operator maps on time.Time fields as well
	if opMap, ok := toBsonM(rv.Interface()); ok && targetType == reflect.TypeOf(time.Time{}) {
		validateScalarOperators(path, opMap, targetType, errs)
		return
	}

	// Case 3: Direct scalar or struct value
	validateScalarOrStruct(path, rv.Interface(), targetType, errs)
}

// validateScalarOrStruct checks type assignability and non-zero value.
func validateScalarOrStruct(path string, val any, targetType reflect.Type, errs map[string]string) {
	if val == nil {
		errs[path] = fmt.Sprintf("filter %q cannot be nil", path)
		return
	}

	rv := reflect.ValueOf(val)
	if rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			errs[path] = fmt.Sprintf("filter %q cannot be nil", path)
			return
		}
		rv = rv.Elem()
	}

	if !rv.Type().AssignableTo(targetType) {
		errs[path] = fmt.Sprintf("invalid type for %q: got %s, expected %s", path, rv.Type(), targetType)
		return
	}

	checkNonZero(path, rv, errs)
}

// validateScalarOperators validates MongoDB comparison/array operators ($eq, $ne, $gt, $gte, $lt, $lte, $in, $nin).
func validateScalarOperators(path string, opMap bson.M, targetType reflect.Type, errs map[string]string) {
	if len(opMap) == 0 {
		errs[path] = fmt.Sprintf("operator map for %q cannot be empty", path)
		return
	}

	for op, opVal := range opMap {
		opPath := fmt.Sprintf("%s.%s", path, op)
		switch op {
		case "$eq", "$ne", "$gt", "$gte", "$lt", "$lte":
			validateScalarOrStruct(opPath, opVal, targetType, errs)

		case "$in", "$nin":
			validateSliceOfType(opPath, opVal, targetType, errs)

		default:
			errs[opPath] = fmt.Sprintf("unsupported MongoDB operator %q on %q", op, path)
		}
	}
}

// validateSliceOperators validates MongoDB operators on slice fields ($elemMatch, $in, $nin).
func validateSliceOperators(path string, opMap bson.M, elemType reflect.Type, errs map[string]string) {
	if len(opMap) == 0 {
		errs[path] = fmt.Sprintf("operator map for %q cannot be empty", path)
		return
	}

	for op, opVal := range opMap {
		opPath := fmt.Sprintf("%s.%s", path, op)
		switch op {
		case "$elemMatch":
			if elemType.Kind() != reflect.Struct {
				errs[opPath] = fmt.Sprintf("$elemMatch is only supported on slice of structs, got []%s", elemType)
				continue
			}
			innerMap, ok := toBsonM(opVal)
			if !ok || len(innerMap) == 0 {
				errs[opPath] = fmt.Sprintf("%q must be a non-empty bson.M", opPath)
				continue
			}
			allowedSubFields := extractJSONFields(elemType)
			for subKey, subVal := range innerMap {
				subPath := fmt.Sprintf("%s.%s", opPath, subKey)
				subExpectedType, allowed := allowedSubFields[subKey]
				if !allowed {
					errs[subPath] = fmt.Sprintf("invalid field %q inside %q", subKey, opPath)
					continue
				}
				validateFieldFilter(subPath, subVal, subExpectedType, errs)
			}

		case "$in", "$nin":
			validateSliceOfType(opPath, opVal, elemType, errs)

		default:
			errs[opPath] = fmt.Sprintf("unsupported MongoDB operator %q on slice field %q", op, path)
		}
	}
}

// validateSliceOfType ensures `val` is a non-empty slice/array whose elements match `elemType` and are non-zero.
func validateSliceOfType(path string, val any, elemType reflect.Type, errs map[string]string) {
	if val == nil {
		errs[path] = fmt.Sprintf("%q cannot be nil", path)
		return
	}
	rv := reflect.ValueOf(val)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		errs[path] = fmt.Sprintf("%q expects a slice of %s, got %s", path, elemType, rv.Type())
		return
	}
	if rv.Len() == 0 {
		errs[path] = fmt.Sprintf("%q cannot be empty", path)
		return
	}
	for i := 0; i < rv.Len(); i++ {
		elemPath := fmt.Sprintf("%s[%d]", path, i)
		validateScalarOrStruct(elemPath, rv.Index(i).Interface(), elemType, errs)
	}
}

// toBsonM normalizes bson.M or map[string]any into bson.M.
func toBsonM(v any) (bson.M, bool) {
	switch m := v.(type) {
	case bson.M:
		return m, true
	case map[string]any:
		return bson.M(m), true
	default:
		return nil, false
	}
}

// checkNonZero rejects zero values, including time.Time{}.UTC().
func checkNonZero(path string, rv reflect.Value, errs map[string]string) {
	if t, ok := rv.Interface().(time.Time); ok {
		if t.IsZero() {
			errs[path] = fmt.Sprintf("filter %q cannot be a zero time", path)
		}
		return
	}

	if rv.IsZero() {
		errs[path] = fmt.Sprintf("filter %q cannot be a zero value", path)
	}
}
