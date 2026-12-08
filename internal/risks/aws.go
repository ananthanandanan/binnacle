package risks

import (
	"context"
	"errors"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	ecrtypes "github.com/aws/aws-sdk-go-v2/service/ecr/types"

	"github.com/ananthanandanan/binnacle/internal/awscfg"
)

// ScansFunc reads the scan results of images. The real one is Scans; the
// demo and tests use made-up ones.
type ScansFunc func(ctx context.Context, profile string, images []string) (map[string]Scan, error)

// maxScans is how many scan results are read at once.
const maxScans = 4

// Scans reads the scan result of each ECR image with
// ecr:DescribeImageScanFindings, which is read-only and free. Images
// outside ECR are left out. An image with no scan gets NotScanned. The
// error is only for when no image could be read.
func Scans(ctx context.Context, profile string, images []string) (map[string]Scan, error) {
	cfg, err := awscfg.Load(ctx, profile)
	if err != nil {
		return nil, err
	}
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		out   = map[string]Scan{}
		first error
		slots = make(chan struct{}, maxScans)
	)
	clients := map[string]*ecr.Client{}
	for _, image := range images {
		account, region, repo, tag, digest, ok := ECRImage(image)
		if !ok {
			continue
		}
		if _, done := out[image]; done {
			continue
		}
		client := clients[region]
		if client == nil {
			c := cfg.Copy()
			c.Region = region
			client = ecr.NewFromConfig(c)
			clients[region] = client
		}
		out[image] = Scan{NotScanned: true}
		id := &ecrtypes.ImageIdentifier{}
		if digest != "" {
			id.ImageDigest = aws.String(digest)
		} else {
			id.ImageTag = aws.String(tag)
		}
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			res, err := client.DescribeImageScanFindings(ctx, &ecr.DescribeImageScanFindingsInput{
				RegistryId: aws.String(account), RepositoryName: aws.String(repo), ImageId: id,
			})
			mu.Lock()
			defer mu.Unlock()
			var notFound *ecrtypes.ScanNotFoundException
			switch {
			case errors.As(err, &notFound):
				// No scan: nothing is known.
			case err != nil:
				if first == nil {
					first = err
				}
			case res.ImageScanFindings != nil:
				c := res.ImageScanFindings.FindingSeverityCounts
				out[image] = Scan{Critical: int(c["CRITICAL"]), High: int(c["HIGH"]), Medium: int(c["MEDIUM"])}
			}
		})
	}
	wg.Wait()
	if first != nil {
		read := 0
		for _, s := range out {
			if !s.NotScanned {
				read++
			}
		}
		if read == 0 {
			return nil, first
		}
	}
	return out, nil
}
