// Package rds makes an environment's run database: an Aurora PostgreSQL 16.3 Serverless v2 cluster with the Data API
// on, scaling to 0 capacity units and pausing after SecondsUntilAutoPause idle, its master password kept by RDS in
// Secrets Manager, and one db.serverless writer, since an Aurora cluster made alone has no instance. It speaks the RDS
// Query API (version 2014-10-31, XML answers), signed through aws/call, with no SDK.
//
// CreateDBCluster takes no idempotency token, so the cluster has a fixed name and a retried create that answers
// DBClusterAlreadyExistsFault is read back with DescribeDBClusters. 16.3 is the first Aurora PostgreSQL 16 version
// that both pauses at 0 units and has the Data API on Serverless v2.
// https://docs.aws.amazon.com/AmazonRDS/latest/APIReference/API_CreateDBCluster.html
// https://docs.aws.amazon.com/AmazonRDS/latest/AuroraUserGuide/aurora-serverless-v2-auto-pause.html
// https://docs.aws.amazon.com/AmazonRDS/latest/AuroraUserGuide/Concepts.Aurora_Fea_Regions_DB-eng.Feature.Data_API.html
package rds

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
)

// Service is the signing name and host of RDS.
const Service = "rds"

// The run database every environment gets.
const (
	Engine        = "aurora-postgresql"
	EngineVersion = "16.3"
	InstanceClass = "db.serverless"
	// MinCapacity 0 lets the cluster pause; MaxCapacity is kept low, as a run database is small.
	MinCapacity = "0"
	MaxCapacity = "2"
	// SecondsUntilAutoPause is how long the cluster is idle before it pauses (AWS allows 300..86400).
	SecondsUntilAutoPause = "300"
	// Database and MasterUser name the database the Data API opens and the user RDS keeps the password of.
	Database   = "baori"
	MasterUser = "baori"
)

const (
	apiVersion    = "2014-10-31"
	formType      = "application/x-www-form-urlencoded; charset=utf-8"
	fieldAction   = "Action"
	fieldCluster  = "DBClusterIdentifier"
	clusterThere  = "DBClusterAlreadyExistsFault"
	clusterAbsent = "DBClusterNotFoundFault"
	writerThere   = "DBInstanceAlreadyExists"
	on            = "true"
	// StatusDeleting is the status of a cluster AWS is deleting; it still exists.
	StatusDeleting = "deleting"
)

// ErrDeleting refuses an attach onto a run database AWS is deleting.
var ErrDeleting = errors.New("the run database is being deleted")

// ErrMissing says a cluster AWS answered as already there could not be read back.
var ErrMissing = errors.New("the run database answered as there but cannot be read")

// Cluster is the run database of one environment.
type Cluster struct {
	// ID is the fixed cluster name; Writer is its one instance.
	ID, Writer string
	// Production turns deletion protection on.
	Production bool
	Tags       map[string]string
}

// Found is a cluster read back: never its password or secret value. SecretARN is the ARN of the secret RDS keeps the
// master password in, which RDS names itself, so it is only known by reading the cluster back.
// https://docs.aws.amazon.com/AmazonRDS/latest/APIReference/API_MasterUserSecret.html
type Found struct {
	ID            string `xml:"DBClusterIdentifier"`
	ARN           string `xml:"DBClusterArn"`
	SecretARN     string `xml:"MasterUserSecret>SecretArn"`
	Status        string `xml:"Status"`
	Engine        string `xml:"Engine"`
	EngineVersion string `xml:"EngineVersion"`
	DataAPI       bool   `xml:"HttpEndpointEnabled"`
}

// ClusterARN is the ARN of a cluster, which RDS builds from the region, account and name.
func ClusterARN(region, account, id string) string {
	return "arn:aws:rds:" + region + ":" + account + ":cluster:" + id
}

// Client is the RDS API.
type Client struct {
	Call *call.Client
}

func (c Client) query(ctx context.Context, values url.Values, out any) error {
	values.Set("Version", apiVersion)
	header := http.Header{}
	header.Set("Content-Type", formType)
	answer, err := c.Call.Do(ctx, call.Request{
		Method: http.MethodPost, Path: "/", Header: header, Body: []byte(values.Encode()),
	})
	if err != nil || out == nil {
		return err
	}
	if err := xml.Unmarshal(answer.Body, out); err != nil {
		return fmt.Errorf("the answer to %s is not the XML expected: %w", values.Get(fieldAction), err)
	}
	return nil
}

func tagged(values url.Values, tags map[string]string) {
	for at, key := range slices.Sorted(maps.Keys(tags)) {
		member := "Tags.Tag." + strconv.Itoa(at+1)
		values.Set(member+".Key", key)
		values.Set(member+".Value", tags[key])
	}
}

// CreateValues are the CreateDBCluster parameters of the run database.
func CreateValues(cluster Cluster) url.Values {
	values := url.Values{
		fieldAction: {"CreateDBCluster"}, fieldCluster: {cluster.ID}, "Engine": {Engine},
		"EngineVersion": {EngineVersion}, "DatabaseName": {Database}, "MasterUsername": {MasterUser},
		"ManageMasterUserPassword": {on}, "EnableHttpEndpoint": {on}, "StorageEncrypted": {on},
		"CopyTagsToSnapshot": {on}, "DeletionProtection": {strconv.FormatBool(cluster.Production)},
		"ServerlessV2ScalingConfiguration.MinCapacity":           {MinCapacity},
		"ServerlessV2ScalingConfiguration.MaxCapacity":           {MaxCapacity},
		"ServerlessV2ScalingConfiguration.SecondsUntilAutoPause": {SecondsUntilAutoPause},
	}
	tagged(values, cluster.Tags)
	return values
}

// Ensure makes the cluster and its writer. A cluster already there under the fixed name is read back and kept, and
// refused while AWS deletes it; a writer already there is kept. A re-run after a failure finishes what is missing.
func (c Client) Ensure(ctx context.Context, cluster Cluster) error {
	err := c.query(ctx, CreateValues(cluster), nil)
	if call.Is(err, clusterThere) {
		found, there, described := c.Describe(ctx, cluster.ID)
		switch {
		case described != nil:
			return described
		case !there:
			return fmt.Errorf("%w: %s", ErrMissing, cluster.ID)
		case found.Status == StatusDeleting:
			return fmt.Errorf("%w: %s, attach again once it is gone", ErrDeleting, cluster.ID)
		}
		err = nil
	}
	if err != nil {
		return err
	}
	writer := url.Values{
		fieldAction: {"CreateDBInstance"}, "DBInstanceIdentifier": {cluster.Writer}, fieldCluster: {cluster.ID},
		"DBInstanceClass": {InstanceClass}, "Engine": {Engine},
	}
	tagged(writer, cluster.Tags)
	if err := c.query(ctx, writer, nil); err != nil && !call.Is(err, writerThere) {
		return err
	}
	return nil
}

// Describe reads one cluster by name, and whether it exists at all; a cluster AWS is deleting still exists.
func (c Client) Describe(ctx context.Context, id string) (Found, bool, error) {
	var answer struct {
		Clusters []Found `xml:"DescribeDBClustersResult>DBClusters>DBCluster"`
	}
	err := c.query(ctx, url.Values{fieldAction: {"DescribeDBClusters"}, fieldCluster: {id}}, &answer)
	if call.Is(err, clusterAbsent) {
		return Found{}, false, nil
	}
	if err != nil {
		return Found{}, false, err
	}
	for _, found := range answer.Clusters {
		if strings.EqualFold(found.ID, id) {
			return found, true, nil
		}
	}
	return Found{}, false, nil
}

// ErrNoSecret says a run database has no ARN or no secret RDS keeps its password in, so the Data API cannot reach it.
var ErrNoSecret = errors.New("the run database has no password secret from RDS yet")

// Reach reads back the cluster's ARN and the ARN of the secret RDS keeps its master password in, the two ARNs the Data
// API is called with. It never reads the secret's value.
func (c Client) Reach(ctx context.Context, id string) (Found, error) {
	found, there, err := c.Describe(ctx, id)
	switch {
	case err != nil:
		return Found{}, err
	case !there:
		return Found{}, fmt.Errorf("%w: %s", ErrMissing, id)
	case found.ARN == "" || found.SecretARN == "":
		return Found{}, fmt.Errorf("%w: %s, attach again in a few minutes", ErrNoSecret, id)
	}
	return found, nil
}

// Exists says whether the cluster exists in any state, deleting among them. It is the question the memory key's
// guarded delete asks.
func (c Client) Exists(ctx context.Context, id string) (bool, error) {
	_, there, err := c.Describe(ctx, id)
	return there, err
}
