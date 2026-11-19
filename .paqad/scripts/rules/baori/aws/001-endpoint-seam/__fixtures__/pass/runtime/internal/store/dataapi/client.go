package dataapi

import "github.com/baori-ai/baori/runtime/internal/drivers/aws"

// New builds the Data API client through the endpoint seam, never a hardcoded host.
func New(env func(string) string, region string) string {
	return aws.EndpointFor(aws.From(env), "rds-data", region)
}
