// Package lambda is the runtime's compute in AWS Lambda: one container-image function per environment outside any
// VPC, a published version per signed image with the live alias pointing at it, a function address with response
// streaming, and the scaling, wake and stop levers. Every create counts a resource already there as created, so a
// retried call makes one.
package lambda

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
)

// Service is the signing name and host of Lambda.
const Service = "lambda"

// Alias is the alias the front door, the schedules and the function address all invoke.
const Alias = "live"

const (
	fieldAction    = "Action"
	fieldQualifier = "Qualifier"
	conflict       = "ResourceConflictException"
	notFound       = "ResourceNotFoundException"
	functions      = "/2015-03-31/functions/"
	inProgress     = "InProgress"
	pending        = "Pending"
	waitRounds     = 60
	waitStep       = time.Second
	timeoutSecond  = 900
)

// Spec is a function to create: its name, the image, the execution role, the memory, the environment and the tags.
type Spec struct {
	Name     string
	ImageURI string
	Role     string
	MemoryMB int
	Env      map[string]string
	Tags     map[string]string
}

// Function is what a read of a function gives.
type Function struct {
	ARN        string     `json:"FunctionArn"`
	ImageURI   string     `json:"-"`
	MemoryMB   int        `json:"MemorySize"`
	State      string     `json:"State"`
	Update     string     `json:"LastUpdateStatus"`
	VpcConfig  *vpcConfig `json:"VpcConfig"`
	PackageTyp string     `json:"PackageType"`
	Settings   settings   `json:"Environment"`
}

// settings are the environment variables of a function, or the code of why AWS could not read them back.
type settings struct {
	Variables map[string]string `json:"Variables"`
	Error     *struct {
		Code string `json:"ErrorCode"`
	} `json:"Error"`
}

type vpcConfig struct {
	SubnetIDs []string `json:"SubnetIds"`
}

// InVPC says whether the function is attached to any subnet.
func (f Function) InVPC() bool {
	return f.VpcConfig != nil && len(f.VpcConfig.SubnetIDs) > 0
}

// Client is the Lambda API.
type Client struct {
	Call *call.Client
}

func (c Client) rest(ctx context.Context, method, path string, query url.Values, in, out any) error {
	return c.Call.REST(ctx, method, path, query, in, out)
}

// Create creates the container-image function with no VPC configuration, or counts one already there as created,
// and gives its ARN once it is active.
func (c Client) Create(ctx context.Context, spec Spec) (string, error) {
	memory := spec.MemoryMB
	if memory == 0 {
		memory = 1024
	}
	err := c.rest(ctx, http.MethodPost, "/2015-03-31/functions", nil, map[string]any{
		"FunctionName": spec.Name, "PackageType": "Image", "Code": map[string]string{"ImageUri": spec.ImageURI},
		"Role": spec.Role, "MemorySize": memory, "Timeout": timeoutSecond, "Tags": spec.Tags,
		"Environment": map[string]any{"Variables": spec.Env},
	}, nil)
	if err != nil && !call.Is(err, conflict) {
		return "", err
	}
	function, err := c.Settled(ctx, spec.Name)
	return function.ARN, err
}

// Get reads a function and says whether it is there.
func (c Client) Get(ctx context.Context, name string) (Function, bool, error) {
	var got struct {
		Configuration Function `json:"Configuration"`
		Code          struct {
			ImageURI string `json:"ImageUri"`
		} `json:"Code"`
	}
	err := c.rest(ctx, http.MethodGet, functions+name, nil, nil, &got)
	if call.Is(err, notFound) || call.IsStatus(err, http.StatusNotFound) {
		return Function{}, false, nil
	}
	if err != nil {
		return Function{}, false, err
	}
	got.Configuration.ImageURI = got.Code.ImageURI
	return got.Configuration, true, nil
}

// Settled waits, on the client's clock and a bounded number of rounds, until the function is neither pending nor
// mid-update, and gives it.
func (c Client) Settled(ctx context.Context, name string) (Function, error) {
	for range waitRounds {
		function, found, err := c.Get(ctx, name)
		if err != nil {
			return Function{}, err
		}
		if !found {
			return Function{}, fmt.Errorf("the function %s is not there", name)
		}
		if function.State != pending && function.Update != inProgress {
			return function, nil
		}
		if err := c.clockSleep(ctx); err != nil {
			return Function{}, err
		}
	}
	return Function{}, fmt.Errorf("the function %s did not settle in %d checks", name, waitRounds)
}

func (c Client) clockSleep(ctx context.Context) error {
	if c.Call.Clock == nil {
		timer := time.NewTimer(waitStep)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			return nil
		}
	}
	return c.Call.Clock.Sleep(ctx, waitStep)
}

// Delete removes the function; one already gone counts as removed.
func (c Client) Delete(ctx context.Context, name string) error {
	err := c.rest(ctx, http.MethodDelete, functions+name, nil, nil, nil)
	if call.Is(err, notFound) || call.IsStatus(err, http.StatusNotFound) {
		return nil
	}
	return err
}

// Memory sets the memory of each copy of the function.
func (c Client) Memory(ctx context.Context, name string, megabytes int) error {
	if err := c.rest(ctx, http.MethodPut, functions+name+"/configuration", nil,
		map[string]int{"MemorySize": megabytes}, nil); err != nil {
		return err
	}
	_, err := c.Settled(ctx, name)
	return err
}

// Lanes caps how many copies run at once; zero stops every new invocation, the emergency stop of the function.
func (c Client) Lanes(ctx context.Context, name string, lanes int) error {
	return c.rest(ctx, http.MethodPut, "/2017-10-31/functions/"+name+"/concurrency", nil,
		map[string]int{"ReservedConcurrentExecutions": lanes}, nil)
}

// ClearLanes removes the cap, so the function runs under the account's shared concurrency.
func (c Client) ClearLanes(ctx context.Context, name string) error {
	err := c.rest(ctx, http.MethodDelete, "/2017-10-31/functions/"+name+"/concurrency", nil, nil, nil)
	if call.Is(err, notFound) {
		return nil
	}
	return err
}

// Warm keeps copies of the live alias started ahead of a call; zero removes them, so the function sleeps.
func (c Client) Warm(ctx context.Context, name string, copies int) error {
	path, query := "/2019-09-30/functions/"+name+"/provisioned-concurrency", url.Values{fieldQualifier: {Alias}}
	if copies > 0 {
		return c.rest(ctx, http.MethodPut, path, query, map[string]int{"ProvisionedConcurrentExecutions": copies}, nil)
	}
	err := c.rest(ctx, http.MethodDelete, path, query, nil, nil)
	if call.Is(err, notFound) || call.Is(err, "ProvisionedConcurrencyConfigNotFoundException") {
		return nil
	}
	return err
}

// LanesOf gives the function's lanes cap, or -1 when it has none.
func (c Client) LanesOf(ctx context.Context, name string) (int, error) {
	var got struct {
		Lanes *int `json:"ReservedConcurrentExecutions"`
	}
	if err := c.rest(ctx, http.MethodGet, "/2019-09-30/functions/"+name+"/concurrency", nil, nil, &got); err != nil {
		return 0, err
	}
	if got.Lanes == nil {
		return -1, nil
	}
	return *got.Lanes, nil
}
