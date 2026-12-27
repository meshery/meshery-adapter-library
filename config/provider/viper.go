// Copyright Meshery Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package provider

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/layer5io/meshery-adapter-library/adapter"
	"github.com/layer5io/meshery-adapter-library/config"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

const (
	FilePath = "filepath"
	FileType = "filetype"
	FileName = "filename"
)

// Type Viper implements the config interface Handler for a Viper configuration registry.
type Viper struct {
	instance *viper.Viper
}

// NewViper returns a new instance of a Viper configuration provider using the provided Options opts.
func NewViper(opts Options) (config.Handler, error) {
	v := viper.New()
	v.AddConfigPath(opts.ProviderConfig[FilePath])
	v.SetConfigType(opts.ProviderConfig[FileType])
	v.SetConfigName(opts.ProviderConfig[FileName])
	v.AutomaticEnv()

	if opts.ServerConfig != nil && opts.MeshSpec != nil && opts.Operations != nil {
		// Viper only looks inside nested defaults stored as map[string]interface{}.
		// A map[string]string default is treated as one value, so a nested default
		// such as mesh.version is not found when the file has a partial mesh section.
		v.SetDefault(adapter.ServerKey, toStringInterfaceMap(opts.ServerConfig))
		v.SetDefault(adapter.MeshSpecKey, toStringInterfaceMap(opts.MeshSpec))
		v.SetDefault(adapter.OperationsKey, opts.Operations)
	}

	// Read the existing config instead of writing first. WriteConfig on an
	// existing file replaces its contents with the in-memory defaults, which
	// drops every value the user saved.
	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); ok {
			// Config file not found; ignore error
			// Hack until viper issue #433 is fixed
			er := v.WriteConfigAs(fmt.Sprintf("%s/%s.%s", opts.ProviderConfig[FilePath], opts.ProviderConfig[FileName], opts.ProviderConfig[FileType]))
			if er != nil {
				return nil, config.ErrViper(err)
			}
			_ = v.WriteConfig()
		} else {
			// Config file was found but another error was produced
			return nil, config.ErrViper(err)
		}
	}

	return &Viper{
		instance: v,
	}, nil
}

// toStringInterfaceMap copies a map[string]string into a map[string]interface{}.
func toStringInterfaceMap(m map[string]string) map[string]interface{} {
	out := make(map[string]interface{}, len(m))
	for k, val := range m {
		out[k] = val
	}
	return out
}

// toPlainValue converts named map types, such as adapter.Operations, and the
// structs inside them into plain map[string]interface{} values through the same
// YAML encoding Viper uses for the config file. Viper's Sub only reads plain
// maps, so a named map type would otherwise come back as an empty object.
// Plain maps and other values are returned unchanged. A value YAML cannot
// encode, such as a struct with a function field, returns an error.
func toPlainValue(val interface{}) (out interface{}, err error) {
	if val == nil {
		return nil, nil
	}
	switch val.(type) {
	case map[string]interface{}, map[interface{}]interface{}:
		return val, nil
	}
	rv := reflect.ValueOf(val)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return val, nil
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Map && rv.Kind() != reflect.Struct {
		return val, nil
	}
	// yaml.v3 panics on some types, such as function fields.
	defer func() {
		if r := recover(); r != nil {
			out, err = nil, fmt.Errorf("cannot convert value of type %T: %v", val, r)
		}
	}()
	b, err := yaml.Marshal(val)
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (v *Viper) SetKey(key string, value string) {
	v.instance.Set(key, value)
	_ = v.instance.WriteConfig()
}

func (v *Viper) GetKey(key string) string {
	_ = v.instance.ReadInConfig()
	// GetString converts non-string scalars, such as an unquoted numeric port,
	// and returns "" for a missing key instead of panicking on a type assertion.
	return v.instance.GetString(key)
}

func (v *Viper) GetObject(key string, result interface{}) error {
	_ = v.instance.ReadInConfig()
	// Sub returns the map stored for key as it is, so when the file has only
	// part of a section the missing default fields are left out. AllSettings
	// merges the defaults with the saved values, with saved values winning.
	// Only the section being read is converted, so an unrelated value YAML
	// cannot encode does not affect this read.
	section := strings.ToLower(strings.SplitN(key, ".", 2)[0])
	merged := viper.New()
	if val, ok := v.instance.AllSettings()[section]; ok {
		plain, err := toPlainValue(val)
		if err != nil {
			return config.ErrViper(err)
		}
		merged.Set(section, plain)
	}
	sub := merged.Sub(key)
	if sub == nil {
		// AllSettings leaves out empty maps, so an empty object stored with
		// SetObject is missing from the snapshot. Read it from the instance.
		sub = v.instance.Sub(key)
	}
	if sub == nil {
		return config.ErrViper(fmt.Errorf("no object found for key %q", key))
	}
	err := sub.Unmarshal(&result)
	if err != nil {
		return config.ErrViper(err)
	}
	return err
}

func (v *Viper) SetObject(key string, value interface{}) error {
	v.instance.Set(key, value)
	err := v.instance.WriteConfig()
	if err != nil {
		return config.ErrViper(err)
	}

	return nil
}
