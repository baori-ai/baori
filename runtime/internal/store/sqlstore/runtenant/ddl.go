// Package runtenant is the tenant of each run in one SQL store, part of schema version 14: the runs table gains a
// tenant column whose default is the default tenant, so a run kept before version 14, or created without a tenant,
// reads as the default tenant on the embedded file, on Postgres and on the Data API store alike.
package runtenant

// Default is the tenant a run without one is kept under, equal to memory.DefaultTenant.
const Default = "default"

// Steps is the runs half of version 14: the tenant column, added only when it is missing. It takes the nanosecond
// integer type as every version 14 half does, and needs none.
func Steps(_ string) []string {
	return []string{`ALTER TABLE runs ADD COLUMN IF NOT EXISTS tenant TEXT NOT NULL DEFAULT '` + Default + `'`}
}

// Down takes the tenant column away again.
func Down() []string {
	return []string{`ALTER TABLE runs DROP COLUMN tenant`}
}
