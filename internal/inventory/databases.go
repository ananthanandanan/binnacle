package inventory

import (
	"context"
	"regexp"
	"sort"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/rds"
	rdstypes "github.com/aws/aws-sdk-go-v2/service/rds/types"

	"github.com/ananthanandanan/binnacle/internal/awscfg"
)

// Database is one RDS database: an Aurora cluster, or an instance that is
// not in a cluster.
type Database struct {
	ID      string // the cluster or instance name
	Cluster bool   // an Aurora (or Multi-AZ) cluster, not a single instance
	Engine  string // like postgres or aurora-postgresql
	Version string
	Class   string // like db.t4g.medium; "" for a cluster with several sizes
	Status  string // like available or stopped
	// Members are a cluster's instances, the writer first.
	Members   []string
	MultiAZ   bool
	Encrypted bool
	Public    bool // reachable from the internet
	StorageGB int  // 0 when it grows by itself (Aurora)
	// Hosts are the addresses apps use to reach it: the instance's, or a
	// cluster's writer and reader addresses.
	Hosts []string
	Port  int
	// Tags are its AWS tags, used to sort it into a product and
	// environment.
	Tags map[string]string
	// SecretARN is the secret RDS keeps for it (its master user secret),
	// or "" when RDS keeps none. A service reading it uses the database.
	SecretARN string
}

// DatabaseList is a profile's databases, and the parts that could not be
// read.
type DatabaseList struct {
	Databases []Database
	Problems  []string
}

// DatabasesFunc reads a profile's databases. The real one is Databases.
type DatabasesFunc func(ctx context.Context, profile string) (DatabaseList, error)

// Databases reads the RDS databases, sorted by name. Both calls are
// read-only and free: rds:DescribeDBClusters and rds:DescribeDBInstances.
// Instances in a cluster are listed under it, not on their own.
func Databases(ctx context.Context, profile string) (DatabaseList, error) {
	cfg, err := awscfg.Load(ctx, profile)
	if err != nil {
		return DatabaseList{}, err
	}
	client := rds.NewFromConfig(cfg)
	var out DatabaseList

	var clusterErr error
	clusters := rds.NewDescribeDBClustersPaginator(client, &rds.DescribeDBClustersInput{})
	for clusters.HasMorePages() {
		page, err := clusters.NextPage(ctx)
		if err != nil {
			clusterErr = err
			break
		}
		for _, c := range page.DBClusters {
			d := Database{
				ID: aws.ToString(c.DBClusterIdentifier), Cluster: true,
				Engine: aws.ToString(c.Engine), Version: aws.ToString(c.EngineVersion),
				Class: aws.ToString(c.DBClusterInstanceClass), Status: aws.ToString(c.Status),
				MultiAZ: aws.ToBool(c.MultiAZ), Encrypted: aws.ToBool(c.StorageEncrypted),
				Public: aws.ToBool(c.PubliclyAccessible), Port: int(aws.ToInt32(c.Port)),
				Tags: rdsTags(c.TagList),
			}
			if sec := c.MasterUserSecret; sec != nil {
				d.SecretARN = aws.ToString(sec.SecretArn)
			}
			if !strings.HasPrefix(d.Engine, "aurora") {
				d.StorageGB = int(aws.ToInt32(c.AllocatedStorage))
			}
			for _, h := range []*string{c.Endpoint, c.ReaderEndpoint} {
				if aws.ToString(h) != "" {
					d.Hosts = append(d.Hosts, aws.ToString(h))
				}
			}
			for _, m := range c.DBClusterMembers {
				name := aws.ToString(m.DBInstanceIdentifier)
				if aws.ToBool(m.IsClusterWriter) {
					d.Members = append([]string{name}, d.Members...)
				} else {
					d.Members = append(d.Members, name)
				}
			}
			out.Databases = append(out.Databases, d)
		}
	}

	var instErr error
	inCluster := map[string]int{} // cluster name → index in out.Databases
	for i, d := range out.Databases {
		inCluster[d.ID] = i
	}
	instances := rds.NewDescribeDBInstancesPaginator(client, &rds.DescribeDBInstancesInput{})
	for instances.HasMorePages() {
		page, err := instances.NextPage(ctx)
		if err != nil {
			instErr = err
			break
		}
		for _, in := range page.DBInstances {
			if i, ok := inCluster[aws.ToString(in.DBClusterIdentifier)]; ok {
				// A cluster member: its address and public setting count
				// for the cluster.
				d := &out.Databases[i]
				d.Public = d.Public || aws.ToBool(in.PubliclyAccessible)
				if e := in.Endpoint; e != nil && aws.ToString(e.Address) != "" {
					d.Hosts = append(d.Hosts, aws.ToString(e.Address))
				}
				continue
			}
			d := Database{
				ID: aws.ToString(in.DBInstanceIdentifier), Engine: aws.ToString(in.Engine),
				Version: aws.ToString(in.EngineVersion), Class: aws.ToString(in.DBInstanceClass),
				Status: aws.ToString(in.DBInstanceStatus), MultiAZ: aws.ToBool(in.MultiAZ),
				Encrypted: aws.ToBool(in.StorageEncrypted), Public: aws.ToBool(in.PubliclyAccessible),
				StorageGB: int(aws.ToInt32(in.AllocatedStorage)), Tags: rdsTags(in.TagList),
			}
			if sec := in.MasterUserSecret; sec != nil {
				d.SecretARN = aws.ToString(sec.SecretArn)
			}
			if e := in.Endpoint; e != nil {
				if h := aws.ToString(e.Address); h != "" {
					d.Hosts = append(d.Hosts, h)
				}
				d.Port = int(aws.ToInt32(e.Port))
			}
			out.Databases = append(out.Databases, d)
		}
	}
	if clusterErr != nil && instErr != nil {
		return DatabaseList{}, instErr
	}
	if clusterErr != nil {
		out.Problems = append(out.Problems, problem("RDS clusters", clusterErr))
	}
	if instErr != nil {
		out.Problems = append(out.Problems, problem("RDS instances", instErr))
	}
	sort.SliceStable(out.Databases, func(i, j int) bool { return out.Databases[i].ID < out.Databases[j].ID })
	return out, nil
}

// rdsHost finds RDS addresses in text, like
// ledger-db.cluster-cx1a2b3c4d5e.eu-west-1.rds.amazonaws.com.
var rdsHost = regexp.MustCompile(`(?i)\b[a-z0-9][a-z0-9.-]*\.rds\.amazonaws\.com(?:\.cn)?\b`)

// RDSHosts finds the RDS addresses in a setting's value, lower case. An
// address is not a secret, so it is safe to keep even when the rest of the
// value is.
func RDSHosts(value string) []string {
	var out []string
	for _, h := range rdsHost.FindAllString(value, -1) {
		out = append(out, strings.ToLower(h))
	}
	return out
}

// DatabaseName is the database an RDS address points at: its first part,
// which is the instance, cluster, or proxy name.
func DatabaseName(host string) string {
	name, _, _ := strings.Cut(host, ".")
	return name
}

// Uses reports whether a service reaches d, from the addresses in its
// settings.
func (d Database) Uses(s Service) bool {
	for _, h := range s.DBHosts {
		for _, dh := range d.Hosts {
			if strings.EqualFold(h, dh) {
				return true
			}
		}
		if DatabaseName(h) == d.ID {
			return true
		}
	}
	return false
}

// rdsTags turns RDS tags into a map; nil when there are none.
func rdsTags(list []rdstypes.Tag) map[string]string {
	if len(list) == 0 {
		return nil
	}
	out := make(map[string]string, len(list))
	for _, t := range list {
		out[aws.ToString(t.Key)] = aws.ToString(t.Value)
	}
	return out
}
