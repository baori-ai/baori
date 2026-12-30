package driver_test

import "time"

// The names the tests share.
const (
	company          = "acme"
	foreignID        = "someone-else"
	envName          = "production"
	source           = "env:ACME_"
	opListAPIs       = "GET v2 apis"
	opDescribeSecret = "DescribeSecret"
	opCreateSecret   = "CreateSecret"
	opCaller         = "GetCallerIdentity"
	opSimulate       = "SimulatePrincipalPolicy"
	opRoleTags       = "ListRoleTags"
	opPutBoundary    = "PutRolePermissionsBoundary"
	actionCreateRole = "iam:CreateRole"
	effectAllow      = "Allow"
	effectDeny       = "Deny"
	tagOwner         = "owner"
	opDescribeTable  = "DescribeTable"
	opPostAlias      = "POST 2015-03-31 functions aliases"
)

func noon() time.Time { return time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC) }
