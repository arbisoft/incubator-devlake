/*
Licensed to the Apache Software Foundation (ASF) under one or more
contributor license agreements.  See the NOTICE file distributed with
this work for additional information regarding copyright ownership.
The ASF licenses this file to You under the Apache License, Version 2.0
(the "License"); you may not use this file except in compliance with
the License.  You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package api

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/apache/incubator-devlake/core/errors"
)

// KeepPrimaryKey runs merge, which decodes a request body over model, a row loaded by the key in the URL, and then
// puts back the primary key model had before. The save that follows writes by primary key, so a body that set
// another key, such as {"model":{"id":9}} or a scope's connectionId, would otherwise overwrite that other row. The
// other fields keep what merge wrote. model must be a pointer to a struct, or a dynamic model; one with no primary
// key field is refused.
func KeepPrimaryKey(model interface{}, merge func() errors.Error) errors.Error {
	keys, err := primaryKeyFields(model)
	if err != nil {
		return err
	}
	stored := make([]reflect.Value, len(keys))
	for i, key := range keys {
		stored[i] = reflect.New(key.Type()).Elem()
		stored[i].Set(key)
	}
	if err := merge(); err != nil {
		return err
	}
	for i, key := range keys {
		key.Set(stored[i])
	}
	return nil
}

// primaryKeyFields returns the settable primary-key fields of model: the fields gorm reads as the primary key, found
// in embedded structs too, or the field ID when none is tagged, as gorm does.
func primaryKeyFields(model interface{}) ([]reflect.Value, errors.Error) {
	value := reflectValue(model)
	if value.Kind() != reflect.Struct || !value.CanSet() {
		return nil, errors.Default.New(fmt.Sprintf("%T is not a pointer to a struct", model))
	}
	keys := taggedPrimaryKeys(value)
	if len(keys) == 0 {
		if id := value.FieldByName("ID"); id.IsValid() && id.CanSet() {
			keys = append(keys, id)
		}
	}
	if len(keys) == 0 {
		return nil, errors.Default.New(fmt.Sprintf("%T has no primary key field", model))
	}
	return keys, nil
}

// taggedPrimaryKeys returns the exported fields of value whose gorm tag marks them as the primary key, looking into
// embedded structs.
func taggedPrimaryKeys(value reflect.Value) []reflect.Value {
	var keys []reflect.Value
	typ := value.Type()
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		if field.Anonymous && field.Type.Kind() == reflect.Struct {
			keys = append(keys, taggedPrimaryKeys(value.Field(i))...)
			continue
		}
		if field.IsExported() && isPrimaryKeyTag(field.Tag.Get("gorm")) {
			keys = append(keys, value.Field(i))
		}
	}
	return keys
}

// isPrimaryKeyTag reports whether a gorm tag has the primaryKey setting, which gorm reads in any case and also as
// primary_key.
func isPrimaryKeyTag(tag string) bool {
	for _, setting := range strings.Split(tag, ";") {
		name := strings.ToLower(strings.TrimSpace(strings.SplitN(setting, ":", 2)[0]))
		if name == "primarykey" || name == "primary_key" {
			return true
		}
	}
	return false
}
