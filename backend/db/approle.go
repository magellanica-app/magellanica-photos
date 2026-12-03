package db

import _ "embed"

// AppRoleSQL gives the application a role without SUPERUSER in an existing database. It is part of
// the program so that it can be printed on a machine without the source code.
//
//go:embed app_role.sql
var AppRoleSQL string
