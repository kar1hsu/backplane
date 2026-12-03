// Package config contains the Admin application's built-in authorization model.
package config

import _ "embed"

// RBACModel is used unless casbin.model_path selects an external model file.
//
//go:embed rbac_model.conf
var RBACModel string
