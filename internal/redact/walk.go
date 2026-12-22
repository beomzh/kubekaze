package redact

import "reflect"

// All masks secrets in every exported string reachable from v, which must be a
// pointer or a slice. Commands call it on their report just before printing, so
// that the text and the JSON output are masked alike.
func All(v any) {
	walk(reflect.ValueOf(v))
}

func walk(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			walk(v.Elem())
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				walk(v.Field(i))
			}
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			walk(v.Index(i))
		}
	case reflect.Map:
		if v.Type().Elem().Kind() == reflect.String {
			for _, k := range v.MapKeys() {
				s := reflect.ValueOf(Line(v.MapIndex(k).String())).Convert(v.Type().Elem())
				v.SetMapIndex(k, s)
			}
		}
	case reflect.String:
		if v.CanSet() {
			v.SetString(Line(v.String()))
		}
	}
}
