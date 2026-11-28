package agentimage

import (
	"context"
	"regexp"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/ecr"
	dockerengine "github.com/baori-ai/baori/runtime/internal/egret/engine"
)

// ecrRepository is an ECR repository name: <account>.dkr.ecr.<region>.amazonaws.com/<name>.
var ecrRepository = regexp.MustCompile(`^([0-9]{12})\.dkr\.ecr\.([a-z]{2}(?:-[a-z]+)+-[0-9])\.amazonaws\.com/` +
	`([a-z0-9][a-z0-9._/-]*)$`)

// DeployerPlaceholder stands for the deployer's role in the policy a refusal prints; the customer puts theirs in.
const DeployerPlaceholder = "YOUR-DEPLOYER-ROLE"

// ECRLogin is the Login of the customer's own registry: one GetAuthorizationToken on a Signature Version 4 client
// built as the driver builds its own, with the same credentials source and endpoint seam. The token stays in memory:
// it becomes the push's login and is never printed, logged or put in an error.
func ECRLogin(env func(string) string, source, region string) Login {
	return func(ctx context.Context) (dockerengine.RegistryAuth, error) {
		if source == "" {
			source = "env"
		}
		read, err := call.Source(source, env)
		if err != nil {
			return dockerengine.RegistryAuth{}, err
		}
		client := ecr.Client{Call: &call.Client{
			Settings: aws.From(env, region), Host: ecr.Host, Service: ecr.Service, Credentials: read,
		}}
		token, err := client.Token(ctx)
		if err != nil {
			return dockerengine.RegistryAuth{}, err
		}
		return LoginOf(token.Auth())
	}
}

// RegionOf is the region an ECR repository name holds, or fallback for a repository outside ECR.
func RegionOf(repository, fallback string) string {
	if parts := ecrRepository.FindStringSubmatch(repository); parts != nil {
		return parts[2]
	}
	return fallback
}

// GrantPolicy is the scoped policy a refused access check prints for the customer repository, with the deployer's
// role left as DeployerPlaceholder. It is empty when the repository is not an ECR repository of account. The match
// holds every shape the policy checks, so ScopedPolicy never refuses it; a refusal would give "" anyway.
func GrantPolicy(account, repository string) string {
	parts := ecrRepository.FindStringSubmatch(repository)
	if parts == nil || parts[1] != account {
		return ""
	}
	arn := "arn:aws:ecr:" + parts[2] + ":" + account + ":repository/" + parts[3]
	policy, _ := driver.ScopedPolicy(account, arn, "arn:aws:iam::"+account+":role/"+DeployerPlaceholder)
	return policy
}
