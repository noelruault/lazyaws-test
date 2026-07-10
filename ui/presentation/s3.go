package presentation

import (
	"github.com/noelruault/lazyaws/apps/aws"
)

// GetBucketDisplayStrings renders one S3 bucket row (contract §2.16):
// name, region, creation date. Region stays "-" until the Config tab fetches
// it (ListBuckets doesn't return region — see apps/aws/s3.go).
func GetBucketDisplayStrings(b *aws.Bucket) []string {
	return []string{
		b.Name,
		b.Region,
		b.CreationDate,
	}
}
