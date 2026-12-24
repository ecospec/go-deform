// Package deform builds SQL from typed columns and reads rows with plain Go functions.
//
// This copy holds declarations only: values can be built and combined, but nothing renders SQL
// and nothing talks to a database.
//
// Methods whose name starts with IR are the bridge to the satellite packages of this module.
// Their types live in internal packages, so application code cannot build values for them.
package deform
